// Package ports declares the boundaries the Realtime core depends on.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/realtime/internal/domain/ticket"
	"github.com/google/uuid"
)

var (
	// ErrTicketNotFound means the ticket is unknown, expired, or already redeemed.
	ErrTicketNotFound = errors.New("realtime: ticket not found")
	// ErrUnavailable means a dependency (Redis, Identity, Community) cannot answer; callers fail closed.
	ErrUnavailable = errors.New("realtime: dependency unavailable")
	// ErrInactive means the account exists but is not ACTIVE.
	ErrInactive = errors.New("realtime: account inactive")
)

// UserResolver maps a verified (issuer, subject) to the Identity user id.
type UserResolver interface {
	Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, string, error)
}

// TicketStore keeps one-time tickets (Redis rt:ticket:{hash}).
type TicketStore interface {
	Issue(ctx context.Context, hash string, t ticket.Ticket, ttl time.Duration) error
	// Redeem returns and deletes the ticket atomically (GETDEL); ErrTicketNotFound if absent.
	Redeem(ctx context.Context, hash string) (ticket.Ticket, error)
}

// Authorizer answers "may this user receive events of these channels" in one call (Community #58).
type Authorizer interface {
	CheckBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) (map[uuid.UUID]bool, error)
	// CommunityMember is Community #65 with no permission: is the user an active member.
	CommunityMember(ctx context.Context, userID, communityID uuid.UUID) (bool, error)
	// Invalidate drops cached decisions of a user (after a permission change).
	Invalidate(userID uuid.UUID)
}

// PubSub is the node's single Redis subscribe connection. Calls only write the
// command; delivery comes back through a Sink.
type PubSub interface {
	Subscribe(ctx context.Context, channels ...string) error
	Unsubscribe(ctx context.Context, channels ...string) error
}

// Sink receives broker deliveries (implemented by the hub).
type Sink interface {
	// Dispatch delivers one payload published on a broker channel.
	Dispatch(channel string, payload []byte)
	// ResyncAll is called after the broker connection was lost and restored:
	// events may have been missed on every subscribed channel.
	ResyncAll()
}

// Presence counts a user's live connections (realtime-api-plan §6):
// pres:u:{uid}, INCR on connect, DECR on close, TTL refreshed while open so a
// crashed node's counts fade out.
type Presence interface {
	Connect(ctx context.Context, userID uuid.UUID) error
	Refresh(ctx context.Context, userID uuid.UUID) error
	Disconnect(ctx context.Context, userID uuid.UUID) error
	// Online reports, for each user, whether any connection is live.
	Online(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]bool, error)
}

// Ephemeral publishes events that are never stored (typing).
type Ephemeral interface {
	PublishTyping(ctx context.Context, channelID, userID uuid.UUID) error
}
