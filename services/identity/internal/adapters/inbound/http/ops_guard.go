package httpapi

import (
	"context"
	"crypto/rsa"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/application/opsapprovals"
	"github.com/devcldkai229/glitch/services/identity/internal/application/opsintrospect"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// NewOpsGuard is the guard of Identity's own /ops/v1 routes: it verifies ops
// tokens with the signer's public key, introspects and claims approvals in
// process, and records every refusal as a DENIED audit row.
func NewOpsGuard(issuer string, key func(kid string) *rsa.PublicKey, in *opsintrospect.Handler, ap *opsapprovals.Service,
	appendAudit func(context.Context, staff.AuditEntry) error) *opsauth.Guard {
	return &opsauth.Guard{
		Service: "identity",
		Verifier: &opsauth.Verifier{Issuer: issuer, Now: in.Now, Keys: func(_ context.Context, kid string) (*rsa.PublicKey, error) {
			if k := key(kid); k != nil {
				return k, nil
			}
			return nil, opsauth.ErrInvalidToken
		}},
		Introspect: introspector{in},
		Approvals:  ownApprovals{ap},
		OnDeny:     auditDenial(appendAudit),
		Now:        in.Now,
	}
}

// introspector is opsintrospect in process (opsauth.Introspector).
type introspector struct{ h *opsintrospect.Handler }

func (i introspector) Introspect(ctx context.Context, in opsauth.IntrospectRequest) (opsauth.Decision, error) {
	d, err := i.h.Handle(ctx, in)
	if err != nil {
		return opsauth.Decision{}, opsauth.ErrUnavailable
	}
	return d, nil
}

// ownApprovals claims Identity's own approvals in process (opsauth.Approvals).
type ownApprovals struct{ s *opsapprovals.Service }

func (a ownApprovals) Claim(ctx context.Context, id uuid.UUID, c opsauth.Claim) (opsauth.Claimed, error) {
	ap, err := a.s.Claim(ctx, id, ports.ClaimRequest{
		Service: c.Service, Action: c.Action, TargetRef: c.TargetRef, ParamsHash: c.ParamsHash, RequesterID: c.RequesterID,
	})
	var ce *opsapprovals.ClaimError
	if errors.As(err, &ce) {
		return opsauth.Claimed{}, opsauth.ErrApprovalInvalid
	}
	if err != nil {
		return opsauth.Claimed{}, opsauth.ErrUnavailable
	}
	out := opsauth.Claimed{ID: ap.ID, ReasonCode: ap.ReasonCode, ReasonNote: ap.ReasonNote, CaseID: ap.CaseID}
	if ap.ApproverID != nil {
		out.ApproverID = *ap.ApproverID
	}
	return out, nil
}

func (a ownApprovals) Complete(ctx context.Context, id uuid.UUID, executed bool, auditID uuid.UUID) error {
	return a.s.Complete(ctx, id, "identity", executed, auditID)
}

// auditDenial writes a DENIED identity.ops_audit row for a refused request.
func auditDenial(appendAudit func(context.Context, staff.AuditEntry) error) func(context.Context, opsauth.Denial) {
	return func(ctx context.Context, d opsauth.Denial) {
		action := d.Permission.ID
		if action == "" {
			action = "identity.ops.request"
		}
		e := staff.OperatorEntry(d.Claims.StaffID, action, "request", clipPath(d.TargetPath), staff.OutcomeDenied, d.PolicyVer)
		sid := d.Claims.SessionID
		e.OpsSessionID = &sid
		e.DeniedReason = d.Reason
		if opsauth.ValidReason(d.ReasonCode) {
			e.ReasonCode = d.ReasonCode
		}
		e.CaseID, e.ApprovalID, e.IdempotencyKey = d.CaseID, d.ApprovalID, d.IdempotencyK
		e.RequestID, e.CorrelationID = d.RequestID, d.Correlation
		// Recorded even when the caller has hung up.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := appendAudit(ctx, e); err != nil {
			obs.Logf(ctx, "ops audit: denial not recorded: %v", err)
		}
	}
}

func clipPath(p string) string {
	if len(p) > 128 {
		return p[:128]
	}
	return p
}
