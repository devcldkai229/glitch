package models

import (
	"time"

	"github.com/google/uuid"
)

// ChannelSequence maps messaging.channel_sequences.
type ChannelSequence struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ChannelID       uuid.UUID  `gorm:"column:channel_id;type:uuid"`
	CommunityID     *uuid.UUID `gorm:"column:community_id;type:uuid"` // NULL for a direct conversation (00014)
	LastSeq         int64      `gorm:"column:last_seq"`
	Epoch           int32      `gorm:"column:epoch"`
	UpdatedAtSource *time.Time `gorm:"column:updated_at_source"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int64      `gorm:"column:version"`
}

func (ChannelSequence) TableName() string { return "messaging.channel_sequences" }

// Message maps messaging.messages.
type Message struct {
	ID                   uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID          *uuid.UUID `gorm:"column:community_id;type:uuid"`           // NULL for a DM (00014)
	DirectConversationID *uuid.UUID `gorm:"column:direct_conversation_id;type:uuid"` // = ChannelID for a DM
	ChannelID            uuid.UUID  `gorm:"column:channel_id;type:uuid"`
	ChannelSeq           int64      `gorm:"column:channel_seq"`
	AuthorUserID         *uuid.UUID `gorm:"column:author_user_id;type:uuid"`
	ClientMessageID      *uuid.UUID `gorm:"column:client_message_id;type:uuid"`
	BodyText             *string    `gorm:"column:body_text"`
	BodyFormat           string     `gorm:"column:body_format"`
	ReplyToMessageID     *uuid.UUID `gorm:"column:reply_to_message_id;type:uuid"`
	ThreadRootMessageID  *uuid.UUID `gorm:"column:thread_root_message_id;type:uuid"`
	Kind                 string     `gorm:"column:kind"`
	Status               string     `gorm:"column:status"`
	ContentRevision      int32      `gorm:"column:content_revision"`
	EditedAt             *time.Time `gorm:"column:edited_at"`
	DeletedAt            *time.Time `gorm:"column:deleted_at"`
	DeleteReason         *string    `gorm:"column:delete_reason"`
	PinnedAt             *time.Time `gorm:"column:pinned_at"`
	AttachmentsCount     int16      `gorm:"column:attachments_count"`
	StickerID            *uuid.UUID `gorm:"column:sticker_id;type:uuid"`
	ExpiresAt            *time.Time `gorm:"column:expires_at"`
	ModerationState      string     `gorm:"column:moderation_state"`
	CreatedAt            time.Time  `gorm:"column:created_at"`
	UpdatedAt            time.Time  `gorm:"column:updated_at"`
	Version              int64      `gorm:"column:version"`
}

func (Message) TableName() string { return "messaging.messages" }

// MessageRevision maps messaging.message_revisions.
type MessageRevision struct {
	ID                 uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	MessageID          uuid.UUID  `gorm:"column:message_id;type:uuid"`
	Revision           int32      `gorm:"column:revision"`
	EditorUserID       *uuid.UUID `gorm:"column:editor_user_id;type:uuid"`
	PreviousBody       *string    `gorm:"column:previous_body"`
	NewBody            *string    `gorm:"column:new_body"`
	EditReason         *string    `gorm:"column:edit_reason"`
	EditedAt           time.Time  `gorm:"column:edited_at"`
	ModerationActionID *uuid.UUID `gorm:"column:moderation_action_id;type:uuid"`
	CreatedAt          time.Time  `gorm:"column:created_at"`
}

func (MessageRevision) TableName() string { return "messaging.message_revisions" }

// MessageIdempotencyKey maps messaging.message_idempotency_keys.
type MessageIdempotencyKey struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	ChannelID       uuid.UUID  `gorm:"column:channel_id;type:uuid"`
	AuthorUserID    uuid.UUID  `gorm:"column:author_user_id;type:uuid"`
	ClientMessageID uuid.UUID  `gorm:"column:client_message_id;type:uuid"`
	MessageID       *uuid.UUID `gorm:"column:message_id;type:uuid"`
	ResultSeq       *int64     `gorm:"column:result_seq"`
	RequestHash     []byte     `gorm:"column:request_hash"`
	ExpiresAt       time.Time  `gorm:"column:expires_at"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int64      `gorm:"column:version"`
}

func (MessageIdempotencyKey) TableName() string { return "messaging.message_idempotency_keys" }

// Thread maps messaging.threads.
type Thread struct {
	ID                   uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID          *uuid.UUID `gorm:"column:community_id;type:uuid"` // NULL for a DM thread (00016)
	DirectConversationID *uuid.UUID `gorm:"column:direct_conversation_id;type:uuid"`
	ChannelID            uuid.UUID  `gorm:"column:channel_id;type:uuid"`
	RootMessageID        uuid.UUID  `gorm:"column:root_message_id;type:uuid"`
	CreatedByUserID      uuid.UUID  `gorm:"column:created_by_user_id;type:uuid"`
	Name                 *string    `gorm:"column:name"`
	State                string     `gorm:"column:state"`
	ReplyCount           int64      `gorm:"column:reply_count"`
	LastReplySeq         *int64     `gorm:"column:last_reply_seq"`
	ArchivedAt           *time.Time `gorm:"column:archived_at"`
	LockedAt             *time.Time `gorm:"column:locked_at"`
	CreatedAt            time.Time  `gorm:"column:created_at"`
	UpdatedAt            time.Time  `gorm:"column:updated_at"`
	Version              int64      `gorm:"column:version"`
}

func (Thread) TableName() string { return "messaging.threads" }

// MessageReaction maps messaging.message_reactions.
type MessageReaction struct {
	ID        uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	MessageID uuid.UUID  `gorm:"column:message_id;type:uuid"`
	UserID    uuid.UUID  `gorm:"column:user_id;type:uuid"`
	EmojiKey  string     `gorm:"column:emoji_key"`
	Active    bool       `gorm:"column:active"`
	ReactedAt time.Time  `gorm:"column:reacted_at"`
	RemovedAt *time.Time `gorm:"column:removed_at"`
	CreatedAt time.Time  `gorm:"column:created_at"`
	UpdatedAt time.Time  `gorm:"column:updated_at"`
	Version   int64      `gorm:"column:version"`
}

func (MessageReaction) TableName() string { return "messaging.message_reactions" }

// MessageReactionCount maps messaging.message_reaction_counts.
type MessageReactionCount struct {
	ID                uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	MessageID         uuid.UUID `gorm:"column:message_id;type:uuid"`
	EmojiKey          string    `gorm:"column:emoji_key"`
	Count             int64     `gorm:"column:count"`
	ProjectionVersion int64     `gorm:"column:projection_version"`
	CreatedAt         time.Time `gorm:"column:created_at"`
	UpdatedAt         time.Time `gorm:"column:updated_at"`
	Version           int64     `gorm:"column:version"`
}

func (MessageReactionCount) TableName() string { return "messaging.message_reaction_counts" }

// MessageMention maps messaging.message_mentions.
type MessageMention struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	MessageID       uuid.UUID  `gorm:"column:message_id;type:uuid"`
	MentionedUserID *uuid.UUID `gorm:"column:mentioned_user_id;type:uuid"`
	MentionType     string     `gorm:"column:mention_type"`
	MentionedRoleID *uuid.UUID `gorm:"column:mentioned_role_id;type:uuid"`
	NotifiedAt      *time.Time `gorm:"column:notified_at"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int64      `gorm:"column:version"`
}

func (MessageMention) TableName() string { return "messaging.message_mentions" }

// UploadedAsset maps messaging.uploaded_assets.
type UploadedAsset struct {
	ID                   uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	OwnerUserID          uuid.UUID  `gorm:"column:owner_user_id;type:uuid"`
	CommunityID          *uuid.UUID `gorm:"column:community_id;type:uuid"` // NULL for a DM upload (00014)
	DirectConversationID *uuid.UUID `gorm:"column:direct_conversation_id;type:uuid"`
	ObjectKey            string     `gorm:"column:object_key"`
	StorageBucket        string     `gorm:"column:storage_bucket"`
	SHA256               []byte     `gorm:"column:sha256"`
	OriginalFilename     *string    `gorm:"column:original_filename"`
	ContentType          *string    `gorm:"column:content_type"`
	SizeBytes            *int64     `gorm:"column:size_bytes"`
	WidthPx              *int32     `gorm:"column:width_px"`
	HeightPx             *int32     `gorm:"column:height_px"`
	ScanState            string     `gorm:"column:scan_state"`
	UploadState          string     `gorm:"column:upload_state"`
	ScanAttempts         int32      `gorm:"column:scan_attempts"`
	ScanLeaseUntil       *time.Time `gorm:"column:scan_lease_until"`
	PurgeAfter           *time.Time `gorm:"column:purge_after"`
	StorageClass         *string    `gorm:"column:storage_class"`
	RetentionUntil       *time.Time `gorm:"column:retention_until"`
	DeletedAt            *time.Time `gorm:"column:deleted_at"`
	CreatedAt            time.Time  `gorm:"column:created_at"`
	UpdatedAt            time.Time  `gorm:"column:updated_at"`
	Version              int64      `gorm:"column:version"`
}

func (UploadedAsset) TableName() string { return "messaging.uploaded_assets" }

// MessageAttachment maps messaging.message_attachments.
type MessageAttachment struct {
	ID               uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	MessageID        uuid.UUID `gorm:"column:message_id;type:uuid"`
	AssetID          uuid.UUID `gorm:"column:asset_id;type:uuid"`
	Position         int16     `gorm:"column:position"`
	FilenameSnapshot *string   `gorm:"column:filename_snapshot"`
	MimeSnapshot     *string   `gorm:"column:mime_snapshot"`
	ScanState        string    `gorm:"column:scan_state"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
	Version          int64     `gorm:"column:version"`
}

func (MessageAttachment) TableName() string { return "messaging.message_attachments" }

// MessagePin maps messaging.message_pins.
type MessagePin struct {
	ID             uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	ChannelID      uuid.UUID `gorm:"column:channel_id;type:uuid"`
	MessageID      uuid.UUID `gorm:"column:message_id;type:uuid"`
	PinnedByUserID uuid.UUID `gorm:"column:pinned_by_user_id;type:uuid"`
	PinnedAt       time.Time `gorm:"column:pinned_at"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
	Version        int64     `gorm:"column:version"`
}

func (MessagePin) TableName() string { return "messaging.message_pins" }

// ReadCursor maps messaging.read_cursors.
type ReadCursor struct {
	ID                uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	UserID            uuid.UUID  `gorm:"column:user_id;type:uuid"`
	ChannelID         uuid.UUID  `gorm:"column:channel_id;type:uuid"`
	LastReadSeq       int64      `gorm:"column:last_read_seq"`
	LastDeliveredSeq  *int64     `gorm:"column:last_delivered_seq"`
	ReadAt            *time.Time `gorm:"column:read_at"`
	DeviceSyncVersion int64      `gorm:"column:device_sync_version"`
	CreatedAt         time.Time  `gorm:"column:created_at"`
	UpdatedAt         time.Time  `gorm:"column:updated_at"`
	Version           int64      `gorm:"column:version"`
}

func (ReadCursor) TableName() string { return "messaging.read_cursors" }

// MessageRetentionJob maps messaging.message_retention_jobs.
type MessageRetentionJob struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	CommunityID    uuid.UUID  `gorm:"column:community_id;type:uuid"`
	ChannelID      uuid.UUID  `gorm:"column:channel_id;type:uuid"`
	CursorSeq      int64      `gorm:"column:cursor_seq"`
	CutoffAt       time.Time  `gorm:"column:cutoff_at"`
	State          string     `gorm:"column:state"`
	Attempts       int32      `gorm:"column:attempts"`
	LastErrorCode  *string    `gorm:"column:last_error_code"`
	StartedAt      *time.Time `gorm:"column:started_at"`
	CompletedAt    *time.Time `gorm:"column:completed_at"`
	LeaseOwner     *string    `gorm:"column:lease_owner"`
	LeaseUntil     *time.Time `gorm:"column:lease_until"`
	ProcessedCount int64      `gorm:"column:processed_count"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at"`
	Version        int64      `gorm:"column:version"`
}

func (MessageRetentionJob) TableName() string { return "messaging.message_retention_jobs" }

// OutboxEvent maps messaging.outbox_events.
type OutboxEvent struct {
	EventID          uuid.UUID  `gorm:"column:event_id;type:uuid;primaryKey"`
	AggregateType    string     `gorm:"column:aggregate_type"`
	AggregateID      uuid.UUID  `gorm:"column:aggregate_id;type:uuid"`
	AggregateVersion *int64     `gorm:"column:aggregate_version"`
	EventType        string     `gorm:"column:event_type"`
	SchemaVersion    int        `gorm:"column:schema_version"`
	OccurredAt       time.Time  `gorm:"column:occurred_at"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	Payload          []byte     `gorm:"column:payload;type:jsonb"`
	Headers          []byte     `gorm:"column:headers;type:jsonb"`
	Traceparent      *string    `gorm:"column:traceparent"`
	CausalEventID    *uuid.UUID `gorm:"column:causal_event_id;type:uuid"`
	PublishedAt      *time.Time `gorm:"column:published_at"`
	Attempts         int        `gorm:"column:attempts"`
	NextAttemptAt    *time.Time `gorm:"column:next_attempt_at"`
	LeaseOwner       *string    `gorm:"column:lease_owner"`
	LeaseUntil       *time.Time `gorm:"column:lease_until"`
	FailureCode      *string    `gorm:"column:failure_code"`
}

func (OutboxEvent) TableName() string { return "messaging.outbox_events" }

// ConsumerInbox maps messaging.consumer_inbox.
type ConsumerInbox struct {
	ConsumerName    string     `gorm:"column:consumer_name;primaryKey"`
	SourceEventID   uuid.UUID  `gorm:"column:source_event_id;type:uuid;primaryKey"`
	FirstReceivedAt time.Time  `gorm:"column:first_received_at"`
	ProcessedAt     *time.Time `gorm:"column:processed_at"`
	ResultHash      []byte     `gorm:"column:result_hash"`
	Attempts        int        `gorm:"column:attempts"`
	State           string     `gorm:"column:state"`
	NextAttemptAt   *time.Time `gorm:"column:next_attempt_at"`
	LeaseUntil      *time.Time `gorm:"column:lease_until"`
}

func (ConsumerInbox) TableName() string { return "messaging.consumer_inbox" }

// DirectConversation maps messaging.direct_conversations (00014): a 1:1 DM
// stream whose id is the channel_id of its messages. Users are ordered
// (UserLowID < UserHighID); per-side state sits on the row.
type DirectConversation struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	UserLowID       uuid.UUID  `gorm:"column:user_low_id;type:uuid"`
	UserHighID      uuid.UUID  `gorm:"column:user_high_id;type:uuid"`
	CreatedByUserID uuid.UUID  `gorm:"column:created_by_user_id;type:uuid"`
	LastMessageID   *uuid.UUID `gorm:"column:last_message_id;type:uuid"`
	LastMessageAt   *time.Time `gorm:"column:last_message_at"`
	LowHiddenAt     *time.Time `gorm:"column:low_hidden_at"`
	HighHiddenAt    *time.Time `gorm:"column:high_hidden_at"`
	LowMutedUntil   *time.Time `gorm:"column:low_muted_until"`
	HighMutedUntil  *time.Time `gorm:"column:high_muted_until"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int64      `gorm:"column:version"`
}

func (DirectConversation) TableName() string { return "messaging.direct_conversations" }
