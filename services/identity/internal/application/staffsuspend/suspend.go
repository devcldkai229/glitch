// Package staffsuspend is the owner's emergency stop for a staff account
// (for example a compromised PLATFORM_ADMIN when only two admins exist, so
// four-eyes approval cannot work). It runs only from identity-cli on the
// database host, never over HTTP (contracts/ops/identity-ops.md).
package staffsuspend

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// Errors.
var (
	ErrInvalidInput = errors.New("staffsuspend: email and a reason note (10-500 characters) are required")
	ErrNotFound     = errors.New("staffsuspend: no staff account with this email")
	ErrState        = errors.New("staffsuspend: the account is already suspended or disabled")
	ErrLastAdmin    = errors.New("staffsuspend: this is the last active platform admin")
)

// Store is the persistence this use case needs.
type Store interface {
	ByEmail(ctx context.Context, emailNorm string) (staff.Account, error)
	// EmergencyStop suspends an ACTIVE account, or disables an INVITED one, and
	// in the same transaction revokes every session, voids every open ticket,
	// cancels the open approvals the account requested and writes the audit
	// row. ports.ErrLastAdmin when no active admin would be left, unless
	// allowLast.
	EmergencyStop(ctx context.Context, id uuid.UUID, allowLast bool, now time.Time, audit staff.AuditEntry) (ports.EmergencyStop, error)
}

// Handler suspends a staff account.
type Handler struct {
	Store Store
	Now   func() time.Time
}

// Input of a suspension. AllowLastAdmin accepts that no active admin is left
// (bootstrap then opens again).
type Input struct {
	Email          string
	Note           string
	AllowLastAdmin bool
}

// Handle suspends the account. No approval is involved: the operator is
// whoever controls the database host, recorded as SYSTEM.
func (h *Handler) Handle(ctx context.Context, in Input) (ports.EmergencyStop, error) {
	note := strings.TrimSpace(in.Note)
	if n := len([]rune(note)); n < 10 || n > 500 || strings.TrimSpace(in.Email) == "" {
		return ports.EmergencyStop{}, ErrInvalidInput
	}
	acc, err := h.Store.ByEmail(ctx, staff.NormalizeEmail(in.Email))
	if errors.Is(err, ports.ErrStaffNotFound) {
		return ports.EmergencyStop{}, ErrNotFound
	}
	if err != nil {
		return ports.EmergencyStop{}, fmt.Errorf("staffsuspend: %w", err)
	}
	now := time.Now()
	if h.Now != nil {
		now = h.Now()
	}
	e := staff.SystemEntry(staff.ActionStaffStatus, "staff", acc.ID.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.ReasonCode, e.ReasonNote = "INCIDENT", note
	e.Details = map[string]any{"emergency": true, "via": "identity-cli"}
	out, err := h.Store.EmergencyStop(ctx, acc.ID, in.AllowLastAdmin, now, e)
	switch {
	case errors.Is(err, ports.ErrStaffConflict):
		return ports.EmergencyStop{}, ErrState
	case errors.Is(err, ports.ErrLastAdmin):
		return ports.EmergencyStop{}, ErrLastAdmin
	case err != nil:
		return ports.EmergencyStop{}, fmt.Errorf("staffsuspend: %w", err)
	}
	return out, nil
}
