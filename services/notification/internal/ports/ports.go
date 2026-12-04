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
