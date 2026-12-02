// Package requestfriend serves POST /me/friends: ask a user to be friends, or
// accept when they had already asked (GL-ADR-031).
package requestfriend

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
	ErrInvalidInput = errors.New("requestfriend: invalid input")
	ErrNotFound     = errors.New("requestfriend: not found")
	ErrForbidden    = errors.New("requestfriend: forbidden")
	// ErrUnavailable: a block exists in either direction. One error for both
	// so the caller cannot learn who blocked whom.
	ErrUnavailable = errors.New("requestfriend: unavailable")
	ErrTooMany     = errors.New("requestfriend: too many pending requests")
)

// MaxPendingOutgoing caps open requests a user may have (spam guard).
const MaxPendingOutgoing = 100

// Input names the target by id or by exact username (TargetHandle). The
// actor comes from the verified principal. A username works whatever the
// target's profile visibility (like typing it into "Add friend"), and the
// response never carries their profile.
type Input struct {
	Issuer, Subject string
	TargetUserID    uuid.UUID
	TargetHandle    string
}

// Result is the stored pair and what the call did.
type Result struct {
	Friendship friendship.Friendship
	Outcome    friendship.Outcome
	ActorID    uuid.UUID
	TargetID   uuid.UUID
}

// Handler sends a friend request.
type Handler struct {
	Profiles ports.ProfileRepository
	Friends  ports.FriendshipRepository
	Now      func() time.Time
}

// Handle validates, checks blocks and the cap, then writes row + outbox.
func (h *Handler) Handle(ctx context.Context, in Input) (Result, error) {
	if in.Issuer == "" || in.Subject == "" || (in.TargetUserID == uuid.Nil) == (in.TargetHandle == "") {
		return Result{}, ErrInvalidInput
	}
	if in.TargetHandle != "" {
		_, norm, ok := userprofile.NormalizeHandle(in.TargetHandle)
		if !ok {
			return Result{}, ErrNotFound
		}
		target, err := h.Profiles.FindByHandleNormalized(ctx, norm)
		if errors.Is(err, postgres.ErrNotFound) {
			return Result{}, ErrNotFound
		}
		if err != nil {
			return Result{}, fmt.Errorf("requestfriend: handle: %w", err)
		}
		in.TargetUserID = target.ID
	}
	actor, err := h.Profiles.FindByOIDCProjected(ctx, in.Issuer, in.Subject)
	if errors.Is(err, postgres.ErrNotFound) {
		return Result{}, ErrNotFound
	}
	if err != nil {
		return Result{}, fmt.Errorf("requestfriend: actor: %w", err)
	}
	if actor.Status != userprofile.UserStatusActive {
		return Result{}, ErrForbidden
	}
	if actor.ID == in.TargetUserID {
		return Result{}, ErrInvalidInput
	}
	facts, err := h.Friends.DMFacts(ctx, actor.ID, in.TargetUserID)
	if err != nil {
		return Result{}, fmt.Errorf("requestfriend: facts: %w", err)
	}
	if !facts.RecipientActive {
		return Result{}, ErrNotFound
	}
	if facts.SenderBlocks || facts.RecipientBlocks {
		return Result{}, ErrUnavailable
	}
	if !facts.Friends {
		n, err := h.Friends.CountPending(ctx, actor.ID, false, MaxPendingOutgoing)
		if err != nil {
			return Result{}, fmt.Errorf("requestfriend: count: %w", err)
		}
		if n >= MaxPendingOutgoing {
			// An accept of their request still works: the repo checks first.
			if f, err := h.Friends.Get(ctx, actor.ID, in.TargetUserID); err != nil || f.RequesterUserID == actor.ID {
				return Result{}, ErrTooMany
			}
		}
	}
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	f, outcome, err := h.Friends.Request(ctx, actor.ID, in.TargetUserID, now)
	if err != nil {
		return Result{}, fmt.Errorf("requestfriend: %w", err)
	}
	return Result{Friendship: f, Outcome: outcome, ActorID: actor.ID, TargetID: in.TargetUserID}, nil
}
