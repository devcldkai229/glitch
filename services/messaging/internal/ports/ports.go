package ports

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/google/uuid"
)

// UserResolver maps Cognito (issuer, subject) to an Identity user id.
type UserResolver interface {
	Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, string, error)
}

// AuthzResult is Community #57 response fields Messaging cares about.
type AuthzResult struct {
	Allowed         bool
	CommunityID     uuid.UUID
	ChannelType     string
	ChannelState    string
	SlowmodeSeconds *int
	MutedUntil      *time.Time
	TTL             time.Duration
}

// AuthzChecker calls Community internal authz with cache.
type AuthzChecker interface {
	Check(ctx context.Context, userID, channelID uuid.UUID, need []string) (AuthzResult, error)
}

// SendLimiter enforces ephemeral slowmode / send rate-limit (Redis SET NX EX).
// Fail-open implementations return nil on infrastructure errors.
type SendLimiter interface {
	AllowSend(ctx context.Context, channelID, userID uuid.UUID, slowmodeSeconds *int) error
}

// ParsedMention is a mention extracted from message body.
type ParsedMention struct {
	Type   message.MentionType
	UserID *uuid.UUID
	RoleID *uuid.UUID
}

// SendInput is durable send payload after validation.
type SendInput struct {
	MessageID       uuid.UUID
	OutboxEventID   uuid.UUID
	CommunityID     uuid.UUID
	ChannelID       uuid.UUID
	AuthorUserID    uuid.UUID
	ClientMessageID uuid.UUID
	BodyText        string
	BodyFormat      message.BodyFormat
	ReplyToID       *uuid.UUID
	Mentions        []ParsedMention
	Now             time.Time
}

// MessageRow is a message loaded for API responses.
type MessageRow struct {
	Message message.Message
}

// ReplyPreview is a short preview of a reply_to target.
type ReplyPreview struct {
	ID       uuid.UUID
	Seq      int64
	AuthorID *uuid.UUID
	Snippet  string
}

// ReactionSummary is one emoji tally + whether the viewer reacted.
type ReactionSummary struct {
	Emoji string
	Count int64
	Me    bool
}

// ThreadSummary is thread metadata when the message is a root.
type ThreadSummary struct {
	ID           uuid.UUID
	ReplyCount   int64
	LastReplySeq *int64
}

// MessageDTO is the shared HTTP message shape (plan §2).
type MessageDTO struct {
	ID          uuid.UUID
	ChannelID   uuid.UUID
	Seq         int64
	AuthorID    *uuid.UUID
	Kind        string
	Body        *string
	Format      string
	ReplyTo     *ReplyPreview
	Thread      *ThreadSummary
	Attachments []any
	Reactions   []ReactionSummary
	EditedAt    *time.Time
	Deleted     bool
	Pinned      bool
	CreatedAt   time.Time
	Version     int64
}

// HistoryPage is a page of messages plus optional backfill reset.
type HistoryPage struct {
	Items []MessageDTO
	Reset bool
}

// MessageRepository is the messaging hot-path store (pgx).
type MessageRepository interface {
	FindByClientDedup(ctx context.Context, channelID, authorID, clientMessageID uuid.UUID) (message.Message, error)
	GetByIDInChannel(ctx context.Context, channelID, messageID uuid.UUID) (message.Message, error)
	Send(ctx context.Context, in SendInput) (message.Message, error)
	ListBefore(ctx context.Context, channelID uuid.UUID, beforeSeq int64, limit int) ([]message.Message, error)
	ListAfter(ctx context.Context, channelID uuid.UUID, afterSeq int64, limit int) ([]message.Message, error)
	LastSeq(ctx context.Context, channelID uuid.UUID) (int64, error)
	Enrich(ctx context.Context, viewerID uuid.UUID, msgs []message.Message) ([]MessageDTO, error)
	Edit(ctx context.Context, channelID, messageID, authorID uuid.UUID, newBody string, expectedVersion int64, revisionID, outboxID uuid.UUID, now time.Time) (message.Message, error)
	Delete(ctx context.Context, channelID, messageID uuid.UUID, actorID uuid.UUID, asModerator bool, outboxID uuid.UUID, now time.Time) (message.Message, error)
}
