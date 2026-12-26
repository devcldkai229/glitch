package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrConversationNotFound: no direct conversation with that id (or pair).
var ErrConversationNotFound = errors.New("ports: conversation not found")

// Conversation is a 1:1 DM stream (messaging.direct_conversations, GL-ADR-031).
type Conversation struct {
	ID            uuid.UUID
	UserLowID     uuid.UUID
	UserHighID    uuid.UUID
	CreatedBy     uuid.UUID
	LastMessageID *uuid.UUID
	LastMessageAt *time.Time
	CreatedAt     time.Time
}

// Involves reports whether user is a participant.
func (c Conversation) Involves(user uuid.UUID) bool {
	return user != uuid.Nil && (c.UserLowID == user || c.UserHighID == user)
}

// Peer is the other participant.
func (c Conversation) Peer(me uuid.UUID) uuid.UUID {
	if c.UserLowID == me {
		return c.UserHighID
	}
	return c.UserLowID
}

// InboxCursor is a keyset position (last_message_at DESC, id DESC).
type InboxCursor struct {
	LastMessageAt time.Time
	ID            uuid.UUID
}

// InboxItem is one row of the caller's DM list with its badge and preview.
type InboxItem struct {
	Conversation
	PeerUserID  uuid.UUID
	LastSeq     int64
	LastReadSeq int64
	MutedUntil  *time.Time
	// Preview of the last message: empty when deleted or hidden by moderation.
	LastAuthorID  *uuid.UUID
	LastBody      string
	LastSticker   string // sticker name when the last message is a sticker
	LastHasFiles  bool
	LastIsDeleted bool
}

// DirectRepository persists direct conversations.
type DirectRepository interface {
	// Open returns the pair's conversation, creating it when absent, and
	// un-hides it for actor (opening a DM brings it back to the inbox).
	Open(ctx context.Context, actor, peer uuid.UUID, now time.Time) (Conversation, bool, error)
	Get(ctx context.Context, id uuid.UUID) (Conversation, error)
	// FindPair loads the pair's conversation without creating it.
	FindPair(ctx context.Context, a, b uuid.UUID) (Conversation, error)
	// GetMany loads participants for many ids (relay routing); absent ids are skipped.
	GetMany(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Conversation, error)
	Inbox(ctx context.Context, user uuid.UUID, cursor *InboxCursor, limit int) ([]InboxItem, error)
	// InboxOne is the inbox row of one conversation (for GET /v1/dms/{id}).
	InboxOne(ctx context.Context, user, id uuid.UUID) (InboxItem, error)
	// Hide closes the DM for user until a newer message arrives.
	Hide(ctx context.Context, user, id uuid.UUID, now time.Time) error
	// UnreadTotal counts conversations with unread messages (capped).
	UnreadTotal(ctx context.Context, user uuid.UUID, max int) (int, error)
}

// DMEligibility asks Identity whether sender may write to recipient.
// Reason is OK | BLOCKING | DM_CLOSED | UNAVAILABLE; errors mean Identity
// could not answer (callers fail closed).
type DMEligibility interface {
	DMEligibility(ctx context.Context, sender, recipient uuid.UUID) (reason string, friends bool, err error)
}
