// Package opsapprovals is the four-eyes control of T3 operator actions
// (contracts/ops/ops-approvals.md): a requester asks, another staff member
// with the action's approved_by permission decides, the owning service
// claims the approval for exactly the approved operation and completes it.
package opsapprovals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// Errors mapped by the HTTP adapter.
var (
	ErrInvalidInput  = errors.New("opsapprovals: invalid input")     // 400 invalid_input
	ErrNotApprovable = errors.New("opsapprovals: not approvable")    // 400 not_approvable
	ErrNotFound      = errors.New("opsapprovals: not found")         // 404 not_found
	ErrSelfApproval  = errors.New("opsapprovals: self approval")     // 403 self_approval
	ErrAdminRequired = errors.New("opsapprovals: admin required")    // 403 admin_required
	ErrNotRequester  = errors.New("opsapprovals: not the requester") // 403 not_requester
	ErrNotApprover   = errors.New("opsapprovals: not an approver")   // 403 permission_denied
	ErrNotPending    = errors.New("opsapprovals: not pending")       // 409 not_pending
	ErrExpired       = errors.New("opsapprovals: expired")           // 410 expired
	ErrTooMany       = errors.New("opsapprovals: too many pending")  // 409 too_many_pending
	ErrCompleteState = errors.New("opsapprovals: cannot complete")   // 409 approval_invalid
)

// ClaimError is a refused claim; Detail is one of the ports.Claim* values.
type ClaimError struct{ Detail ports.ClaimDetail }

func (e *ClaimError) Error() string { return "opsapprovals: claim refused: " + string(e.Detail) }

const (
	maxParamsBytes   = 4 << 10
	defaultListLimit = 20
	maxListLimit     = 50
)

// Actor is the verified operator of a request (from opsauth.Principal).
type Actor struct {
	StaffID        uuid.UUID
	SessionID      uuid.UUID
	Roles          []string // live roles when introspected, else the token's
	ReasonCode     string
	ReasonNote     string
	CaseID         *uuid.UUID
	IdempotencyKey string
	RequestID      string
	CorrelationID  string
}

// ActorFrom builds an Actor from the guard's principal.
func ActorFrom(p opsauth.Principal) Actor {
	roles := p.Claims.Roles
	if p.Decision != nil {
		roles = p.Decision.Roles
	}
	// An approved action runs for the reason the approver saw, whatever the
	// headers of the executing request say.
	if c := p.Approval; c != nil {
		p.ReasonCode, p.ReasonNote, p.CaseID = c.ReasonCode, c.ReasonNote, c.CaseID
	}
	return Actor{
		StaffID: p.Claims.StaffID, SessionID: p.Claims.SessionID, Roles: roles,
		ReasonCode: p.ReasonCode, ReasonNote: p.ReasonNote, CaseID: p.CaseID,
		IdempotencyKey: p.IdempotencyKey, RequestID: p.RequestID, CorrelationID: p.CorrelationID,
	}
}

// Entry is the audit row of an operator request, with the request context.
func (a Actor) Entry(action, targetType, targetID string) staff.AuditEntry {
	e := staff.OperatorEntry(a.StaffID, action, targetType, targetID, staff.OutcomeSucceeded, opsauth.PolicyVersion)
	sid := a.SessionID
	e.OpsSessionID = &sid
	e.ReasonCode, e.ReasonNote, e.CaseID = a.ReasonCode, a.ReasonNote, a.CaseID
	e.IdempotencyKey, e.RequestID, e.CorrelationID = a.IdempotencyKey, a.RequestID, a.CorrelationID
	return e
}

// Service holds the ports.
type Service struct {
	Store ports.ApprovalStore
	Now   func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// CreateInput is a request for an approval.
type CreateInput struct {
	Action    string
	TargetRef string
	Params    map[string]any
}

// Approvable returns the catalogue entry of an action that can be approved.
func Approvable(action string) (opsauth.Permission, error) {
	p, ok := opsauth.Lookup(action)
	if !ok || !p.NeedsApproval() || p.GrantOnly || p.ApprovedBy == "" {
		return opsauth.Permission{}, ErrNotApprovable
	}
	return p, nil
}

// Create records a PENDING approval. The guard has checked that the
// requester holds the action itself, a fresh MFA and a reason.
func (s *Service) Create(ctx context.Context, a Actor, in CreateInput) (staff.Approval, error) {
	perm, err := Approvable(in.Action)
	if err != nil {
		return staff.Approval{}, err
	}
	if !staff.ValidTargetRef(in.TargetRef) || in.Params == nil || !opsauth.ValidReason(a.ReasonCode) {
		return staff.Approval{}, ErrInvalidInput
	}
	raw, err := json.Marshal(in.Params)
	if err != nil || len(raw) > maxParamsBytes {
		return staff.Approval{}, ErrInvalidInput
	}
	summary, ok := staff.Summary(in.Params)
	if !ok || len([]rune(a.ReasonNote)) > opsauth.MaxNoteRunes || strings.ContainsRune(a.ReasonNote, 0) {
		return staff.Approval{}, ErrInvalidInput
	}
	hash, err := opsauth.ParamsHash(in.Params)
	if err != nil {
		return staff.Approval{}, ErrInvalidInput
	}
	now := s.now()
	ap := staff.Approval{
		ID: uuid.Must(uuid.NewV7()), Domain: perm.Domain(), Action: perm.ID, TargetRef: in.TargetRef,
		ParamsHash: hash, Summary: summary, RequesterID: a.StaffID,
		ReasonCode: a.ReasonCode, ReasonNote: a.ReasonNote, CaseID: a.CaseID,
		Status: staff.ApprovalPending, CreatedAt: now, ExpiresAt: now.Add(staff.ApprovalTTL), Version: 1,
	}
	e := a.Entry(staff.ActionApprovalCreate, "approval", ap.ID.String())
	e.ApprovalID = &ap.ID
	e.Details = map[string]any{"action": ap.Action, "target_ref": ap.TargetRef, "params_hash": hash}
	if err := s.Store.CreateApproval(ctx, ap, e); errors.Is(err, ports.ErrTooManyApprovals) {
		return staff.Approval{}, ErrTooMany
	} else if err != nil {
		return staff.Approval{}, fmt.Errorf("opsapprovals: create: %w", err)
	}
	return ap, nil
}

// visibility is what a viewer may list: everything with identity.staff.read,
// else the actions it may approve, plus its own requests.
func visibility(a Actor) (all bool, actions []string) {
	return opsauth.Granted(a.Roles, "identity.staff.read"), opsauth.ApprovableActions(a.Roles)
}

func visible(a Actor, ap staff.Approval) bool {
	all, actions := visibility(a)
	return all || ap.RequesterID == a.StaffID || slices.Contains(actions, ap.Action)
}

// ListInput filters a page.
type ListInput struct {
	Status string
	Domain string
	Mine   bool
	Before *uuid.UUID
	Limit  int
}

// List returns a page of the approvals the actor may see.
func (s *Service) List(ctx context.Context, a Actor, in ListInput) ([]staff.Approval, error) {
	if in.Status != "" && !validStatus(in.Status) {
		return nil, ErrInvalidInput
	}
	if in.Limit <= 0 {
		in.Limit = defaultListLimit
	}
	in.Limit = min(in.Limit, maxListLimit)
	all, actions := visibility(a)
	out, err := s.Store.ListApprovals(ctx, ports.ApprovalFilter{
		All: all, Actions: actions, Viewer: a.StaffID, Mine: in.Mine, Domain: in.Domain,
		Status: in.Status, Before: in.Before, Limit: in.Limit,
	})
	if err != nil {
		return nil, fmt.Errorf("opsapprovals: list: %w", err)
	}
	return out, nil
}

func validStatus(s string) bool {
	switch staff.ApprovalStatus(s) {
	case staff.ApprovalPending, staff.ApprovalApproved, staff.ApprovalRejected, staff.ApprovalExpired,
		staff.ApprovalCancelled, staff.ApprovalExecuting, staff.ApprovalExecuted, staff.ApprovalExecutionFailed:
		return true
	}
	return false
}

// Load returns an approval without a visibility check (for resolvers that
// choose the permission of a route).
func (s *Service) Load(ctx context.Context, id uuid.UUID) (staff.Approval, error) {
	ap, err := s.Store.ApprovalByID(ctx, id)
	if errors.Is(err, ports.ErrStaffNotFound) {
		return staff.Approval{}, ErrNotFound
	}
	if err != nil {
		return staff.Approval{}, fmt.Errorf("opsapprovals: load: %w", err)
	}
	return ap, nil
}

// Get returns one approval the actor may see (404 otherwise).
func (s *Service) Get(ctx context.Context, a Actor, id uuid.UUID) (staff.Approval, error) {
	ap, err := s.Load(ctx, id)
	if err != nil {
		return staff.Approval{}, err
	}
	if !visible(a, ap) {
		return staff.Approval{}, ErrNotFound
	}
	return ap, nil
}

// DecideInput is a decision.
type DecideInput struct {
	Approve bool
	Note    string
	Version *int64 // If-Match, optional
}

// Decide approves or rejects. The approver holds the action's approved_by
// (the guard introspected it), is not the requester, is not the target, and
// is a PLATFORM_ADMIN when the approval grants a privileged role.
func (s *Service) Decide(ctx context.Context, a Actor, id uuid.UUID, in DecideInput) (staff.Approval, error) {
	if len([]rune(in.Note)) > 500 || strings.ContainsRune(in.Note, 0) {
		return staff.Approval{}, ErrInvalidInput
	}
	ap, err := s.Load(ctx, id)
	if err != nil {
		return staff.Approval{}, err
	}
	perm, err := Approvable(ap.Action)
	if err != nil {
		return staff.Approval{}, err
	}
	now := s.now()
	switch {
	case !opsauth.Granted(a.Roles, perm.ApprovedBy):
		return staff.Approval{}, ErrNotApprover
	case ap.RequesterID == a.StaffID || staff.TargetsStaff(ap.TargetRef, a.StaffID):
		return staff.Approval{}, ErrSelfApproval
	case ap.Status != staff.ApprovalPending:
		return staff.Approval{}, ErrNotPending
	case !now.Before(ap.ExpiresAt):
		return staff.Approval{}, ErrExpired
	case in.Version != nil && *in.Version != ap.Version:
		return staff.Approval{}, ErrNotPending
	}
	if !mayApprove(ap, a.Roles) {
		return staff.Approval{}, ErrAdminRequired
	}
	decision := "REJECT"
	if in.Approve {
		decision = "APPROVE"
	}
	e := a.Entry(staff.ActionApprovalDecide, "approval", ap.ID.String())
	e.ApprovalID = &ap.ID
	e.Details = map[string]any{"decision": decision, "action": ap.Action, "target_ref": ap.TargetRef}
	if err := s.Store.DecideApproval(ctx, ap.ID, ap.Version, a.StaffID, in.Approve, in.Note, now, e); errors.Is(err, ports.ErrApprovalState) {
		return staff.Approval{}, ErrNotPending
	} else if err != nil {
		return staff.Approval{}, fmt.Errorf("opsapprovals: decide: %w", err)
	}
	return s.Load(ctx, id)
}

// mayApprove reports whether roles may approve ap: the action's approved_by,
// and PLATFORM_ADMIN when a privileged role is granted.
func mayApprove(ap staff.Approval, roles []string) bool {
	perm, err := Approvable(ap.Action)
	if err != nil || !opsauth.Granted(roles, perm.ApprovedBy) {
		return false
	}
	return !slices.ContainsFunc(staff.SummaryRoles(ap.Summary), opsauth.Privileged) || slices.Contains(roles, "PLATFORM_ADMIN")
}

// Cancel withdraws a pending approval; only its requester may.
func (s *Service) Cancel(ctx context.Context, a Actor, id uuid.UUID) error {
	ap, err := s.Load(ctx, id)
	if err != nil {
		return err
	}
	if ap.RequesterID != a.StaffID {
		return ErrNotRequester
	}
	e := a.Entry(staff.ActionApprovalCancel, "approval", ap.ID.String())
	e.ApprovalID = &ap.ID
	if err := s.Store.CancelApproval(ctx, ap.ID, a.StaffID, s.now(), e); errors.Is(err, ports.ErrApprovalState) {
		return ErrNotPending
	} else if err != nil {
		return fmt.Errorf("opsapprovals: cancel: %w", err)
	}
	return nil
}

// Claim moves an approval to EXECUTING for the operation presented by an
// executing service. A refusal returns *ClaimError.
func (s *Service) Claim(ctx context.Context, id uuid.UUID, c ports.ClaimRequest) (staff.Approval, error) {
	if c.Service == "" || c.Action == "" || c.RequesterID == uuid.Nil || len(c.ParamsHash) != 64 || !staff.ValidTargetRef(c.TargetRef) {
		return staff.Approval{}, &ClaimError{Detail: ports.ClaimMismatch}
	}
	e := staff.OperatorEntry(c.RequesterID, staff.ActionApprovalClaim, "approval", id.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.ApprovalID = &id
	e.Details = map[string]any{"service": c.Service, "action": c.Action}
	c.MayApprove = mayApprove
	ap, detail, err := s.Store.ClaimApproval(ctx, id, c, s.now(), e)
	if err != nil {
		return staff.Approval{}, fmt.Errorf("opsapprovals: claim: %w", err)
	}
	if detail != "" {
		return staff.Approval{}, &ClaimError{Detail: detail}
	}
	return ap, nil
}

// Complete ends an EXECUTING approval of service. auditID is the domain
// audit row (uuid.Nil when the execution failed before writing one).
func (s *Service) Complete(ctx context.Context, id uuid.UUID, service string, executed bool, auditID uuid.UUID) error {
	outcome := staff.ApprovalExecutionFailed
	if executed {
		outcome = staff.ApprovalExecuted
	}
	e := staff.SystemEntry(staff.ActionApprovalComplete, "approval", id.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.ApprovalID = &id
	e.Details = map[string]any{"service": service, "outcome": string(outcome)}
	if auditID != uuid.Nil {
		e.Details["audit_id"] = auditID.String()
	}
	err := s.Store.CompleteApproval(ctx, id, service, executed, auditID, s.now(), e)
	switch {
	case errors.Is(err, ports.ErrStaffNotFound):
		return ErrNotFound
	case errors.Is(err, ports.ErrApprovalState):
		return ErrCompleteState
	case err != nil:
		return fmt.Errorf("opsapprovals: complete: %w", err)
	}
	return nil
}
