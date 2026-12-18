// Package ports declares the Notification service's store and dependency
// boundaries. Adapters implement them; use cases decide.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/google/uuid"
)

var (
	// ErrNotFound means the row does not exist (or is not the caller's).
	ErrNotFound = errors.New("notification: not found")
	// ErrConflict means the change clashes with another owner's row.
	ErrConflict = errors.New("notification: conflict")
	// ErrVersion means an If-Match check failed or a create raced an existing row.
	ErrVersion = errors.New("notification: version conflict")
	// ErrLimit means a per-user cap was reached.
	ErrLimit = errors.New("notification: limit reached")
	// ErrInactive means the caller's account exists but is not ACTIVE.
	ErrInactive = errors.New("notification: account not active")
	// ErrUnavailable means a dependency (Community, Identity) could not answer.
	ErrUnavailable = errors.New("notification: dependency unavailable")
)

// UserResolver maps the token (issuer, subject) to an Identity user id + status.
type UserResolver interface {
	Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, string, error)
}

// CommunityAuthz is Community #64 and #63.
type CommunityAuthz interface {
	// CheckUsers returns which users hold every permission in need on channelID.
	CheckUsers(ctx context.Context, channelID uuid.UUID, userIDs []uuid.UUID, need []string) (map[uuid.UUID]bool, error)
	// RoleMembers lists a role's active members; truncated=true when more exist than limit.
	RoleMembers(ctx context.Context, communityID, roleID uuid.UUID, limit int) (ids []uuid.UUID, truncated bool, err error)
}

// Blocks is Identity blocks/check.
type Blocks interface {
	// Blocked returns the users with a block in either direction with actor.
	Blocked(ctx context.Context, actor uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]bool, error)
}

// Friends lists a user's accepted friends (Identity internal read).
type Friends interface {
	// FriendIDs returns one page of accepted friend ids and the next cursor ("" at the end).
	FriendIDs(ctx context.Context, userID uuid.UUID, cursor string) ([]uuid.UUID, string, error)
}

// NewNotification is one row to insert.
type NewNotification struct {
	ID            uuid.UUID
	RecipientID   uuid.UUID
	SourceEventID uuid.UUID
	Type          notification.Type
	CommunityID   *uuid.UUID
	ChannelID     *uuid.UUID
	ActorID       *uuid.UUID
	ObjectType    *string
	ObjectID      *uuid.UUID
	ObjectSeq     *int64
	ThreadID      *uuid.UUID
	Title         *string
	BodyPreview   *string
	ExpiresAt     *time.Time
}

// Item is an inbox row.
type Item struct {
	ID          uuid.UUID
	Type        notification.Type
	CommunityID *uuid.UUID
	ChannelID   *uuid.UUID
	ActorID     *uuid.UUID
	ObjectType  *string
	ObjectID    *uuid.UUID
	ObjectSeq   *int64
	ThreadID    *uuid.UUID
	Title       *string
	BodyPreview *string
	ReadAt      *time.Time
	CreatedAt   time.Time
}

// Cursor is the inbox keyset (created_at DESC, id DESC).
type Cursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// Badge is the unread mention/reply count of one channel (#3).
type Badge struct {
	CommunityID *uuid.UUID
	ChannelID   *uuid.UUID
	Count       int
}

// ReadFilter narrows a bulk mark-read (#5). Zero values mean "any".
type ReadFilter struct {
	Before      *time.Time
	CommunityID *uuid.UUID
	ChannelID   *uuid.UUID
}

// Store is the notification inbox.
type Store interface {
	// Insert writes rows once per (recipient, source event, type) and, in the
	// same transaction, one notification.created outbox event per inserted
	// row. Redelivered events insert (and push) nothing.
	Insert(ctx context.Context, rows []NewNotification, now time.Time) ([]Item, error)
	// OnMessageChanged records a message edit (applied only when revision is
	// newer) or delete (final) and applies it to the message's notifications.
	OnMessageChanged(ctx context.Context, messageID uuid.UUID, revision int64, preview *string, deleted bool, now time.Time) (int64, error)
	// CancelMemberMessages hides a removed member's message notifications of a community.
	CancelMemberMessages(ctx context.Context, userID, communityID uuid.UUID, now time.Time) (int64, error)
	// EraseUserStep runs one batch of account erasure; done=true once the
	// notification.user_erasure_completed answer is written.
	EraseUserStep(ctx context.Context, userID, requestID uuid.UUID, now time.Time) (bool, error)

	List(ctx context.Context, userID uuid.UUID, unreadOnly bool, after *Cursor, limit int) ([]Item, error)
	// UnreadCount counts at most capAt unread rows.
	UnreadCount(ctx context.Context, userID uuid.UUID, capAt int) (int, error)
	Badges(ctx context.Context, userID uuid.UUID, communityIDs []uuid.UUID) ([]Badge, error)
	Get(ctx context.Context, userID, id uuid.UUID) (Item, error)
	// MarkRead marks one row; changed=false when it was already read.
	MarkRead(ctx context.Context, userID, id uuid.UUID, now time.Time) (item Item, changed bool, err error)
	MarkReadMany(ctx context.Context, userID uuid.UUID, f ReadFilter, now time.Time) (int64, error)
	Hide(ctx context.Context, userID, id uuid.UUID, now time.Time) error

	// Janitor (D-N3).
	DeleteOlderThan(ctx context.Context, cutoff time.Time, batch int) (int64, error)
	AutoReadOlderThan(ctx context.Context, cutoff time.Time, batch int, now time.Time) (int64, error)
}

// PreferenceStore holds notification_preferences.
type PreferenceStore interface {
	// ForRecipients returns the GLOBAL, COMMUNITY and CHANNEL rows that apply
	// to (communityID, channelID) for each user (§4.2, one query).
	ForRecipients(ctx context.Context, userIDs []uuid.UUID, communityID, channelID *uuid.UUID) ([]preference.Preference, error)
	// ListForUser returns the user's GLOBAL row plus overrides (of one
	// community when communityID != nil).
	ListForUser(ctx context.Context, userID uuid.UUID, communityID *uuid.UUID, limit int) ([]preference.Preference, error)
	// Upsert creates the scope row (expectedVersion nil, must not exist) or
	// updates it (expectedVersion must match). ErrVersion otherwise.
	Upsert(ctx context.Context, p preference.Preference, expectedVersion *int64, maxRows int, now time.Time) (preference.Preference, error)
	// Delete removes one scope row; deleting a missing row is not an error.
	Delete(ctx context.Context, userID uuid.UUID, scope preference.ScopeType, communityID, channelID *uuid.UUID) error
}

// --- Mobile push (GL-ADR-069, contracts/notification-push.md) ---

// PushDevice is a registered Expo push token (the token itself never leaves
// the store except to the sender).
type PushDevice struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Platform   string
	Label      string
	Locale     string
	CreatedAt  time.Time
	LastSeenAt time.Time
}

// NewPushDevice is a registration request.
type NewPushDevice struct {
	ID       uuid.UUID // used when the token is new
	UserID   uuid.UUID
	Platform string
	Token    string
	Label    string
	Locale   string
}

// PushTarget is one active device of a recipient.
type PushTarget struct {
	DeviceID uuid.UUID
	Token    string
	Locale   string
}

// PushJob is one claimed MOBILE_PUSH delivery.
type PushJob struct {
	DeliveryID     uuid.UUID
	NotificationID uuid.UUID
	Type           notification.Type
	Attempt        int // attempt number of this send (1 = first)
	// Skip is true when the notification was read or cancelled meanwhile.
	Skip    bool
	Targets []PushTarget
}

// Delivery outcomes written back by the dispatcher.
const (
	PushDelivered = "DELIVERED"
	PushRetrying  = "RETRYING"
	PushFailed    = "FAILED"
)

// PushTicket is an Expo ticket waiting for its receipt.
type PushTicket struct {
	TicketID string
	DeviceID uuid.UUID
}

// PushOutcome is the result of one delivery.
type PushOutcome struct {
	DeliveryID uuid.UUID
	// Attempt is the attempt number seen at claim: the write is fenced on it,
	// so a worker whose lease expired cannot overwrite a newer outcome.
	Attempt       int
	State         string // PushDelivered | PushRetrying | PushFailed
	NextAttemptAt *time.Time
	ErrorCode     string // bounded code, never provider text
	Tickets       []PushTicket
}

// PushStore holds devices, the MOBILE_PUSH deliveries and Expo tickets.
type PushStore interface {
	// RegisterDevice upserts by token. A token active under another user and
	// seen within takeoverAfter returns ErrConflict; an older one moves to
	// this user. The user's devices beyond maxActive are deleted
	// (least recently seen first). One transaction, serialized per user.
	RegisterDevice(ctx context.Context, d NewPushDevice, maxActive int, takeoverAfter time.Duration, now time.Time) (PushDevice, error)
	ListDevices(ctx context.Context, userID uuid.UUID) ([]PushDevice, error)
	// RemoveDevice deletes one of the user's devices; ErrNotFound when it is
	// not theirs.
	RemoveDevice(ctx context.Context, userID, deviceID uuid.UUID) error
	// RemoveDevices deletes devices Expo reported gone (any user).
	RemoveDevices(ctx context.Context, deviceIDs []uuid.UUID) error

	// ClaimPushes leases up to limit due deliveries (FOR UPDATE SKIP LOCKED),
	// counting the attempt, and returns them with their active devices. Due
	// rows that already used maxAttempts are marked FAILED instead.
	ClaimPushes(ctx context.Context, now time.Time, lease time.Duration, limit, maxAttempts int) ([]PushJob, error)
	// CompletePushes writes the outcomes and stores the tickets (one transaction).
	CompletePushes(ctx context.Context, out []PushOutcome, receiptAt, now time.Time) error
	// DueTickets returns tickets whose receipt can be read.
	DueTickets(ctx context.Context, now time.Time, limit int) ([]PushTicket, error)
	DeleteTickets(ctx context.Context, ticketIDs []string) error
	// PendingPushes counts MOBILE_PUSH deliveries not finished yet (gauge).
	PendingPushes(ctx context.Context) (int64, error)
}

// PushMessage is one Expo message (generic text only).
type PushMessage struct {
	To       string
	Title    string
	Body     string
	Data     map[string]string
	DeviceID uuid.UUID
}

// PushSendResult is Expo's answer for one message, in request order.
type PushSendResult struct {
	TicketID string
	// Error is "" on success, else a bounded code: DeviceNotRegistered,
	// MessageTooBig, MessageRateExceeded, InvalidCredentials, error.
	Error string
}

// PushSender is the Expo Push API.
type PushSender interface {
	// Send posts up to 100 messages; a non-nil error means the whole batch
	// failed (network, 5xx, 429) and should be retried.
	Send(ctx context.Context, msgs []PushMessage) ([]PushSendResult, error)
	// Receipts reads receipts; the map holds an error code ("" = delivered)
	// for each ticket Expo knows about.
	Receipts(ctx context.Context, ticketIDs []string) (map[string]string, error)
}
