package ports

import (
	"context"
	"errors"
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

// AuthzBatchChecker evaluates many channels with Community #58 (chunks of 100, cached).
type AuthzBatchChecker interface {
	CheckBatch(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID, need []string) (map[uuid.UUID]bool, error)
}

// RateLimiter is a fixed-window limiter (Redis INCR + EXPIRE NX, 1 RTT). It
// returns apperrors.ErrRateLimited when over limit and fails open on Redis errors.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) error
}

// AdvanceCursorInput moves a read cursor forward (#21).
type AdvanceCursorInput struct {
	CursorID      uuid.UUID // used only when the row is created
	OutboxEventID uuid.UUID
	UserID        uuid.UUID
	ChannelID     uuid.UUID
	Seq           int64
	Now           time.Time
}

// ReadState is one channel's badge input (#22). LastSeq is 0 for channels without messages.
type ReadState struct {
	ChannelID      uuid.UUID
	LastSeq        int64
	LastReadSeq    int64
	LastActivityAt *time.Time
}

// ReadStateRepository owns messaging.read_cursors.
type ReadStateRepository interface {
	// AdvanceReadCursor clamps seq to the channel's last_seq and only moves forward.
	// advanced=false means nothing changed (no event emitted).
	AdvanceReadCursor(ctx context.Context, in AdvanceCursorInput) (advanced bool, lastReadSeq int64, err error)
	QueryReadStates(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) ([]ReadState, error)
}

// ReactionInput toggles one (message, user, key) reaction (#9/#10).
type ReactionInput struct {
	ReactionID    uuid.UUID // used only when the row is created
	CountID       uuid.UUID // used only when the count row is created
	OutboxEventID uuid.UUID
	ChannelID     uuid.UUID
	MessageID     uuid.UUID
	UserID        uuid.UUID
	Key           string
	MaxDistinct   int
	Now           time.Time
}

// ReactionOutcome reports what one atomic statement did.
type ReactionOutcome struct {
	MessageFound bool  // message exists in the channel (and is ACTIVE for add)
	LimitReached bool  // add refused: MaxDistinct other keys already present
	Changed      bool  // a reaction row flipped; Count is the new tally
	Count        int64 // valid when Changed
}

// ReactionRepository owns message_reactions + message_reaction_counts.
type ReactionRepository interface {
	AddReaction(ctx context.Context, in ReactionInput) (ReactionOutcome, error)
	RemoveReaction(ctx context.Context, in ReactionInput) (ReactionOutcome, error)
}

var (
	// ErrObjectMissing means the object is not in storage (upload never completed).
	ErrObjectMissing = errors.New("messaging: object missing")
	// ErrStorageUnavailable means object storage cannot be reached.
	ErrStorageUnavailable = errors.New("messaging: storage unavailable")
	// ErrNotFound is returned by repositories added after DRIFT-11 when a row is absent.
	ErrNotFound = errors.New("messaging: not found")
	// ErrAttachmentInvalid means attachment ids did not all resolve to the caller's
	// UPLOADED, unattached assets in this community.
	ErrAttachmentInvalid = errors.New("messaging: attachment invalid")
)

// ObjectStore is LocalStack-only object storage (presign, verify, sniff).
type ObjectStore interface {
	PresignPut(ctx context.Context, objectKey, contentType string, contentLength int64) (string, error)
	PresignGet(ctx context.Context, objectKey, contentType, filename string, inline bool) (string, error)
	HeadObject(ctx context.Context, objectKey string) (contentType string, size int64, err error)
	GetObjectHeadBytes(ctx context.Context, objectKey string, n int) ([]byte, error)
}

// NewAsset is an upload intent row (#23): INITIATED, PENDING.
type NewAsset struct {
	ID               uuid.UUID
	OwnerUserID      uuid.UUID
	CommunityID      uuid.UUID
	ObjectKey        string
	Bucket           string
	OriginalFilename string
	ContentType      string
	SizeBytes        int64
	QuotaPerHour     int
}

// AssetForComplete is what #24 needs to verify an upload.
type AssetForComplete struct {
	ObjectKey   string
	ContentType string
	SizeBytes   int64
	UploadState string
}

// AssetAccess is what #25 needs to decide and sign a download.
type AssetAccess struct {
	OwnerUserID      uuid.UUID
	ObjectKey        string
	ContentType      string
	OriginalFilename string
	ScanState        string
	UploadState      string
	// Attached is set when the asset belongs to a message; ChannelID/MessageDeleted describe it.
	Attached       bool
	ChannelID      uuid.UUID
	MessageDeleted bool
}

// ScanJob is one leased PENDING asset for the scanner.
type ScanJob struct {
	ID          uuid.UUID
	ObjectKey   string
	ContentType string
	Attempts    int32
}

// ScanVerdict finalizes a scan job.
type ScanVerdict struct {
	ID        uuid.UUID
	ScanState string // CLEAN | QUARANTINED | FAILED
	WidthPx   *int32
	HeightPx  *int32
}

// AssetRepository owns messaging.uploaded_assets (+ attachment scan_state copy).
type AssetRepository interface {
	// CreateAsset inserts the intent if the owner is under QuotaPerHour; ok=false means over quota.
	CreateAsset(ctx context.Context, a NewAsset) (ok bool, err error)
	GetForComplete(ctx context.Context, assetID, ownerID uuid.UUID) (AssetForComplete, error)
	// MarkUploaded moves INITIATED → UPLOADED; false if it was not INITIATED.
	MarkUploaded(ctx context.Context, assetID, ownerID uuid.UUID) (bool, error)
	GetAccess(ctx context.Context, assetID uuid.UUID) (AssetAccess, error)
	// LeaseScanJobs claims up to limit PENDING uploaded assets for lease (no TX held afterwards).
	LeaseScanJobs(ctx context.Context, limit int, lease time.Duration) ([]ScanJob, error)
	// FinishScan writes the verdict to the asset, its attachment rows and the
	// attachment.scanned event in one statement (no-op when no longer PENDING).
	FinishScan(ctx context.Context, v ScanVerdict) error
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
	// AttachmentIDs are validated (≤10, unique) and attached atomically in the send TX.
	AttachmentIDs []uuid.UUID
	Now           time.Time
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

// AttachmentDTO is attachment metadata in a message (no URL: #25 signs on demand).
type AttachmentDTO struct {
	ID          uuid.UUID
	Position    int16
	Filename    string
	ContentType string
	SizeBytes   int64
	WidthPx     *int32
	HeightPx    *int32
	ScanState   string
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
	Attachments []AttachmentDTO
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
