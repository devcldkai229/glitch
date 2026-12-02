// Package acceptfriend serves POST /me/friends/{userId}/accept.
package acceptfriend

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrInvalidInput = errors.New("acceptfriend: invalid input")
	// ErrNotFound: no pending request from that user (cancelled, or never sent).
	ErrNotFound  = errors.New("acceptfriend: not found")
	ErrForbidden = errors.New("acceptfriend: forbidden")
)

// Input names the requester whose request the actor accepts.
type Input struct {
	Issuer, Subject string
	RequesterUserID uuid.UUID
}

// Handler accepts a request.
type Handler struct {
	Profiles ports.ProfileRepository
	Friends  ports.FriendshipRepository
	Now      func() time.Time
}

// Handle accepts; accepting an existing friendship is a no-op.
func (h *Handler) Handle(ctx context.Context, in Input) (friendship.Friendship, uuid.UUID, error) {
	if in.Issuer == "" || in.Subject == "" || in.RequesterUserID == uuid.Nil {
		return friendship.Friendship{}, uuid.Nil, ErrInvalidInput
	}
	actor, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if errors.Is(err, postgres.ErrNotFound) {
		return friendship.Friendship{}, uuid.Nil, ErrNotFound
	}
	if err != nil {
		return friendship.Friendship{}, uuid.Nil, fmt.Errorf("acceptfriend: actor: %w", err)
	}
	if actor.Status != userprofile.UserStatusActive {
		return friendship.Friendship{}, uuid.Nil, ErrForbidden
	}
	if actor.ID == in.RequesterUserID {
		return friendship.Friendship{}, uuid.Nil, ErrInvalidInput
	}
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	f, err := h.Friends.Accept(ctx, actor.ID, in.RequesterUserID, now)
	if errors.Is(err, ports.ErrFriendshipNotFound) {
		return friendship.Friendship{}, uuid.Nil, ErrNotFound
	}
	if err != nil {
		return friendship.Friendship{}, uuid.Nil, fmt.Errorf("acceptfriend: %w", err)
	}
	return f, actor.ID, nil
}
