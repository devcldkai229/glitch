// Package removefriend serves DELETE /me/friends/{userId}: decline an
// incoming request, cancel an outgoing one, or unfriend.
package removefriend

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrInvalidInput = errors.New("removefriend: invalid input")
	ErrNotFound     = errors.New("removefriend: not found")
	ErrForbidden    = errors.New("removefriend: forbidden")
)

// Input names the other side of the pair.
type Input struct {
	Issuer, Subject string
	OtherUserID     uuid.UUID
}

// Handler deletes the pair.
type Handler struct {
	Profiles ports.ProfileRepository
	Friends  ports.FriendshipRepository
	Now      func() time.Time
}

// Handle deletes; a missing pair is ErrNotFound (the HTTP layer returns 204
// anyway, so a retried DELETE is idempotent).
func (h *Handler) Handle(ctx context.Context, in Input) error {
	if in.Issuer == "" || in.Subject == "" || in.OtherUserID == uuid.Nil {
		return ErrInvalidInput
	}
	actor, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if errors.Is(err, postgres.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("removefriend: actor: %w", err)
	}
	if actor.Status != userprofile.UserStatusActive {
		return ErrForbidden
	}
	if actor.ID == in.OtherUserID {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	if _, err := h.Friends.Remove(ctx, actor.ID, in.OtherUserID, now); err != nil {
		if errors.Is(err, ports.ErrFriendshipNotFound) {
			return ErrNotFound
		}
		return fmt.Errorf("removefriend: %w", err)
	}
	return nil
}
