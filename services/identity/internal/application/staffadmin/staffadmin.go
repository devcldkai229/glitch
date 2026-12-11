// Package staffadmin administers staff accounts (contracts/ops/identity-ops.md,
// routes 1–8): list and read, invite, change roles and status, reset MFA and
// end sessions. The T3 changes run under an approval the guard has already
// claimed; the change, its audit row and the completion of the approval
// commit together. When the change fails, the approval is completed as
// EXECUTION_FAILED so it is never left EXECUTING.
package staffadmin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/application/opsapprovals"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// Errors mapped by the HTTP adapter.
var (
	ErrInvalidInput      = errors.New("staffadmin: invalid input")       // 400 invalid_input
	ErrNotFound          = errors.New("staffadmin: not found")           // 404 not_found
	ErrSelfAssignment    = errors.New("staffadmin: self assignment")     // 403 self_assignment
	ErrSelfAction        = errors.New("staffadmin: self action")         // 403 self_action
	ErrInvalidTransition = errors.New("staffadmin: invalid transition")  // 409 invalid_transition
	ErrExists            = errors.New("staffadmin: staff exists")        // 409 staff_exists
	ErrLastAdmin         = errors.New("staffadmin: last platform admin") // 409 last_admin
	ErrMailUnavailable   = errors.New("staffadmin: no mail adapter")     // 503 mail_unavailable
	ErrApproval          = errors.New("staffadmin: approval missing")    // 409 approval_invalid
)

// Service holds the ports.
type Service struct {
	Store     ports.StaffAdminStore
	Approvals *opsapprovals.Service
	Mail      ports.StaffMailer // nil: invite and MFA reset answer 503
	Now       func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// fail completes a claimed approval as EXECUTION_FAILED and returns err.
func (s *Service) fail(ctx context.Context, approvalID uuid.UUID, err error) error {
	// The caller may be gone; the approval must not stay EXECUTING.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if cerr := s.Approvals.Complete(ctx, approvalID, "identity", false, uuid.Nil); cerr != nil && !errors.Is(cerr, opsapprovals.ErrCompleteState) {
		return errors.Join(err, cerr)
	}
	return err
}

func mapStore(err error) error {
	switch {
	case errors.Is(err, ports.ErrStaffNotFound):
		return ErrNotFound
	case errors.Is(err, ports.ErrStaffConflict):
		return ErrInvalidTransition
	case errors.Is(err, ports.ErrLastAdmin):
		return ErrLastAdmin
	case errors.Is(err, ports.ErrApprovalState):
		return ErrApproval
	}
	return err
}

func validRoles(roles []string) bool {
	for _, r := range roles {
		if !opsauth.KnownRole(r) {
			return false
		}
	}
	return true
}

// List returns a keyset page of staff accounts.
func (s *Service) List(ctx context.Context, status, role string, after *uuid.UUID, limit int) ([]ports.StaffSummary, error) {
	if status != "" && !slices.Contains([]staff.Status{staff.StatusInvited, staff.StatusActive, staff.StatusSuspended, staff.StatusDisabled}, staff.Status(status)) {
		return nil, ErrInvalidInput
	}
	if role != "" && !opsauth.KnownRole(role) {
		return nil, ErrInvalidInput
	}
	if limit <= 0 {
		limit = 20
	}
	return s.Store.ListStaff(ctx, status, role, after, min(limit, 50))
}

// Get returns one staff member with the role history.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (ports.StaffSummary, error) {
	out, err := s.Store.StaffDetail(ctx, id)
	return out, mapStore(err)
}

// Sessions lists the sessions of a staff member, newest first.
func (s *Service) Sessions(ctx context.Context, id uuid.UUID) ([]staff.Session, error) {
	if _, err := s.Store.StaffDetail(ctx, id); err != nil {
		return nil, mapStore(err)
	}
	return s.Store.StaffSessions(ctx, id, 50)
}

// InviteParams are the approval parameters of an invitation.
func InviteParams(email, displayName string, roles []string) map[string]any {
	return map[string]any{"email": staff.NormalizeEmail(email), "display_name": displayName, "roles": staff.SortedRoles(roles)}
}

// RolesParams are the approval parameters of a role change.
func RolesParams(id uuid.UUID, grant, revoke []string, expires *time.Time) map[string]any {
	var exp any
	if expires != nil {
		exp = expires.UTC().Format(time.RFC3339)
	}
	return map[string]any{"staff_id": id.String(), "grant": staff.SortedRoles(grant), "revoke": staff.SortedRoles(revoke), "expires_at": exp}
}

// StatusParams are the approval parameters of a status change.
func StatusParams(id uuid.UUID, to string) map[string]any {
	return map[string]any{"staff_id": id.String(), "status": to}
}

// MFAResetParams are the approval parameters of an MFA reset.
func MFAResetParams(id uuid.UUID) map[string]any { return map[string]any{"staff_id": id.String()} }

// InviteInput is a new staff member.
type InviteInput struct {
	Email       string
	DisplayName string
	Roles       []string
}

// Invited is shown once: the token goes to the invitee out of band.
type Invited struct {
	ID        uuid.UUID
	ExpiresAt time.Time
	Delivered bool // the invitation was mailed; if not, reset MFA sends another
}

// Invite creates an INVITED staff member under the claimed approval.
func (s *Service) Invite(ctx context.Context, a opsapprovals.Actor, approvalID uuid.UUID, in InviteInput) (Invited, error) {
	roles := staff.SortedRoles(in.Roles)
	if !register.ValidateEmail(in.Email) || in.DisplayName == "" || len([]rune(in.DisplayName)) > 64 || len(roles) == 0 || !validRoles(roles) {
		return Invited{}, s.fail(ctx, approvalID, ErrInvalidInput)
	}
	if s.Mail == nil {
		return Invited{}, s.fail(ctx, approvalID, ErrMailUnavailable)
	}
	token, err := staff.NewOpaque()
	if err != nil {
		return Invited{}, s.fail(ctx, approvalID, err)
	}
	now := s.now()
	id := uuid.Must(uuid.NewV7())
	granter := a.StaffID
	e := a.Entry(staff.ActionStaffInvite, "staff", id.String())
	e.ApprovalID = &approvalID
	e.Details = map[string]any{"roles": roles, "email_masked": staff.MaskEmail(in.Email)}
	expires := now.Add(staff.InviteTTL)
	err = s.Store.InviteStaff(ctx, ports.Invite{
		Account: staff.Account{ID: id, DisplayName: in.DisplayName}, Email: in.Email, EmailNorm: staff.NormalizeEmail(in.Email),
		Roles: roles, GrantedBy: &granter, ApprovalID: &approvalID,
		TicketHash: staff.HashOpaque(staff.TicketInvite, token), ExpiresAt: expires,
	}, ports.ExecutedBy{ApprovalID: approvalID}, now, e)
	if errors.Is(err, ports.ErrStaffConflict) {
		return Invited{}, s.fail(ctx, approvalID, ErrExists)
	}
	if err != nil {
		return Invited{}, s.fail(ctx, approvalID, mapStore(err))
	}
	return Invited{ID: id, ExpiresAt: expires, Delivered: s.deliver(ctx, in.Email, ports.StaffMailInvite, token)}, nil
}

// RolesInput is a role change.
type RolesInput struct {
	Grant     []string
	Revoke    []string
	ExpiresAt *time.Time
}

// ChangeRoles grants and revokes roles under the claimed approval.
func (s *Service) ChangeRoles(ctx context.Context, a opsapprovals.Actor, approvalID, id uuid.UUID, in RolesInput) error {
	if id == a.StaffID {
		return s.fail(ctx, approvalID, ErrSelfAssignment)
	}
	grant, revoke := staff.SortedRoles(in.Grant), staff.SortedRoles(in.Revoke)
	now := s.now()
	if len(grant)+len(revoke) == 0 || !validRoles(grant) || !validRoles(revoke) ||
		slices.ContainsFunc(grant, func(r string) bool { return slices.Contains(revoke, r) }) ||
		// An expiring PLATFORM_ADMIN could leave the realm without one.
		(in.ExpiresAt != nil && (!in.ExpiresAt.After(now) || slices.Contains(grant, "PLATFORM_ADMIN"))) {
		return s.fail(ctx, approvalID, ErrInvalidInput)
	}
	e := a.Entry(staff.ActionRoleChange, "staff", id.String())
	e.ApprovalID = &approvalID
	e.Details = map[string]any{"grant": grant, "revoke": revoke}
	if in.ExpiresAt != nil {
		e.Details["expires_at"] = in.ExpiresAt.UTC().Format(time.RFC3339)
	}
	err := s.Store.ChangeRoles(ctx, ports.RoleChange{StaffID: id, Grant: grant, Revoke: revoke, ExpiresAt: in.ExpiresAt, GrantedBy: a.StaffID},
		ports.ExecutedBy{ApprovalID: approvalID}, now, e)
	if err != nil {
		return s.fail(ctx, approvalID, mapStore(err))
	}
	return nil
}

// SetStatus suspends, reactivates or disables a staff member under the
// claimed approval. DISABLED is final.
func (s *Service) SetStatus(ctx context.Context, a opsapprovals.Actor, approvalID, id uuid.UUID, to string) error {
	if id == a.StaffID {
		return s.fail(ctx, approvalID, ErrSelfAction)
	}
	target := staff.Status(to)
	cur, err := s.Store.StaffDetail(ctx, id)
	if err != nil {
		return s.fail(ctx, approvalID, mapStore(err))
	}
	from := cur.Account.Status
	ok := (from == staff.StatusInvited && target == staff.StatusDisabled) ||
		(from == staff.StatusActive && target == staff.StatusSuspended) ||
		(from == staff.StatusSuspended && target == staff.StatusActive) ||
		((from == staff.StatusActive || from == staff.StatusSuspended) && target == staff.StatusDisabled)
	if !ok {
		return s.fail(ctx, approvalID, ErrInvalidTransition)
	}
	e := a.Entry(staff.ActionStaffStatus, "staff", id.String())
	e.ApprovalID = &approvalID
	e.Details = map[string]any{"from": string(from), "to": to}
	if err := s.Store.SetStaffStatus(ctx, id, from, target, ports.ExecutedBy{ApprovalID: approvalID}, s.now(), e); err != nil {
		return s.fail(ctx, approvalID, mapStore(err))
	}
	return nil
}

// Reset is a finished MFA reset.
type Reset struct {
	ExpiresAt time.Time
	Delivered bool // the ticket was mailed; if not, reset again
}

// ResetMFA removes the factors of a staff member under the claimed approval
// and mails them a ticket to enrol again (with their current password), or
// re-issues the invitation of an INVITED one.
func (s *Service) ResetMFA(ctx context.Context, a opsapprovals.Actor, approvalID, id uuid.UUID) (Reset, error) {
	if id == a.StaffID {
		return Reset{}, s.fail(ctx, approvalID, ErrSelfAction)
	}
	if s.Mail == nil {
		return Reset{}, s.fail(ctx, approvalID, ErrMailUnavailable)
	}
	cur, err := s.Store.StaffDetail(ctx, id)
	if err != nil {
		return Reset{}, s.fail(ctx, approvalID, mapStore(err))
	}
	ticket, err := staff.NewOpaque()
	if err != nil {
		return Reset{}, s.fail(ctx, approvalID, err)
	}
	now := s.now()
	kind, expires := ports.StaffMailMFAReset, now.Add(staff.MFAResetTTL)
	if cur.Account.Status == staff.StatusInvited {
		kind, expires = ports.StaffMailInvite, now.Add(staff.InviteTTL)
	}
	e := a.Entry(staff.ActionStaffMFAReset, "staff", id.String())
	e.ApprovalID = &approvalID
	err = s.Store.ResetMFA(ctx, id, staff.HashOpaque(staff.TicketInvite, ticket), expires, ports.ExecutedBy{ApprovalID: approvalID}, now, e)
	if err != nil {
		return Reset{}, s.fail(ctx, approvalID, mapStore(err))
	}
	return Reset{ExpiresAt: expires, Delivered: s.deliver(ctx, cur.Account.Email, kind, ticket)}, nil
}

// deliver mails a ticket after the change committed. A failure is reported
// in the answer, not as an error: the change stands.
func (s *Service) deliver(ctx context.Context, email, kind, ticket string) bool {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err := s.Mail.SendStaffTicket(ctx, email, kind, ticket); err != nil {
		obs.Logf(ctx, "staff mail: %s not delivered: %v", kind, err)
		return false
	}
	return true
}

// RevokeSessions ends one session (sid) or every session of a staff member.
func (s *Service) RevokeSessions(ctx context.Context, a opsapprovals.Actor, id uuid.UUID, sid *uuid.UUID) (int, error) {
	if _, err := s.Store.StaffDetail(ctx, id); err != nil {
		return 0, mapStore(err)
	}
	e := a.Entry(staff.ActionStaffSessionsRevoke, "staff", id.String())
	if sid != nil {
		e.Details = map[string]any{"sid": sid.String()}
	}
	n, err := s.Store.RevokeStaffSessions(ctx, id, sid, s.now(), e)
	if err != nil {
		return 0, fmt.Errorf("staffadmin: revoke sessions: %w", err)
	}
	return n, nil
}
