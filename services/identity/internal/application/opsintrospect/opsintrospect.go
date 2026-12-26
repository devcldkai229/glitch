// Package opsintrospect answers services that must check an ops session
// before a write: is the session live, is the staff member ACTIVE, do the
// roles live now grant the permission (contracts/ops/ops-auth.md).
package opsintrospect

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// ErrUnknownPermission: the permission is not in the catalogue (400).
var ErrUnknownPermission = errors.New("opsintrospect: unknown permission")

// Handler answers introspection requests.
type Handler struct {
	Store ports.StaffStore
	Now   func() time.Time
}

// Handle implements the decision; it never errors for a refusal, only when
// the store cannot answer.
func (h *Handler) Handle(ctx context.Context, in opsauth.IntrospectRequest) (opsauth.Decision, error) {
	if _, ok := opsauth.Lookup(in.Permission); !ok {
		return opsauth.Decision{}, ErrUnknownPermission
	}
	now := time.Now()
	if h.Now != nil {
		now = h.Now()
	}
	deny := func(reason string) (opsauth.Decision, error) {
		return opsauth.Decision{Active: false, Allowed: false, DeniedReason: reason, StaffID: in.StaffID, Roles: []string{}, PolicyVersion: opsauth.PolicyVersion}, nil
	}
	sess, err := h.Store.SessionByID(ctx, in.SessionID)
	if errors.Is(err, ports.ErrStaffNotFound) {
		return deny(opsauth.DeniedSessionInactive)
	}
	if err != nil {
		return opsauth.Decision{}, fmt.Errorf("opsintrospect: session: %w", err)
	}
	if sess.StaffID != in.StaffID {
		return deny(opsauth.DeniedSubjectMismatch)
	}
	if !sess.Active(now) {
		return deny(opsauth.DeniedSessionInactive)
	}
	acc, err := h.Store.ByID(ctx, sess.StaffID)
	if err != nil {
		return opsauth.Decision{}, fmt.Errorf("opsintrospect: staff: %w", err)
	}
	if acc.Status != staff.StatusActive {
		return deny(opsauth.DeniedStaffInactive)
	}
	roles, err := h.Store.ActiveRoles(ctx, acc.ID, now)
	if err != nil {
		return opsauth.Decision{}, fmt.Errorf("opsintrospect: roles: %w", err)
	}
	if err := h.Store.TouchSession(ctx, sess.ID, now); err != nil {
		return opsauth.Decision{}, err
	}
	d := opsauth.Decision{
		Active: true, Allowed: opsauth.Granted(roles, in.Permission), StaffID: acc.ID, Roles: roles,
		PolicyVersion: opsauth.PolicyVersion, MFAAt: sess.MFAAt.Unix(), LinkedUserID: acc.LinkedUserID,
	}
	if !d.Allowed {
		d.DeniedReason = opsauth.DeniedPermission
	}
	return d, nil
}
