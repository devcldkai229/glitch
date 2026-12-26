// Package friendrelation answers "how am I related to this user?" for the
// profile card (GET /me/friends/{userId}) and the friends badge
// (GET /me/friends/summary).
package friendrelation

import (
	"context"
	"errors"
	"fmt"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

var (
	ErrInvalidInput = errors.New("friendrelation: invalid input")
	ErrNotFound     = errors.New("friendrelation: not found")
	ErrForbidden    = errors.New("friendrelation: forbidden")
)

// SummaryCap bounds the pending counters (the badge shows "99+").
const SummaryCap = 100

// Relation is the pair from the caller's side plus whether a DM may be sent.
type Relation struct {
	Relation     friendship.Relation
	FriendshipID uuid.UUID
	DM           friendship.DMReason
}

// Summary feeds the friends badge.
type Summary struct {
	Incoming int
	Outgoing int
}

// Handler reads relations.
type Handler struct {
	Profiles ports.ProfileRepository
	Friends  ports.FriendshipRepository
}

func (h *Handler) actor(ctx context.Context, issuer, subject string) (uuid.UUID, error) {
	if issuer == "" || subject == "" {
		return uuid.Nil, ErrInvalidInput
	}
	p, err := h.Profiles.FindByOIDCProjected(ctx, issuer, subject)
	if errors.Is(err, postgres.ErrNotFound) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("friendrelation: actor: %w", err)
	}
	if p.Status != userprofile.UserStatusActive {
		return uuid.Nil, ErrForbidden
	}
	return p.ID, nil
}

// Get returns the relation with other (2 round trips, both PK/UNIQUE probes).
func (h *Handler) Get(ctx context.Context, issuer, subject string, other uuid.UUID) (Relation, error) {
	if other == uuid.Nil {
		return Relation{}, ErrInvalidInput
	}
	me, err := h.actor(ctx, issuer, subject)
	if err != nil {
		return Relation{}, err
	}
	if me == other {
		return Relation{Relation: friendship.RelationSelf, DM: friendship.DMUnavailable}, nil
	}
	facts, err := h.Friends.DMFacts(ctx, me, other)
	if err != nil {
		return Relation{}, fmt.Errorf("friendrelation: facts: %w", err)
	}
	if !facts.RecipientActive {
		return Relation{}, ErrNotFound
	}
	out := Relation{Relation: friendship.RelationNone, DM: friendship.DMRule(facts)}
	f, err := h.Friends.Get(ctx, me, other)
	switch {
	case err == nil:
		out.Relation, out.FriendshipID = f.RelationFor(me), f.ID
	case !errors.Is(err, ports.ErrFriendshipNotFound):
		return Relation{}, fmt.Errorf("friendrelation: get: %w", err)
	}
	return out, nil
}

// Summary counts pending requests both ways, each capped at SummaryCap.
func (h *Handler) Summary(ctx context.Context, issuer, subject string) (Summary, error) {
	me, err := h.actor(ctx, issuer, subject)
	if err != nil {
		return Summary{}, err
	}
	in, err := h.Friends.CountPending(ctx, me, true, SummaryCap)
	if err != nil {
		return Summary{}, fmt.Errorf("friendrelation: incoming: %w", err)
	}
	out, err := h.Friends.CountPending(ctx, me, false, SummaryCap)
	if err != nil {
		return Summary{}, fmt.Errorf("friendrelation: outgoing: %w", err)
	}
	return Summary{Incoming: in, Outgoing: out}, nil
}
