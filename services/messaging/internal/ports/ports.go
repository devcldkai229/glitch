package ports

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/google/uuid"
)

// UserResolver maps the token (issuer, subject) to an Identity user id.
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
	// DirectConversationID is set (and CommunityID is Nil) when the channel is
	// a 1:1 DM (GL-ADR-031); PeerUserID is the other participant.
	DirectConversationID uuid.UUID
	PeerUserID           uuid.UUID
	// DenyReason explains a refused DM send: BLOCKING | DM_CLOSED | UNAVAILABLE.
	DenyReason string
}

// Scoped reports whether the result names a stream the caller may use:
// a community channel or a direct conversation.
func (r AuthzResult) Scoped() bool {
	return r.CommunityID != uuid.Nil || r.DirectConversationID != uuid.Nil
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
	// ErrThreadClosed means the thread is LOCKED or ARCHIVED (reply refused, nothing written).
	ErrThreadClosed = errors.New("messaging: thread closed")
	// ErrReplyInvalid means reply_to does not name a message of the same channel.
	ErrReplyInvalid = errors.New("messaging: reply target invalid")
	// ErrDedupConflict means a concurrent send with the same client_message_id won.
	ErrDedupConflict = errors.New("messaging: client dedup conflict")
	// ErrStickerInvalid means the sticker does not exist or is not ACTIVE.
	ErrStickerInvalid = errors.New("messaging: sticker invalid")
	// ErrConflict means an optimistic-concurrency (If-Match) check failed.
	ErrConflict = errors.New("messaging: version conflict")
	// ErrLimitReached means a per-resource cap is full (e.g. 50 pins per channel).
	ErrLimitReached = errors.New("messaging: limit reached")
	// ErrNotThreadable means the message cannot root a thread (it is itself a reply).
	ErrNotThreadable = errors.New("messaging: message cannot start a thread")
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
	ID          uuid.UUID
	OwnerUserID uuid.UUID
	CommunityID uuid.UUID // Nil for a DM upload
	// DirectConversationID scopes a DM upload (GL-ADR-031); Nil for a community.
	DirectConversationID uuid.UUID
	ObjectKey            string
	Bucket               string
	OriginalFilename     string
	ContentType          string
	SizeBytes            int64
	QuotaPerHour         int
}

// AssetForComplete is what #24 needs to verify an upload.
type AssetForComplete struct {
	ObjectKey   string
	ContentType string
	SizeBytes   int64
	UploadState string
	// Direct: a DM upload (no community plan, so no storage reservation to commit).
	Direct bool
}

// AssetAccess is what #25 needs to decide and sign a download.
type AssetAccess struct {
	OwnerUserID      uuid.UUID
	ObjectKey        string
	ContentType      string
	OriginalFilename string
	ScanState        string
	UploadState      string
	SizeBytes        int64
	// Attached is set when the asset belongs to a message; ChannelID/MessageDeleted describe it.
	Attached       bool
	ChannelID      uuid.UUID
	MessageDeleted bool
	// MessageAuthorID/MessageModerationState let #25 apply the same redaction
	// as message reads: a non-VISIBLE message's files are author/moderator only.
	MessageAuthorID        *uuid.UUID
	MessageModerationState string
}

// ChannelAttachment is one file of an active, visible channel message (Lens, AI-9).
type ChannelAttachment struct {
	AssetID     uuid.UUID
	MessageID   uuid.UUID
	ChannelSeq  int64
	Filename    string
	ContentType string
	SizeBytes   int64
	ScanState   string
	CreatedAt   time.Time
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
	// StickerID sends a sticker (no attachments; the body may be empty).
	StickerID *uuid.UUID
	// ThreadID/ThreadRootID are set for a thread reply (#16): the reply shares the
	// parent channel's seq and bumps the thread counters in the same transaction.
	ThreadID     *uuid.UUID
	ThreadRootID *uuid.UUID
	// Direct is set for a DM send (CommunityID is Nil, ChannelID = Direct.ID).
	Direct *Conversation
	// Kind is USER when empty; BOT for assistant replies (botmessage).
	Kind message.Kind
	Now  time.Time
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
	// Sticker is set for a sticker message (catalog metadata, no URLs: files are
	// served by GET /v1/stickers/{id}/file).
	Sticker   *StickerRef
	Reactions []ReactionSummary
	EditedAt  *time.Time
	Deleted   bool
	Pinned    bool
	// ModerationState is VISIBLE | PENDING | RESTRICTED. Non-VISIBLE bodies are
	// redacted for viewers other than the author and moderators (plan §5.2).
	ModerationState string
	// Redacted is set when Body/Attachments were withheld from this viewer.
	Redacted  bool
	CreatedAt time.Time
	Version   int64
}

// StickerRef is the sticker shown in a message.
type StickerRef struct {
	ID       uuid.UUID
	PackID   uuid.UUID
	PackName string
	Name     string
	NameVi   string
	Emoji    *string
	Animated bool
	Width    int
	Height   int
}

// StickerPack is one picker pack (catalog row, display + attribution fields).
type StickerPack struct {
	ID            uuid.UUID
	Slug          string
	Name          string
	NameVi        string
	Kind          string
	Category      string
	Source        string
	License       string
	Attribution   string
	SourceURL     string
	Animated      bool
	StickerCount  int
	TrayStickerID *uuid.UUID
}

// StickerItem is one sticker in a picker page, search result, favorites or recents.
type StickerItem struct {
	ID       uuid.UUID
	PackID   uuid.UUID
	Name     string
	NameVi   string
	Emoji    *string
	Animated bool
	Width    int
	Height   int
}

// StickerFile locates a sticker variant in object storage.
type StickerFile struct {
	ObjectKey   string
	ContentType string
	SHA256      string
}

// StickerCatalog is the read/favorites side of the sticker feature.
type StickerCatalog interface {
	ListPacks(ctx context.Context) ([]StickerPack, error)
	ListPackStickers(ctx context.Context, packID uuid.UUID, afterPosition, limit int) ([]StickerItem, error)
	Search(ctx context.Context, terms []string, limit int) ([]StickerItem, error)
	GetFile(ctx context.Context, id uuid.UUID, thumb bool) (StickerFile, error)
	Favorites(ctx context.Context, userID uuid.UUID) ([]StickerItem, error)
	AddFavorite(ctx context.Context, userID, stickerID uuid.UUID) error
	RemoveFavorite(ctx context.Context, userID, stickerID uuid.UUID) error
	Recents(ctx context.Context, userID uuid.UUID) ([]StickerItem, error)
}

// StickerObjects streams sticker files from object storage.
type StickerObjects interface {
	GetObject(ctx context.Context, objectKey string) (io.ReadCloser, int64, error)
}

// HistoryPage is a page of messages plus optional backfill reset.
type HistoryPage struct {
	Items []MessageDTO
	Reset bool
	// HasMoreBefore/HasMoreAfter are set by around_seq pages (#4).
	HasMoreBefore bool
	HasMoreAfter  bool
}

// MessageRepository is the messaging hot-path store (pgx).
type MessageRepository interface {
	FindByClientDedup(ctx context.Context, channelID, authorID, clientMessageID uuid.UUID) (message.Message, error)
	GetByIDInChannel(ctx context.Context, channelID, messageID uuid.UUID) (message.Message, error)
	Send(ctx context.Context, in SendInput) (message.Message, error)
	ListBefore(ctx context.Context, channelID uuid.UUID, beforeSeq int64, limit int) ([]message.Message, error)
	ListAfter(ctx context.Context, channelID uuid.UUID, afterSeq int64, limit int) ([]message.Message, error)
	LastSeq(ctx context.Context, channelID uuid.UUID) (int64, error)
	// Enrich builds DTOs. With uuid.Nil as viewer nothing in them depends on
	// who asked (Me is false), so they can be shared between readers.
	Enrich(ctx context.Context, viewerID uuid.UUID, msgs []message.Message) ([]MessageDTO, error)
	// MyReactions returns the emoji the viewer reacted with, per message.
	MyReactions(ctx context.Context, viewerID uuid.UUID, messageIDs []uuid.UUID) (map[uuid.UUID][]string, error)
	Edit(ctx context.Context, channelID, messageID, authorID uuid.UUID, newBody string, expectedVersion int64, revisionID, outboxID uuid.UUID, now time.Time) (message.Message, error)
	Delete(ctx context.Context, channelID, messageID uuid.UUID, actorID uuid.UUID, asModerator bool, outboxID uuid.UUID, now time.Time) (message.Message, error)
}

// AroundPage is #4: messages on both sides of an anchor seq (newest first).
type AroundPage struct {
	Messages      []message.Message
	HasMoreBefore bool
	HasMoreAfter  bool
}

// AroundReader pages the main timeline around a seq (two range scans, 1 RTT).
type AroundReader interface {
	ListAround(ctx context.Context, channelID uuid.UUID, seq int64, older, newer int) (AroundPage, error)
}

// Revision is one edit of a message (FR-032). Bodies are NULL once the message is deleted.
type Revision struct {
	Revision     int32
	EditorUserID *uuid.UUID
	PreviousBody *string
	NewBody      *string
	EditedAt     time.Time
}

// RevisionRepository reads messaging.message_revisions (#8).
type RevisionRepository interface {
	// ListRevisions returns found=false when the message is not an ACTIVE message of the channel.
	ListRevisions(ctx context.Context, channelID, messageID uuid.UUID, before int32, limit int) (found bool, revs []Revision, err error)
}

// Thread is a thread row as the API sees it.
type Thread struct {
	ID            uuid.UUID
	CommunityID   uuid.UUID
	ChannelID     uuid.UUID
	RootMessageID uuid.UUID
	CreatedBy     uuid.UUID
	Name          *string
	State         string
	ReplyCount    int64
	LastReplySeq  *int64
	ArchivedAt    *time.Time
	LockedAt      *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Version       int64
}

// CreateThreadInput opens a thread on a root message (#13).
type CreateThreadInput struct {
	ThreadID      uuid.UUID // used only when the row is created
	OutboxEventID uuid.UUID
	CommunityID   uuid.UUID // from authz (M6), never from the client
	ChannelID     uuid.UUID
	RootMessageID uuid.UUID
	UserID        uuid.UUID
	Name          *string
	Now           time.Time
}

// ThreadCursor is the keyset position of #14 (updated_at DESC, id DESC).
type ThreadCursor struct {
	UpdatedAt time.Time
	ID        uuid.UUID
}

// UpdateThreadInput is #17. Nil fields are left unchanged.
type UpdateThreadInput struct {
	ThreadID        uuid.UUID
	OutboxEventID   uuid.UUID
	ExpectedVersion int64
	Name            *string
	ClearName       bool
	State           *string
	Now             time.Time
}

// ThreadGetter loads a thread by id (PK).
type ThreadGetter interface {
	GetThread(ctx context.Context, threadID uuid.UUID) (Thread, error)
}

// ThreadRepository owns messaging.threads.
type ThreadRepository interface {
	// CreateThread returns the thread and created=false when the root already had one.
	// ErrNotFound: root missing/deleted/other channel; ErrNotThreadable: root is a reply.
	CreateThread(ctx context.Context, in CreateThreadInput) (t Thread, created bool, err error)
	GetThread(ctx context.Context, threadID uuid.UUID) (Thread, error)
	ListThreads(ctx context.Context, channelID uuid.UUID, state string, after *ThreadCursor, limit int) ([]Thread, error)
	// ListReplies loads the thread and its replies after afterSeq in one round trip.
	ListReplies(ctx context.Context, threadID uuid.UUID, afterSeq int64, limit int) (Thread, []message.Message, error)
	// UpdateThread: ErrNotFound when missing, ErrConflict on a stale version.
	UpdateThread(ctx context.Context, in UpdateThreadInput) (Thread, error)
}

// PinInput pins or unpins one message (#18/#19).
type PinInput struct {
	PinID         uuid.UUID // used only when the row is created
	OutboxEventID uuid.UUID
	ChannelID     uuid.UUID
	MessageID     uuid.UUID
	UserID        uuid.UUID
	Max           int
	Now           time.Time
}

// PinOutcome reports what one atomic pin statement did.
type PinOutcome struct {
	MessageFound bool
	LimitReached bool
	Changed      bool
}

// PinnedMessage is one #20 item.
type PinnedMessage struct {
	Message  message.Message
	PinnedAt time.Time
	PinnedBy uuid.UUID
}

// PinRepository owns messaging.message_pins (+ messages.pinned_at).
type PinRepository interface {
	Pin(ctx context.Context, in PinInput) (PinOutcome, error)
	Unpin(ctx context.Context, in PinInput) (PinOutcome, error)
	ListPins(ctx context.Context, channelID uuid.UUID, limit int) ([]PinnedMessage, error)
}

// ReactorReader pages the users who reacted with one key (#11).
type ReactorReader interface {
	// ListReactors returns found=false when the message is not in the channel.
	// Users are ordered by id, strictly after `after` (uuid.Nil = first page).
	ListReactors(ctx context.Context, channelID, messageID uuid.UUID, key string, after uuid.UUID, limit int) (found bool, users []uuid.UUID, err error)
}

// ErrLeaseLost means a worker's lease on a job was taken over (stop processing it).
var ErrLeaseLost = errors.New("messaging: lease lost")

// ChannelActivity is one #26 row: the channel's newest committed seq.
type ChannelActivity struct {
	ChannelID      uuid.UUID
	LastSeq        int64
	LastActivityAt *time.Time
}

// AuthorCursor is the #28 keyset position (created_at DESC, id DESC).
type AuthorCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// ContentDeletionInput is one #28 batch. EventIDs holds ≥ Limit UUIDv7s.
type ContentDeletionInput struct {
	UserID   uuid.UUID
	After    *AuthorCursor
	Limit    int
	EventIDs []uuid.UUID
	Now      time.Time
}

// ContentDeletionResult reports one batch; Done=false means call again with Next.
type ContentDeletionResult struct {
	Tombstoned int
	Done       bool
	Next       *AuthorCursor
}

// ClearReactionInput is #12 (moderator clears one emoji key).
type ClearReactionInput struct {
	OutboxEventID uuid.UUID
	ChannelID     uuid.UUID
	MessageID     uuid.UUID
	ActorID       uuid.UUID
	Key           string
	Now           time.Time
}

// RetentionJob is a channel retention job (messaging.message_retention_jobs).
type RetentionJob struct {
	ID             uuid.UUID
	CommunityID    uuid.UUID
	ChannelID      uuid.UUID
	CursorSeq      int64
	CutoffAt       time.Time
	State          string
	Attempts       int32
	ProcessedCount int64
	CreatedAt      time.Time
}

// EnqueueRetentionInput creates or tightens the open job of a channel.
type EnqueueRetentionInput struct {
	JobID       uuid.UUID // used only when the row is created
	CommunityID uuid.UUID
	ChannelID   uuid.UUID
	CutoffAt    time.Time
	Now         time.Time
}

// RetentionBatchInput applies one window of a leased job. EventIDs holds ≥ Window UUIDv7s.
type RetentionBatchInput struct {
	JobID    uuid.UUID
	Owner    string
	Window   int
	Lease    time.Duration
	EventIDs []uuid.UUID
	Now      time.Time
}

// RetentionBatchResult reports one window.
type RetentionBatchResult struct {
	Tombstoned     int
	CursorSeq      int64
	Done           bool
	ProcessedCount int64
}

// PurgeJob is an attachment object to delete from storage.
type PurgeJob struct {
	AssetID   uuid.UUID
	ObjectKey string
}

// InternalRepository serves #26–#28 and #12.
type InternalRepository interface {
	LastSeqs(ctx context.Context, channelIDs []uuid.UUID) ([]ChannelActivity, error)
	BatchGet(ctx context.Context, ids []uuid.UUID) ([]message.Message, error)
	DeleteAuthorContent(ctx context.Context, in ContentDeletionInput) (ContentDeletionResult, error)
	ClearReaction(ctx context.Context, in ClearReactionInput) (found bool, cleared int64, err error)
}

// RetentionRepository owns messaging.message_retention_jobs.
type RetentionRepository interface {
	EnqueueRetention(ctx context.Context, in EnqueueRetentionInput) (RetentionJob, error)
	ClaimRetention(ctx context.Context, owner string, lease time.Duration, now time.Time) (RetentionJob, bool, error)
	// RetentionBatch returns ErrLeaseLost when the job is no longer leased by owner.
	RetentionBatch(ctx context.Context, in RetentionBatchInput) (RetentionBatchResult, error)
	FailRetention(ctx context.Context, jobID uuid.UUID, owner string, maxAttempts int, code string) error
}

// PurgeRepository queues attachment objects of tombstoned messages for deletion.
type PurgeRepository interface {
	LeasePurge(ctx context.Context, limit int, lease time.Duration) ([]PurgeJob, error)
	MarkPurged(ctx context.Context, assetIDs []uuid.UUID) error
}

// ObjectDeleter removes storage objects (idempotent: a missing object is success).
type ObjectDeleter interface {
	DeleteObject(ctx context.Context, objectKey string) error
}

// ErasureJob is a claimed account-erasure purge job (migration 00012).
type ErasureJob struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	RequestID uuid.UUID
	State     string
	Attempts  int
}

// ErasureBatchInput runs one batch of a leased job.
type ErasureBatchInput struct {
	JobID             uuid.UUID
	Owner             string
	Limit             int
	Lease             time.Duration
	EventIDs          []uuid.UUID // ≥ Limit pre-generated ids (one per channel touched)
	CompletionEventID uuid.UUID
	Now               time.Time
}

// ErasureBatchResult reports one batch; Done = completion event written.
type ErasureBatchResult struct {
	Tombstoned int
	Events     int
	Total      int64
	Done       bool
}

// ErasureRepository persists account erasure purge jobs.
type ErasureRepository interface {
	EnqueuePurge(ctx context.Context, userID, requestID uuid.UUID, now time.Time) (state string, err error)
	ClaimPurge(ctx context.Context, owner string, lease time.Duration, now time.Time) (ErasureJob, bool, error)
	PurgeBatch(ctx context.Context, in ErasureBatchInput) (ErasureBatchResult, error)
	FailPurge(ctx context.Context, jobID uuid.UUID, owner string, maxAttempts int, code string) error
}

// Entitlement is one plan feature of a subscriber (Subscription #13).
type Entitlement struct {
	Allowed bool
	Limit   *int64 // nil = unlimited
}

// ErrQuotaExceeded: Subscription refused a quota reservation.
var ErrQuotaExceeded = errors.New("messaging: plan quota exceeded")

// PlanQuota is Subscription's entitlements and metered quota (#13–#16).
type PlanQuota interface {
	Feature(ctx context.Context, subscriberType string, subscriberID uuid.UUID, feature string) (Entitlement, error)
	Reserve(ctx context.Context, op uuid.UUID, subscriberType string, subscriberID uuid.UUID, feature string, units int64, lease time.Duration) error
	Commit(ctx context.Context, op uuid.UUID, units int64) error
	Release(ctx context.Context, op uuid.UUID) error
}

// Report is one member's report of a message (GL-ADR-056).
type Report struct {
	ID          uuid.UUID
	CommunityID uuid.UUID
	ChannelID   uuid.UUID
	MessageID   uuid.UUID
	ReporterID  uuid.UUID
	Reason      string
	Note        *string
	State       string
	ResolvedBy  *uuid.UUID
	ResolvedAt  *time.Time
	CreatedAt   time.Time
	// AI is set on a report filed by AI moderation (GL-ADR-070).
	AI *AIFinding
}

// AIFinding is what AI moderation said about a message, and the author's appeal.
type AIFinding struct {
	Category   string
	Confidence *float32
	AppealNote *string
	AppealedAt *time.Time
}

// ModerationInput is one finding of AI moderation about one revision of a message.
type ModerationInput struct {
	ReportID             uuid.UUID
	ChannelID, MessageID uuid.UUID
	ContentRevision      int64
	Reason, Category     string
	Confidence           *float32
	Note                 *string
	Hide                 bool
	Now                  time.Time
}

// ModerationOutcome says what the finding changed. Filed is false for a
// message that is gone, was edited since, or already has a finding for this
// revision (a moderator's answer to it stands).
type ModerationOutcome struct {
	Filed, Hidden bool
	// Stale: the message exists with another content revision.
	Stale bool
}

// ReportQueueItem is one reported message of a moderation queue: its latest
// report, how many open reports it has and the reasons given.
type ReportQueueItem struct {
	Report  Report
	Reports int
	Reasons []string
	// AI is the message's AI finding, also when the latest report is a member's.
	AI *AIFinding
}

// ReportRepository owns messaging.message_reports.
type ReportRepository interface {
	// Create inserts a report; created=false returns the reporter's existing one.
	Create(ctx context.Context, r Report) (out Report, created bool, err error)
	Get(ctx context.Context, id uuid.UUID) (Report, error)
	// QueueChannels lists the channels with reports in state for a community.
	QueueChannels(ctx context.Context, communityID uuid.UUID, state string) ([]uuid.UUID, error)
	// Queue pages reports of a community in state, restricted to channels,
	// grouped by message (latest report first), keyset on (created_at, id).
	Queue(ctx context.Context, communityID uuid.UUID, state string, channels []uuid.UUID, beforeAt time.Time, beforeID uuid.UUID, limit int) ([]ReportQueueItem, error)
	// Moderate files an AI finding and, when asked, hides the message.
	Moderate(ctx context.Context, in ModerationInput) (ModerationOutcome, error)
	// Appeal records the author's appeal against a hidden message; ok=false
	// when the message is not hidden or not theirs. A repeat keeps the first.
	Appeal(ctx context.Context, channelID, messageID, authorID uuid.UUID, note *string, now time.Time) (ok bool, err error)
	// Resolve closes every OPEN report of a message; it returns how many.
	// DISMISSED also shows a hidden message again.
	Resolve(ctx context.Context, messageID uuid.UUID, state string, by uuid.UUID, now time.Time) (int64, error)
}
