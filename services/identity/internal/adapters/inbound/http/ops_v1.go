package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/application/opsapprovals"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffadmin"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// OpsV1Deps wires Identity's own /ops/v1 routes (approvals and staff
// administration). Guard verifies Identity's ops tokens in process.
type OpsV1Deps struct {
	Guard     *opsauth.Guard
	Approvals *opsapprovals.Service
	Staff     *staffadmin.Service
}

const opsBodyLimit = 16 << 10

// bufferBody reads the body once and puts it back, so a resolver or claim
// function and then the handler can both read it.
func bufferBody(r *http.Request) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, opsBodyLimit+1))
	if err != nil || len(b) > opsBodyLimit {
		return nil, errors.New("body too large")
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	return b, nil
}

func decodeStrict(b []byte, v any) error {
	if len(bytes.TrimSpace(b)) == 0 {
		b = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func readJSON(r *http.Request, v any) error {
	b, err := bufferBody(r)
	if err != nil {
		return err
	}
	return decodeStrict(b, v)
}

func badRequest(msg string) *opsauth.RequestError {
	return &opsauth.RequestError{Status: http.StatusBadRequest, Code: "invalid_input", Msg: msg}
}

func actorOf(r *http.Request) (opsapprovals.Actor, opsauth.Principal) {
	p, _ := opsauth.PrincipalFrom(r.Context())
	return opsapprovals.ActorFrom(p), p
}

func pathID(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	return id, err == nil && id != uuid.Nil
}

func registerOpsV1(mux *http.ServeMux, d OpsV1Deps, internalMW func(http.Handler) http.Handler) {
	if d.Guard == nil || d.Approvals == nil || d.Staff == nil {
		mux.Handle("/ops/v1/", opsDisabled())
		mux.Handle("POST /internal/v1/ops/approvals/{id}/claim", opsDisabled())
		mux.Handle("POST /internal/v1/ops/approvals/{id}/complete", opsDisabled())
		return
	}
	g, ap, st := d.Guard, d.Approvals, d.Staff

	// Approvals (contracts/ops/ops-approvals.md).
	mux.Handle("GET /ops/v1/approvals", g.RequireDynamic(readerPermission, handleListApprovals(ap)))
	mux.Handle("GET /ops/v1/approvals/{id}", g.RequireDynamic(readerPermission, handleGetApproval(ap)))
	mux.Handle("POST /ops/v1/approvals", g.RequireDynamic(createPermission, handleCreateApproval(ap)))
	mux.Handle("POST /ops/v1/approvals/{id}/decision", g.RequireDynamic(decisionPermission(ap), handleDecideApproval(ap)))
	mux.Handle("POST /ops/v1/approvals/{id}/cancel", g.RequireDynamic(cancelPermission(ap), handleCancelApproval(ap)))
	mux.Handle("POST /internal/v1/ops/approvals/{id}/claim", internalMW(handleClaimApproval(ap)))
	mux.Handle("POST /internal/v1/ops/approvals/{id}/complete", internalMW(handleCompleteApproval(ap)))

	// Staff (contracts/ops/identity-ops.md, routes 1–8).
	mux.Handle("GET /ops/v1/staff", g.Require("identity.staff.read", handleListStaff(st)))
	mux.Handle("GET /ops/v1/staff/{id}", g.Require("identity.staff.read", handleGetStaff(st)))
	mux.Handle("GET /ops/v1/staff/{id}/sessions", g.Require("identity.staff.read", handleStaffSessions(st)))
	mux.Handle("POST /ops/v1/staff/invite", g.RequireApproved("identity.staff.manage", claimInvite, handleInviteStaff(st)))
	mux.Handle("POST /ops/v1/staff/{id}/roles", g.RequireApproved("identity.role.assign", claimRoles, handleChangeRoles(st)))
	mux.Handle("POST /ops/v1/staff/{id}/status", g.RequireApproved("identity.staff.manage", claimStatus, handleStaffStatus(st)))
	mux.Handle("POST /ops/v1/staff/{id}/mfa/reset", g.RequireApproved("identity.staff.mfa_reset", claimMFAReset, handleResetMFA(st)))
	mux.Handle("DELETE /ops/v1/staff/{id}/sessions", g.Require("identity.staff.sessions_revoke", handleRevokeStaffSessions(st)))
	mux.Handle("DELETE /ops/v1/staff/{id}/sessions/{sid}", g.Require("identity.staff.sessions_revoke", handleRevokeStaffSessions(st)))
}

// --- resolvers: the permission of approval routes depends on the request.

// readerPermission lets any operator read the approvals it may see: with
// identity.staff.read all of them, else those of the domains it approves and
// its own requests. The permission named is one the token's roles grant.
func readerPermission(_ *http.Request, c opsauth.Claims) (string, opsauth.Checks, error) {
	if opsauth.Granted(c.Roles, "identity.staff.read") {
		return "identity.staff.read", opsauth.Checks{}, nil
	}
	for _, p := range opsauth.Permissions() {
		if (p.Approve || p.NeedsApproval()) && !p.GrantOnly && opsauth.Granted(c.Roles, p.ID) {
			return p.ID, opsauth.Checks{}, nil
		}
	}
	return "", opsauth.Checks{}, &opsauth.RequestError{Status: http.StatusForbidden, Code: opsauth.DeniedPermission, Msg: "no approval may be seen"}
}

// writeChecks: a fresh MFA and a reason, introspected.
var writeChecks = opsauth.Checks{Introspect: true, StepUp: true, Reason: true}

// createPermission: the requester must hold the action itself.
func createPermission(r *http.Request, _ opsauth.Claims) (string, opsauth.Checks, error) {
	var req struct {
		Action string `json:"action"`
	}
	b, err := bufferBody(r)
	if err != nil {
		return "", opsauth.Checks{}, badRequest("invalid JSON body")
	}
	if err := json.Unmarshal(b, &req); err != nil {
		return "", opsauth.Checks{}, badRequest("invalid JSON body")
	}
	if _, err := opsapprovals.Approvable(req.Action); err != nil {
		return "", opsauth.Checks{}, &opsauth.RequestError{Status: http.StatusBadRequest, Code: "not_approvable", Msg: "the action is not a T3 action"}
	}
	return req.Action, writeChecks, nil
}

func loadForRoute(ap *opsapprovals.Service, r *http.Request) (staff.Approval, error) {
	id, ok := pathID(r, "id")
	if !ok {
		return staff.Approval{}, &opsauth.RequestError{Status: http.StatusNotFound, Code: "not_found", Msg: "approval not found"}
	}
	a, err := ap.Load(r.Context(), id)
	if errors.Is(err, opsapprovals.ErrNotFound) {
		return staff.Approval{}, &opsauth.RequestError{Status: http.StatusNotFound, Code: "not_found", Msg: "approval not found"}
	}
	return a, err
}

// decisionPermission: the approver must hold the action's approved_by.
func decisionPermission(ap *opsapprovals.Service) opsauth.Resolver {
	return func(r *http.Request, _ opsauth.Claims) (string, opsauth.Checks, error) {
		a, err := loadForRoute(ap, r)
		if err != nil {
			return "", opsauth.Checks{}, err
		}
		perm, err := opsapprovals.Approvable(a.Action)
		if err != nil {
			return "", opsauth.Checks{}, &opsauth.RequestError{Status: http.StatusBadRequest, Code: "not_approvable", Msg: "the action is not a T3 action"}
		}
		return perm.ApprovedBy, writeChecks, nil
	}
}

// cancelPermission: the requester, who holds the action.
func cancelPermission(ap *opsapprovals.Service) opsauth.Resolver {
	return func(r *http.Request, _ opsauth.Claims) (string, opsauth.Checks, error) {
		a, err := loadForRoute(ap, r)
		if err != nil {
			return "", opsauth.Checks{}, err
		}
		return a.Action, opsauth.Checks{Introspect: true, Reason: true}, nil
	}
}

// --- claim functions: the approved operation of each Identity T3 route.

func paramsClaim(target string, params map[string]any) (opsauth.Claim, error) {
	h, err := opsauth.ParamsHash(params)
	if err != nil {
		return opsauth.Claim{}, err
	}
	return opsauth.Claim{TargetRef: target, ParamsHash: h}, nil
}

type inviteRequest struct {
	Email       string   `json:"email"`
	DisplayName string   `json:"display_name"`
	Roles       []string `json:"roles"`
}

func claimInvite(r *http.Request, _ opsauth.Principal) (opsauth.Claim, error) {
	var req inviteRequest
	if err := readJSON(r, &req); err != nil {
		return opsauth.Claim{}, err
	}
	return paramsClaim(staff.NewStaffTarget, staffadmin.InviteParams(req.Email, req.DisplayName, req.Roles))
}

type rolesRequest struct {
	Grant     []string `json:"grant"`
	Revoke    []string `json:"revoke"`
	ExpiresAt *string  `json:"expires_at"`
}

func (q rolesRequest) expires() (*time.Time, error) {
	if q.ExpiresAt == nil || *q.ExpiresAt == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *q.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func claimRoles(r *http.Request, _ opsauth.Principal) (opsauth.Claim, error) {
	id, ok := pathID(r, "id")
	var req rolesRequest
	if !ok || readJSON(r, &req) != nil {
		return opsauth.Claim{}, errors.New("invalid request")
	}
	exp, err := req.expires()
	if err != nil {
		return opsauth.Claim{}, err
	}
	return paramsClaim(staff.StaffTarget(id), staffadmin.RolesParams(id, req.Grant, req.Revoke, exp))
}

type statusRequest struct {
	Status string `json:"status"`
}

func claimStatus(r *http.Request, _ opsauth.Principal) (opsauth.Claim, error) {
	id, ok := pathID(r, "id")
	var req statusRequest
	if !ok || readJSON(r, &req) != nil {
		return opsauth.Claim{}, errors.New("invalid request")
	}
	return paramsClaim(staff.StaffTarget(id), staffadmin.StatusParams(id, req.Status))
}

func claimMFAReset(r *http.Request, _ opsauth.Principal) (opsauth.Claim, error) {
	id, ok := pathID(r, "id")
	if !ok {
		return opsauth.Claim{}, errors.New("invalid request")
	}
	return paramsClaim(staff.StaffTarget(id), staffadmin.MFAResetParams(id))
}

// --- responses

func timeOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func approvalJSON(a staff.Approval) map[string]any {
	summary := a.Summary
	if summary == nil {
		summary = map[string]any{}
	}
	return map[string]any{
		"id": a.ID, "domain": a.Domain, "action": a.Action, "target_ref": a.TargetRef,
		"params_hash": a.ParamsHash, "params_summary": summary, "requester_id": a.RequesterID,
		"reason_code": a.ReasonCode, "reason_note": a.ReasonNote, "case_id": a.CaseID, "status": a.Status,
		"approver_id": a.ApproverID, "decision_note": a.DecisionNote, "decided_at": timeOrNil(a.DecidedAt),
		"claimed_at": timeOrNil(a.ClaimedAt), "executing_service": a.ExecutingService,
		"completed_at": timeOrNil(a.CompletedAt), "audit_id": a.AuditID,
		"created_at": a.CreatedAt.UTC().Format(time.RFC3339), "expires_at": a.ExpiresAt.UTC().Format(time.RFC3339),
		"version": a.Version,
	}
}

// governanceDenials are the refusals decided after the guard; each is a
// DENIED audit row like the guard's own.
var governanceDenials = []struct {
	err    error
	reason string
}{
	{opsapprovals.ErrSelfApproval, "self_approval"}, {opsapprovals.ErrAdminRequired, "admin_required"},
	{opsapprovals.ErrNotRequester, "not_requester"}, {opsapprovals.ErrNotApprover, opsauth.DeniedPermission},
	{staffadmin.ErrSelfAssignment, "self_assignment"}, {staffadmin.ErrSelfAction, "self_action"},
	{staffadmin.ErrLastAdmin, "last_admin"},
}

func writeOpsV1Error(w http.ResponseWriter, r *http.Request, err error) {
	for _, d := range governanceDenials {
		if errors.Is(err, d.err) {
			opsauth.RecordDenial(r.Context(), d.reason)
		}
	}
	switch {
	case errors.Is(err, opsapprovals.ErrInvalidInput), errors.Is(err, staffadmin.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid input")
	case errors.Is(err, opsapprovals.ErrNotApprovable):
		writeError(w, http.StatusBadRequest, "not_approvable", "the action is not a T3 action")
	case errors.Is(err, opsapprovals.ErrNotFound), errors.Is(err, staffadmin.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, opsapprovals.ErrSelfApproval):
		writeError(w, http.StatusForbidden, "self_approval", "an approver never decides their own request or their own account")
	case errors.Is(err, opsapprovals.ErrAdminRequired):
		writeError(w, http.StatusForbidden, "admin_required", "a privileged role needs a PLATFORM_ADMIN approver")
	case errors.Is(err, opsapprovals.ErrNotRequester):
		writeError(w, http.StatusForbidden, "not_requester", "only the requester may cancel")
	case errors.Is(err, opsapprovals.ErrNotApprover):
		writeError(w, http.StatusForbidden, opsauth.DeniedPermission, "the approver lacks the approval permission")
	case errors.Is(err, staffadmin.ErrSelfAssignment):
		writeError(w, http.StatusForbidden, "self_assignment", "nobody changes their own roles")
	case errors.Is(err, staffadmin.ErrSelfAction):
		writeError(w, http.StatusForbidden, "self_action", "nobody acts on their own staff account")
	case errors.Is(err, opsapprovals.ErrTooMany):
		writeError(w, http.StatusConflict, "too_many_pending", "cancel or wait for your pending approvals first")
	case errors.Is(err, staffadmin.ErrMailUnavailable):
		writeError(w, http.StatusServiceUnavailable, "mail_unavailable", "staff mail is not configured")
	case errors.Is(err, opsapprovals.ErrNotPending):
		writeError(w, http.StatusConflict, "not_pending", "the approval is not pending")
	case errors.Is(err, opsapprovals.ErrExpired):
		writeError(w, http.StatusGone, "expired", "the approval has expired")
	case errors.Is(err, staffadmin.ErrInvalidTransition):
		writeError(w, http.StatusConflict, "invalid_transition", "the staff account is not in a state that allows this")
	case errors.Is(err, staffadmin.ErrExists):
		writeError(w, http.StatusConflict, "staff_exists", "a staff account already uses this email")
	case errors.Is(err, staffadmin.ErrLastAdmin):
		writeError(w, http.StatusConflict, "last_admin", "at least one ACTIVE PLATFORM_ADMIN must remain")
	case errors.Is(err, staffadmin.ErrApproval), errors.Is(err, opsapprovals.ErrCompleteState):
		writeError(w, http.StatusConflict, opsauth.DeniedApprovalInvalid, "the approval cannot be used")
	default:
		obs.Logf(r.Context(), "ops v1: internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

// --- approval handlers

func handleListApprovals(ap *opsapprovals.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, _ := actorOf(r)
		q := r.URL.Query()
		in := opsapprovals.ListInput{Status: q.Get("status"), Domain: q.Get("domain"), Mine: q.Get("mine") == "true"}
		if c := q.Get("cursor"); c != "" {
			id, err := uuid.Parse(c)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid cursor")
				return
			}
			in.Before = &id
		}
		if l := q.Get("limit"); l != "" {
			n, err := strconv.Atoi(l)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid limit")
				return
			}
			in.Limit = n
		}
		list, err := ap.List(r.Context(), a, in)
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		items := make([]map[string]any, 0, len(list))
		for _, x := range list {
			items = append(items, approvalJSON(x))
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		var next any
		if len(list) == min(limit, 50) {
			next = list[len(list)-1].ID
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
	}
}

func handleGetApproval(ap *opsapprovals.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, _ := actorOf(r)
		id, ok := pathID(r, "id")
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		x, err := ap.Get(r.Context(), a, id)
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, approvalJSON(x))
	}
}

func handleCreateApproval(ap *opsapprovals.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, _ := actorOf(r)
		var req struct {
			Action     string         `json:"action"`
			TargetRef  string         `json:"target_ref"`
			Params     map[string]any `json:"params"`
			ReasonCode string         `json:"reason_code"`
			ReasonNote string         `json:"reason_note"`
			CaseID     *uuid.UUID     `json:"case_id"`
		}
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		// The body may restate the reason; the verified headers decide.
		if req.ReasonCode != "" && req.ReasonCode != a.ReasonCode {
			writeError(w, http.StatusBadRequest, "invalid_input", "reason_code differs from "+opsauth.HeaderReason)
			return
		}
		if a.ReasonNote == "" {
			a.ReasonNote = req.ReasonNote
		}
		if a.CaseID == nil {
			a.CaseID = req.CaseID
		}
		x, err := ap.Create(r.Context(), a, opsapprovals.CreateInput{Action: req.Action, TargetRef: req.TargetRef, Params: req.Params})
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id": x.ID, "status": x.Status, "params_hash": x.ParamsHash, "expires_at": x.ExpiresAt.UTC().Format(time.RFC3339),
		})
	}
}

func handleDecideApproval(ap *opsapprovals.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, _ := actorOf(r)
		id, _ := pathID(r, "id")
		var req struct {
			Decision string `json:"decision"`
			Note     string `json:"note"`
		}
		if err := readJSON(r, &req); err != nil || (req.Decision != "APPROVE" && req.Decision != "REJECT") {
			writeError(w, http.StatusBadRequest, "invalid_input", "decision must be APPROVE or REJECT")
			return
		}
		in := opsapprovals.DecideInput{Approve: req.Decision == "APPROVE", Note: req.Note}
		if v := r.Header.Get("If-Match"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "If-Match must be the approval version")
				return
			}
			in.Version = &n
		}
		x, err := ap.Decide(r.Context(), a, id, in)
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, approvalJSON(x))
	}
}

func handleCancelApproval(ap *opsapprovals.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, _ := actorOf(r)
		id, _ := pathID(r, "id")
		if err := ap.Cancel(r.Context(), a, id); err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": staff.ApprovalCancelled})
	}
}

func handleClaimApproval(ap *opsapprovals.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r, "id")
		var req struct {
			Service     string    `json:"service"`
			Action      string    `json:"action"`
			TargetRef   string    `json:"target_ref"`
			ParamsHash  string    `json:"params_hash"`
			RequesterID uuid.UUID `json:"requester_id"`
		}
		// Identity claims and completes its own approvals in process only.
		if !ok || readJSON(r, &req) != nil || req.Service != callingService(r) || req.Service == "identity" {
			writeJSONError(w, http.StatusConflict, map[string]any{"error": opsauth.DeniedApprovalInvalid, "detail": string(ports.ClaimMismatch)})
			return
		}
		x, err := ap.Claim(r.Context(), id, ports.ClaimRequest{
			Service: req.Service, Action: req.Action, TargetRef: req.TargetRef, ParamsHash: req.ParamsHash, RequesterID: req.RequesterID,
		})
		var ce *opsapprovals.ClaimError
		if errors.As(err, &ce) {
			writeJSONError(w, http.StatusConflict, map[string]any{"error": opsauth.DeniedApprovalInvalid, "detail": string(ce.Detail)})
			return
		}
		if err != nil {
			obs.Logf(r.Context(), "ops approvals: claim: %v", err)
			writeError(w, http.StatusServiceUnavailable, "unavailable", "approvals unavailable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": x.ID, "reason_code": x.ReasonCode, "reason_note": x.ReasonNote, "case_id": x.CaseID, "approver_id": x.ApproverID,
		})
	}
}

func handleCompleteApproval(ap *opsapprovals.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r, "id")
		var req struct {
			Service string    `json:"service"`
			Outcome string    `json:"outcome"`
			AuditID uuid.UUID `json:"audit_id"`
		}
		if !ok || readJSON(r, &req) != nil || (req.Outcome != "EXECUTED" && req.Outcome != "EXECUTION_FAILED") ||
			(req.Outcome == "EXECUTED" && req.AuditID == uuid.Nil) || req.Service == "" || req.Service == "identity" || req.Service != callingService(r) {
			writeError(w, http.StatusBadRequest, "invalid_input", "service and outcome EXECUTED (with audit_id) or EXECUTION_FAILED are required")
			return
		}
		// Only the service that claimed may complete (repository guard).
		if err := ap.Complete(r.Context(), id, req.Service, req.Outcome == "EXECUTED", req.AuditID); err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": req.Outcome})
	}
}

func writeJSONError(w http.ResponseWriter, status int, body map[string]any) {
	writeJSON(w, status, body)
}

// --- staff handlers

func roleGrantsJSON(gs []ports.RoleGrant) []map[string]any {
	out := make([]map[string]any, 0, len(gs))
	for _, g := range gs {
		out = append(out, map[string]any{
			"role": g.Role, "granted_at": g.GrantedAt.UTC().Format(time.RFC3339),
			"expires_at": timeOrNil(g.ExpiresAt), "revoked_at": timeOrNil(g.RevokedAt), "granted_by": g.GrantedBy,
		})
	}
	return out
}

func staffJSON(s ports.StaffSummary) map[string]any {
	mfa := s.MFA
	if mfa == nil {
		mfa = []string{}
	}
	return map[string]any{
		"id": s.Account.ID, "email_masked": staff.MaskEmail(s.Account.Email), "display_name": s.Account.DisplayName,
		"status": s.Account.Status, "roles": roleGrantsJSON(s.Roles), "mfa": mfa,
		"last_login_at": timeOrNil(s.Account.LastLoginAt), "version": s.Account.Version,
	}
}

func handleListStaff(st *staffadmin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var after *uuid.UUID
		if c := q.Get("cursor"); c != "" {
			id, err := uuid.Parse(c)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid cursor")
				return
			}
			after = &id
		}
		list, err := st.List(r.Context(), q.Get("status"), q.Get("role"), after, 20)
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		items := make([]map[string]any, 0, len(list))
		for _, s := range list {
			items = append(items, staffJSON(s))
		}
		var next any
		if len(list) == 20 {
			next = list[len(list)-1].Account.ID
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
	}
}

func handleGetStaff(st *staffadmin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r, "id")
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		s, err := st.Get(r.Context(), id)
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, staffJSON(s))
	}
}

func handleStaffSessions(st *staffadmin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r, "id")
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		list, err := st.Sessions(r.Context(), id)
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		items := make([]map[string]any, 0, len(list))
		for _, s := range list {
			items = append(items, map[string]any{
				"sid": s.ID, "created_at": s.CreatedAt.UTC().Format(time.RFC3339), "last_seen_at": s.LastSeenAt.UTC().Format(time.RFC3339),
				"mfa_at": s.MFAAt.UTC().Format(time.RFC3339), "amr": s.AMR, "revoked_at": timeOrNil(s.RevokedAt), "revoke_reason": s.RevokeReason,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func approvalOf(p opsauth.Principal) uuid.UUID {
	if p.Approval != nil {
		return p.Approval.ID
	}
	return uuid.Nil
}

func handleInviteStaff(st *staffadmin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, p := actorOf(r)
		var req inviteRequest
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := st.Invite(r.Context(), a, approvalOf(p), staffadmin.InviteInput{Email: req.Email, DisplayName: req.DisplayName, Roles: req.Roles})
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		noStore(w)
		writeJSON(w, http.StatusCreated, map[string]any{
			"id": out.ID, "status": staff.StatusInvited, "mail_sent": out.Delivered,
			"invite_expires_at": out.ExpiresAt.UTC().Format(time.RFC3339),
		})
	}
}

func handleChangeRoles(st *staffadmin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, p := actorOf(r)
		id, _ := pathID(r, "id")
		var req rolesRequest
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		exp, err := req.expires()
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "expires_at must be RFC 3339")
			return
		}
		if err := st.ChangeRoles(r.Context(), a, approvalOf(p), id, staffadmin.RolesInput{Grant: req.Grant, Revoke: req.Revoke, ExpiresAt: exp}); err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		s, err := st.Get(r.Context(), id)
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, staffJSON(s))
	}
}

func handleStaffStatus(st *staffadmin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, p := actorOf(r)
		id, _ := pathID(r, "id")
		var req statusRequest
		if err := readJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		if err := st.SetStatus(r.Context(), a, approvalOf(p), id, req.Status); err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		s, err := st.Get(r.Context(), id)
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, staffJSON(s))
	}
}

func handleResetMFA(st *staffadmin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, p := actorOf(r)
		id, _ := pathID(r, "id")
		out, err := st.ResetMFA(r.Context(), a, approvalOf(p), id)
		if err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		noStore(w)
		writeJSON(w, http.StatusOK, map[string]any{"mail_sent": out.Delivered, "ticket_expires_at": out.ExpiresAt.UTC().Format(time.RFC3339)})
	}
}

func handleRevokeStaffSessions(st *staffadmin.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, _ := actorOf(r)
		id, ok := pathID(r, "id")
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		var sid *uuid.UUID
		if r.PathValue("sid") != "" {
			s, ok := pathID(r, "sid")
			if !ok {
				writeError(w, http.StatusNotFound, "not_found", "not found")
				return
			}
			sid = &s
		}
		if _, err := st.RevokeSessions(r.Context(), a, id, sid); err != nil {
			writeOpsV1Error(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
