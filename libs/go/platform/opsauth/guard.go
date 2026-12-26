package opsauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/google/uuid"
)

// Request headers of /ops/v1 writes (contracts/ops/ops-audit.md).
const (
	HeaderReason      = "X-Glitch-Ops-Reason"
	HeaderNote        = "X-Glitch-Ops-Note"
	HeaderCaseID      = "X-Glitch-Case-Id"
	HeaderApprovalID  = "X-Glitch-Approval-Id"
	HeaderBreakglass  = "X-Glitch-Breakglass-Id"
	HeaderIdempotency = "Idempotency-Key"
)

// StepUpWindow is how recent the last MFA must be for T2 and T3 actions.
const StepUpWindow = 5 * time.Minute

// MaxNoteRunes bounds X-Glitch-Ops-Note.
const MaxNoteRunes = 500

// Principal is the verified operator of one /ops request.
type Principal struct {
	Claims         Claims
	Decision       *Decision // nil on T0 routes (no introspection)
	Permission     Permission
	PolicyVersion  int
	ReasonCode     string
	ReasonNote     string
	CaseID         *uuid.UUID
	ApprovalID     *uuid.UUID
	BreakglassID   *uuid.UUID
	IdempotencyKey string
	RequestID      string
	CorrelationID  string
	// Approval is the approval claimed for this request by RequireApproved
	// (nil on other routes). The handler completes it with Approvals.Complete.
	Approval *Claimed

	recordDenial func(reason string)
}

// LinkedUserID is the user account linked to the operator, when known.
func (p Principal) LinkedUserID() *uuid.UUID {
	if p.Decision == nil {
		return nil
	}
	return p.Decision.LinkedUserID
}

type ctxKey struct{}

// PrincipalFrom returns the principal set by Guard.Require.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// WithPrincipal stores p in ctx (tests and in-process callers).
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// RecordDenial audits (OnDeny) a refusal the handler decided itself after the
// guard let the request through, such as a self approval. Outside a guarded
// request it does nothing.
func RecordDenial(ctx context.Context, reason string) {
	if p, ok := PrincipalFrom(ctx); ok && p.recordDenial != nil {
		p.recordDenial(reason)
	}
}

// Denial describes a refused /ops request after the token verified. Services
// record it as an audit row with outcome DENIED.
type Denial struct {
	Permission   Permission
	Claims       Claims
	Reason       string // one of the Denied* codes
	ReasonCode   string // X-Glitch-Ops-Reason when given
	TargetPath   string // r.URL.Path, for the audit target
	RequestID    string
	Correlation  string
	PolicyVer    int
	ApprovalID   *uuid.UUID
	CaseID       *uuid.UUID
	OccurredAt   time.Time
	IdempotencyK string
}

// Guard enforces ops authentication and RBAC on a service's /ops routes.
type Guard struct {
	Service    string // metrics label, e.g. "payment"
	Verifier   *Verifier
	Introspect Introspector
	// OnDeny records refusals (audit outcome DENIED). Optional; errors are
	// logged by the implementation, never shown to the caller.
	OnDeny func(ctx context.Context, d Denial)
	// Approvals claims the approval of RequireApproved routes; nil makes
	// them answer 503 (fail closed).
	Approvals Approvals
	Now       func() time.Time
}

// ClaimFunc describes the approved operation of a request: target and
// params_hash (ParamsHash of the parameters that matter). The guard sets
// Service, Action and RequesterID itself. It may read r.Body if it restores
// it for the handler.
type ClaimFunc func(r *http.Request, p Principal) (Claim, error)

// Checks are the checks of contracts/ops/ops-auth.md after the role check.
// ChecksFor derives them from the tier; RequireDynamic routes choose them.
type Checks struct {
	Introspect  bool // live session and roles from Identity (T1+)
	StepUp      bool // MFA within StepUpWindow (T2+)
	Reason      bool // X-Glitch-Ops-Reason from the catalogue (T1+)
	Idempotency bool // Idempotency-Key (T2+)
	Approval    bool // a claimed approval (T3 actions)
}

// ChecksFor is what the tier of p requires.
func ChecksFor(p Permission) Checks {
	return Checks{
		Introspect: p.Tier >= T1, StepUp: p.Tier.NeedsStepUp(), Reason: p.Tier.NeedsReason(),
		Idempotency: p.Tier.NeedsIdempotencyKey(), Approval: p.NeedsApproval(),
	}
}

// RequestError is a refusal a Resolver decides itself (unknown target,
// action that cannot be approved); the guard writes it and audits it.
type RequestError struct {
	Status int
	Code   string
	Msg    string
}

func (e *RequestError) Error() string { return "opsauth: " + e.Code }

// Resolver picks the permission and checks of a request whose permission
// depends on its target, for example the approved_by permission of the
// approval being decided. It runs after the token verified and may read
// r.Body if it restores it. A *RequestError is answered as is; any other
// error is a 503. Checks.Approval is ignored: such routes are not executed
// under an approval.
type Resolver func(r *http.Request, claims Claims) (permID string, c Checks, err error)

// Require wraps next with the checks of contracts/ops/ops-auth.md for perm.
// It panics at registration when perm is not in the catalogue, is
// grant_only, or needs an approval (use RequireApproved).
func (g *Guard) Require(permID string, next http.Handler) http.Handler {
	perm := MustLookup(permID)
	if perm.NeedsApproval() {
		panic("opsauth: " + permID + " needs an approval; use RequireApproved")
	}
	if perm.GrantOnly {
		panic("opsauth: " + permID + " is grant_only; use the break-glass check")
	}
	return g.handler(func(*http.Request, Claims) (Permission, Checks, error) { return perm, ChecksFor(perm), nil }, nil, next)
}

// RequireApproved is Require for actions that need an approval: before next
// runs, the approval named by X-Glitch-Approval-Id is claimed for exactly
// this operation (same action, target, params and requester), so a handler
// cannot forget the check and a random id never passes.
func (g *Guard) RequireApproved(permID string, claim ClaimFunc, next http.Handler) http.Handler {
	perm := MustLookup(permID)
	if !perm.NeedsApproval() {
		panic("opsauth: " + permID + " needs no approval; use Require")
	}
	if perm.GrantOnly {
		panic("opsauth: " + permID + " is grant_only; use the break-glass check")
	}
	if claim == nil {
		panic("opsauth: RequireApproved needs a ClaimFunc")
	}
	return g.handler(func(*http.Request, Claims) (Permission, Checks, error) { return perm, ChecksFor(perm), nil }, claim, next)
}

// RequireDynamic wraps next with the checks resolve chooses per request.
func (g *Guard) RequireDynamic(resolve Resolver, next http.Handler) http.Handler {
	if resolve == nil {
		panic("opsauth: RequireDynamic needs a Resolver")
	}
	return g.handler(func(r *http.Request, c Claims) (Permission, Checks, error) {
		id, checks, err := resolve(r, c)
		if err != nil {
			return Permission{}, Checks{}, err
		}
		perm, ok := Lookup(id)
		if !ok || perm.GrantOnly {
			return Permission{}, Checks{}, fmt.Errorf("opsauth: resolver chose %q", id)
		}
		checks.Approval = false
		return perm, checks, nil
	}, nil, next)
}

type resolveFunc func(r *http.Request, c Claims) (Permission, Checks, error)

func (g *Guard) handler(resolve resolveFunc, claim ClaimFunc, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if g == nil || g.Verifier == nil {
			WriteError(w, http.StatusServiceUnavailable, "ops_disabled", "ops routes are not configured")
			return
		}
		now := time.Now
		if g.Now != nil {
			now = g.Now
		}
		ctx := r.Context()
		claims, err := g.Verifier.Verify(ctx, r.Header.Get("Authorization"))
		switch {
		case errors.Is(err, ErrUnavailable):
			WriteError(w, http.StatusServiceUnavailable, "authority_unavailable", "ops authority unavailable")
			return
		case err != nil:
			WriteError(w, http.StatusUnauthorized, "unauthorized", "a valid ops token is required")
			return
		}
		p := Principal{
			Claims: claims, PolicyVersion: PolicyVersion,
			RequestID: obs.RequestID(ctx), CorrelationID: obs.CorrelationID(ctx),
		}
		headersOK := g.readHeaders(&p, r)
		record := func(code string) {
			if g.OnDeny != nil {
				g.OnDeny(ctx, Denial{
					Permission: p.Permission, Claims: claims, Reason: code, ReasonCode: p.ReasonCode,
					TargetPath: r.URL.Path, RequestID: p.RequestID, Correlation: p.CorrelationID,
					PolicyVer: PolicyVersion, ApprovalID: p.ApprovalID, CaseID: p.CaseID,
					OccurredAt: now(), IdempotencyK: p.IdempotencyKey,
				})
			}
		}
		deny := func(status int, code, msg string, extra map[string]any) {
			actions.WithLabelValues(g.Service, labelOr(p.Permission.ID), p.Permission.Tier.String(), "denied").Inc()
			record(code)
			writeErrorExtra(w, status, code, msg, extra)
		}
		perm, checks, err := resolve(r, claims)
		if err != nil {
			var re *RequestError
			if errors.As(err, &re) {
				deny(re.Status, re.Code, re.Msg, nil)
				return
			}
			WriteError(w, http.StatusServiceUnavailable, "authority_unavailable", "ops authority unavailable")
			return
		}
		p.Permission = perm
		// Headers are read before any refusal, so every DENIED row carries
		// the reason, case and approval.
		if !headersOK {
			deny(http.StatusBadRequest, DeniedInvalidHeader, "malformed ops header", nil)
			return
		}
		if claims.PermVer > PolicyVersion {
			deny(http.StatusServiceUnavailable, DeniedPolicyOutdated, "this service has an older permission catalogue", nil)
			return
		}
		if !Granted(claims.Roles, perm.ID) {
			deny(http.StatusForbidden, DeniedPermission, "missing permission "+perm.ID, nil)
			return
		}
		mfaAt := claims.MFAAt
		if checks.Introspect {
			if g.Introspect == nil {
				WriteError(w, http.StatusServiceUnavailable, "authority_unavailable", "ops authority unavailable")
				return
			}
			d, err := g.Introspect.Introspect(ctx, IntrospectRequest{SessionID: claims.SessionID, StaffID: claims.StaffID, Permission: perm.ID})
			if err != nil {
				WriteError(w, http.StatusServiceUnavailable, "authority_unavailable", "ops authority unavailable")
				return
			}
			if d.PolicyVersion > PolicyVersion {
				deny(http.StatusServiceUnavailable, DeniedPolicyOutdated, "this service has an older permission catalogue", nil)
				return
			}
			if !d.Active || !d.Allowed || d.StaffID != claims.StaffID {
				reason := d.DeniedReason
				if reason == "" {
					reason = DeniedPermission
				}
				status := http.StatusForbidden
				if reason == DeniedSessionInactive || reason == DeniedStaffInactive || reason == DeniedSubjectMismatch {
					status = http.StatusUnauthorized
				}
				deny(status, reason, "the ops session may not do this", nil)
				return
			}
			p.Decision = &d
			p.PolicyVersion = d.PolicyVersion
			mfaAt = time.Unix(d.MFAAt, 0)
		}
		if checks.StepUp && now().Sub(mfaAt) > StepUpWindow {
			deny(http.StatusForbidden, DeniedStepUp, "confirm with MFA again", nil)
			return
		}
		if checks.Reason && !ValidReason(p.ReasonCode) {
			deny(http.StatusBadRequest, DeniedReasonMissing, HeaderReason+" must be a reason code", map[string]any{"reason_codes": ReasonCodes()})
			return
		}
		if checks.Idempotency && p.IdempotencyKey == "" {
			deny(http.StatusBadRequest, DeniedIdempotencyKey, HeaderIdempotency+" is required", nil)
			return
		}
		if checks.Approval && p.ApprovalID == nil {
			deny(http.StatusForbidden, DeniedApprovalRequired, "this action needs an approval",
				map[string]any{"approval_template": map[string]any{"action": perm.ID, "approved_by": perm.ApprovedBy}})
			return
		}
		if checks.Approval {
			if claim == nil || g.Approvals == nil {
				WriteError(w, http.StatusServiceUnavailable, "authority_unavailable", "ops authority unavailable")
				return
			}
			c, err := claim(r, p)
			if err != nil {
				deny(http.StatusBadRequest, DeniedInvalidHeader, "the request does not describe an approvable operation", nil)
				return
			}
			c.Service, c.Action, c.RequesterID = g.Service, perm.ID, claims.StaffID
			claimed, err := g.Approvals.Claim(ctx, *p.ApprovalID, c)
			switch {
			case errors.Is(err, ErrApprovalInvalid):
				deny(http.StatusConflict, DeniedApprovalInvalid, "the approval does not match, is used or has expired", nil)
				return
			case err != nil:
				WriteError(w, http.StatusServiceUnavailable, "authority_unavailable", "ops authority unavailable")
				return
			}
			p.Approval = &claimed
		}
		refused := false
		p.recordDenial = func(reason string) { refused = true; record(reason) }
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r.WithContext(WithPrincipal(ctx, p)))
		outcome := "succeeded"
		switch {
		case refused:
			outcome = "denied"
		case rec.status >= 400:
			outcome = "failed"
		}
		actions.WithLabelValues(g.Service, perm.ID, perm.Tier.String(), outcome).Inc()
	})
}

// labelOr keeps the action label bounded before the permission is known.
func labelOr(id string) string {
	if id == "" {
		return "unresolved"
	}
	return id
}

func (g *Guard) readHeaders(p *Principal, r *http.Request) bool {
	h := r.Header
	p.ReasonCode = h.Get(HeaderReason)
	if v := h.Get(HeaderNote); v != "" {
		note, err := url.PathUnescape(v)
		if err != nil || !utf8.ValidString(note) || utf8.RuneCountInString(note) > MaxNoteRunes {
			return false
		}
		p.ReasonNote = note
	}
	for _, f := range []struct {
		name string
		dst  **uuid.UUID
	}{{HeaderCaseID, &p.CaseID}, {HeaderApprovalID, &p.ApprovalID}, {HeaderBreakglass, &p.BreakglassID}} {
		if v := h.Get(f.name); v != "" {
			id, err := uuid.Parse(v)
			if err != nil || id == uuid.Nil {
				return false
			}
			*f.dst = &id
		}
	}
	if v := h.Get(HeaderIdempotency); v != "" {
		if !validIdempotencyKey(v) {
			return false
		}
		p.IdempotencyKey = v
	}
	return true
}

func validIdempotencyKey(v string) bool {
	if len(v) < 8 || len(v) > 128 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if v[i] < 0x21 || v[i] > 0x7e {
			return false
		}
	}
	return true
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status, s.wroteHeader = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// WriteError writes {"error": code, "message": msg}.
func WriteError(w http.ResponseWriter, status int, code, msg string) {
	writeErrorExtra(w, status, code, msg, nil)
}

func writeErrorExtra(w http.ResponseWriter, status int, code, msg string, extra map[string]any) {
	body := map[string]any{"error": code, "message": msg}
	for k, v := range extra {
		body[k] = v
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
