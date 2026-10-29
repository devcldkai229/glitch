package unblock

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("unblock: not found")
	ErrForbidden    = errors.New("unblock: forbidden")
	ErrInvalidInput = errors.New("unblock: invalid input")
)

// Input deletes a block pair for the authenticated blocker (idempotent).
type Input struct {
	Issuer        string
	Subject       string
	BlockedUserID uuid.UUID
}

// Handler hard-deletes the caller's block of the target user.
type Handler struct {
	Profiles ports.ProfileRepository
	Blocks   ports.BlockRepository
	Now      func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

// Handle deletes the block when present. Missing rows are success (idempotent).
func (h *Handler) Handle(ctx context.Context, in Input) error {
	if in.Issuer == "" || in.Subject == "" || in.BlockedUserID == uuid.Nil {
		return ErrInvalidInput
	}

	blocker, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	if blocker.Status != userprofile.UserStatusActive {
		return ErrForbidden
	}
	if blocker.ID == in.BlockedUserID {
		return ErrInvalidInput
	}

	now := h.now()
	event := &ports.BlockEventPayload{
		BlockerUserID: blocker.ID,
		BlockedUserID: in.BlockedUserID,
		OccurredAt:    now,
	}
	_, err = h.Blocks.Delete(ctx, blocker.ID, in.BlockedUserID, event)
	return err
}
