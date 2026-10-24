package createblock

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
	ErrNotFound     = errors.New("createblock: not found")
	ErrForbidden    = errors.New("createblock: forbidden")
	ErrInvalidInput = errors.New("createblock: invalid input")
)

// Input creates a permanent user block (USER_CHOICE).
type Input struct {
	Issuer        string
	Subject       string
	BlockedUserID uuid.UUID
	// ExpiresAtSet is true when the client sent expires_at (rejected in V1).
	ExpiresAtSet bool
}

// Handler upserts a block for the authenticated principal.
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

// Handle validates and upserts the block.
func (h *Handler) Handle(ctx context.Context, in Input) (userprofile.Block, error) {
	if in.Issuer == "" || in.Subject == "" || in.BlockedUserID == uuid.Nil {
		return userprofile.Block{}, ErrInvalidInput
	}
	if in.ExpiresAtSet {
		return userprofile.Block{}, ErrInvalidInput
	}

	blocker, err := h.Profiles.FindByOIDC(ctx, in.Issuer, in.Subject)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Block{}, ErrNotFound
		}
		return userprofile.Block{}, err
	}
	if blocker.Status != userprofile.UserStatusActive {
		return userprofile.Block{}, ErrForbidden
	}
	if blocker.ID == in.BlockedUserID {
		return userprofile.Block{}, ErrInvalidInput
	}

	target, err := h.Profiles.FindByID(ctx, in.BlockedUserID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			return userprofile.Block{}, ErrNotFound
		}
		return userprofile.Block{}, err
	}
	if target.DeletedAt != nil || target.Status != userprofile.UserStatusActive {
		return userprofile.Block{}, ErrNotFound
	}

	now := h.now()
	id, err := uuid.NewV7()
	if err != nil {
		return userprofile.Block{}, err
	}
	reason := userprofile.BlockReasonUserChoice
	b := userprofile.Block{
		ID:            id,
		BlockerUserID: blocker.ID,
		BlockedUserID: in.BlockedUserID,
		ReasonCode:    &reason,
		ExpiresAt:     nil,
		CreatedAt:     now,
		UpdatedAt:     now,
		Version:       1,
	}
	event := &ports.BlockEventPayload{
		BlockerUserID: blocker.ID,
		BlockedUserID: in.BlockedUserID,
		OccurredAt:    now,
	}
	return h.Blocks.Upsert(ctx, b, event)
}
