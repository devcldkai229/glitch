package ports

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
	"github.com/google/uuid"
)

// ErrFriendshipNotFound: no row (or no row in the state the call needs).
var ErrFriendshipNotFound = errors.New("ports: friendship not found")

// FriendFilter selects one list (GET /me/friends?status=…).
type FriendFilter string

const (
	FriendsAccepted FriendFilter = "accepted"
	FriendsIncoming FriendFilter = "incoming"
	FriendsOutgoing FriendFilter = "outgoing"
)

// FriendCursor is a keyset position (updated_at DESC, id DESC).
type FriendCursor struct {
	UpdatedAt time.Time
	ID        uuid.UUID
}

// FriendshipRepository persists identity.friendships. Every write commits its
// outbox event in the same transaction.
type FriendshipRepository interface {
	// Get loads the pair (any order of a, b).
	Get(ctx context.Context, a, b uuid.UUID) (friendship.Friendship, error)
	// Request asks target to be actor's friend, or accepts when target had
	// already asked actor (mutual request).
	Request(ctx context.Context, actor, target uuid.UUID, now time.Time) (friendship.Friendship, friendship.Outcome, error)
	// Accept turns other's PENDING request to actor into a friendship.
	Accept(ctx context.Context, actor, other uuid.UUID, now time.Time) (friendship.Friendship, error)
	// Remove deletes the pair (decline, cancel, unfriend). ErrFriendshipNotFound when absent.
	Remove(ctx context.Context, actor, other uuid.UUID, now time.Time) (friendship.Friendship, error)
	List(ctx context.Context, actor uuid.UUID, filter FriendFilter, cursor *FriendCursor, limit int) ([]friendship.Friendship, error)
	// CountPending counts actor's PENDING rows in one direction, stopping at max.
	CountPending(ctx context.Context, actor uuid.UUID, incoming bool, max int) (int, error)
	// DMFacts reads everything the DM rule needs in one round trip.
	DMFacts(ctx context.Context, sender, recipient uuid.UUID) (friendship.DMFacts, error)
}

// FriendEventPayload is the outbox payload of identity.friend.* events.
// UserID is the user the event is for (relay routes rt:user:{user_id}).
type FriendEventPayload struct {
	UserID       uuid.UUID `json:"user_id"`
	ActorUserID  uuid.UUID `json:"actor_user_id"`
	FriendshipID uuid.UUID `json:"friendship_id"`
	Status       string    `json:"status,omitempty"`
	OccurredAt   time.Time `json:"occurred_at"`
}
