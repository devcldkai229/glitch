package message

import (
	"time"

	"github.com/google/uuid"
)

// Message is a durable channel message at a committed sequence.
type Message struct {
	ID                  uuid.UUID
	CommunityID         uuid.UUID
	ChannelID           uuid.UUID
	ChannelSeq          int64
	AuthorUserID        *uuid.UUID
	ClientMessageID     *uuid.UUID
	BodyText            *string
	BodyFormat          BodyFormat
	ReplyToMessageID    *uuid.UUID
	ThreadRootMessageID *uuid.UUID
	Kind                Kind
	Status              Status
	ContentRevision     int32
	EditedAt            *time.Time
	DeletedAt           *time.Time
	DeleteReason        *DeleteReason
	PinnedAt            *time.Time
	AttachmentsCount    int16
	// StickerID is set for a sticker message (then no body text and no attachments).
	StickerID       *uuid.UUID
	ExpiresAt       *time.Time
	ModerationState ModerationState
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}

// Revision is an append-only edit history entry for a message.
type Revision struct {
	ID                 uuid.UUID
	MessageID          uuid.UUID
	Revision           int32
	EditorUserID       *uuid.UUID
	PreviousBody       *string
	NewBody            *string
	EditReason         *string
	EditedAt           time.Time
	ModerationActionID *uuid.UUID
	CreatedAt          time.Time
}

// IdempotencyKey records send deduplication for a client message id.
type IdempotencyKey struct {
	ID              uuid.UUID
	ChannelID       uuid.UUID
	AuthorUserID    uuid.UUID
	ClientMessageID uuid.UUID
	MessageID       *uuid.UUID
	ResultSeq       *int64
	RequestHash     []byte
	ExpiresAt       time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}

// Reaction is a user emoji reaction on a message.
type Reaction struct {
	ID        uuid.UUID
	MessageID uuid.UUID
	UserID    uuid.UUID
	EmojiKey  string
	Active    bool
	ReactedAt time.Time
	RemovedAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
	Version   int64
}

// ReactionCount is a denormalized emoji tally for a message.
type ReactionCount struct {
	ID                uuid.UUID
	MessageID         uuid.UUID
	EmojiKey          string
	Count             int64
	ProjectionVersion int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Version           int64
}

// Mention is an @-reference captured on a message.
type Mention struct {
	ID              uuid.UUID
	MessageID       uuid.UUID
	MentionedUserID *uuid.UUID
	MentionType     MentionType
	MentionedRoleID *uuid.UUID
	NotifiedAt      *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
}

// Attachment links an uploaded asset to a message.
type Attachment struct {
	ID               uuid.UUID
	MessageID        uuid.UUID
	AssetID          uuid.UUID
	Position         int16
	FilenameSnapshot *string
	MimeSnapshot     *string
	ScanState        ScanState
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Version          int64
}

// Pin records a pinned message in a channel.
type Pin struct {
	ID             uuid.UUID
	ChannelID      uuid.UUID
	MessageID      uuid.UUID
	PinnedByUserID uuid.UUID
	PinnedAt       time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Version        int64
}
