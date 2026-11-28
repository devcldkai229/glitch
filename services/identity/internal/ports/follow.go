package ports

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/follow"
	"github.com/google/uuid"
)

// ErrFollowNotFound: no edge (or none in the state the call needs).
var ErrFollowNotFound = errors.New("ports: follow not found")

// FollowList selects one list (GET /me/follows?list=…).
type FollowList string

const (
	FollowListFollowers FollowList = "followers" // ACCEPTED edges to me
	FollowListFollowing FollowList = "following" // my ACCEPTED edges
	FollowListRequests  FollowList = "requests"  // PENDING edges to me
	FollowListSent      FollowList = "sent"      // my PENDING edges
)

// FollowCursor is a keyset position (updated_at DESC, other user id DESC).
type FollowCursor struct {
	UpdatedAt time.Time
	OtherID   uuid.UUID
}

// FollowFacts are what a follow request needs, read in one round trip.
type FollowFacts struct {
	FollowerActive  bool
	FolloweeActive  bool
	FolloweePrivate bool
	Blocked         bool // an active block in either direction
}

// FollowRepository persists identity.user_follows. Writes commit their outbox
// event in the same transaction; reads skip pairs with an active block.
type FollowRepository interface {
	Facts(ctx context.Context, follower, followee uuid.UUID) (FollowFacts, error)
	// Follow inserts the edge in state, or reports the existing one.
	Follow(ctx context.Context, follower, followee uuid.UUID, state follow.State, now time.Time) (follow.Follow, follow.Outcome, error)
	// Accept turns follower's PENDING edge to followee into ACCEPTED.
	Accept(ctx context.Context, followee, follower uuid.UUID, now time.Time) (follow.Follow, error)
	// Remove deletes follower -> followee whatever its state.
	Remove(ctx context.Context, follower, followee uuid.UUID, actor uuid.UUID, now time.Time) (follow.Follow, error)
	Relation(ctx context.Context, me, other uuid.UUID) (follow.Relation, error)
	Stats(ctx context.Context, user uuid.UUID) (follow.Stats, error)
	List(ctx context.Context, me uuid.UUID, list FollowList, cursor *FollowCursor, limit int) ([]follow.Follow, error)
	// Following filters candidates to those viewer follows (ACCEPTED, no block).
	Following(ctx context.Context, viewer uuid.UUID, candidates []uuid.UUID) ([]uuid.UUID, error)
	// FollowingPage pages the ids viewer follows, newest first (feed fan-in).
	FollowingPage(ctx context.Context, viewer uuid.UUID, cursor *FollowCursor, limit int) ([]follow.Follow, error)
	CountPending(ctx context.Context, follower uuid.UUID, max int) (int, error)
}

// FollowEventPayload is the outbox payload of identity.follow.* events.
// UserID is the user the event is for (relay routes rt:user:{user_id}).
type FollowEventPayload struct {
	UserID      uuid.UUID `json:"user_id"`
	ActorUserID uuid.UUID `json:"actor_user_id"`
	FollowerID  uuid.UUID `json:"follower_id"`
	FolloweeID  uuid.UUID `json:"followee_id"`
	State       string    `json:"state,omitempty"`
	OccurredAt  time.Time `json:"occurred_at"`
}
