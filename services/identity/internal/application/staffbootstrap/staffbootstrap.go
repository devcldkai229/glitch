// Package staffbootstrap creates the first PLATFORM_ADMIN accounts. It runs
// only from identity-cli on the database host (never over HTTP), and only
// while fewer than opsauth.BootstrapMaxAdmins live admins exist; after that
// every role grant needs another admin's approval (contracts/ops/identity-ops.md).
package staffbootstrap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// Errors.
var (
	ErrInvalidInput = errors.New("staffbootstrap: invalid input")
	ErrClosed       = errors.New("staffbootstrap: enough platform admins exist; grant roles through an approval")
	ErrExists       = errors.New("staffbootstrap: a staff account with this email exists")
)

// Handler creates an invited PLATFORM_ADMIN.
type Handler struct {
	Store ports.StaffStore
	Now   func() time.Time
}

// Input of a bootstrap.
type Input struct {
	Email        string
	DisplayName  string
	LinkedUserID *uuid.UUID
}

// Result carries the invite token: show it once to the owner.
type Result struct {
	StaffID     uuid.UUID
	InviteToken string
	ExpiresAt   time.Time
}

// Handle creates the account, the role assignment and the invitation in one
// transaction with a SYSTEM audit row.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if !register.ValidateEmail(in.Email) || len(in.DisplayName) == 0 || len([]rune(in.DisplayName)) > 64 {
		return Result{}, ErrInvalidInput
	}
	now := time.Now()
	if h.Now != nil {
		now = h.Now()
	}
	token, err := staff.NewOpaque()
	if err != nil {
		return Result{}, err
	}
	id := uuid.Must(uuid.NewV7())
	e := staff.SystemEntry(staff.ActionBootstrap, "staff", id.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.ReasonCode = "ACCESS_CHANGE"
	e.Details = map[string]any{"role": "PLATFORM_ADMIN", "bootstrap": true}
	expires := now.Add(staff.InviteTTL)
	err = h.Store.Bootstrap(ctx, ports.Invite{
		Account: staff.Account{ID: id, DisplayName: in.DisplayName, LinkedUserID: in.LinkedUserID},
		Email:   in.Email, EmailNorm: staff.NormalizeEmail(in.Email), Roles: []string{"PLATFORM_ADMIN"},
		TicketHash: staff.HashOpaque(staff.TicketInvite, token), ExpiresAt: expires,
	}, opsauth.BootstrapMaxAdmins, now, e)
	switch {
	case errors.Is(err, ports.ErrBootstrapClosed):
		return Result{}, ErrClosed
	case errors.Is(err, ports.ErrStaffConflict):
		return Result{}, ErrExists
	case err != nil:
		return Result{}, fmt.Errorf("staffbootstrap: %w", err)
	}
	return Result{StaffID: id, InviteToken: token, ExpiresAt: expires}, nil
}
