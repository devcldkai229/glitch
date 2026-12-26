package ports

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/session"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
)

// ProfileRepository loads and persists user profiles.
type ProfileRepository interface {
	// Full-row reads for write paths (version / OIDC fields required).
	FindByOIDC(ctx context.Context, issuer, subject string) (userprofile.Profile, error)
	FindByID(ctx context.Context, id uuid.UUID) (userprofile.Profile, error)

	// Narrow projections for hot-path reads (index predicates + response columns only).
	FindByOIDCProjected(ctx context.Context, issuer, subject string) (userprofile.Profile, error)
	FindByIDProjected(ctx context.Context, id uuid.UUID) (userprofile.Profile, error)
	FindByHandleNormalized(ctx context.Context, handleNormalized string) (userprofile.Profile, error)
	// FindByIDsProjected batch-loads public profile fields for the given IDs (no N+1).
	FindByIDsProjected(ctx context.Context, ids []uuid.UUID) ([]userprofile.Profile, error)
	// FindByIDsInternal batch-loads public fields by PK including soft-deleted rows.
	FindByIDsInternal(ctx context.Context, ids []uuid.UUID) ([]userprofile.Profile, error)

	Create(ctx context.Context, p userprofile.Profile) error
	Update(ctx context.Context, p userprofile.Profile) error
	// UpdateIfVersion updates when version matches; returns false on stale/missing row.
	UpdateIfVersion(ctx context.Context, p userprofile.Profile, expectedVersion int64) (updated bool, err error)
	// FindStatusByID loads id/status/updated_at/version only (internal status API).
	FindStatusByID(ctx context.Context, id uuid.UUID) (userprofile.Profile, error)

	// HandleExists uses EXISTS/LIMIT 1 against the partial unique handle index.
	HandleExists(ctx context.Context, handleNormalized string) (bool, error)
	HandleExistsExcept(ctx context.Context, handleNormalized string, exceptUserID uuid.UUID) (bool, error)
}

// InterestRepository manages explicit topic interests and the topic catalog.
type InterestRepository interface {
	ListActiveTopics(ctx context.Context) ([]userprofile.TopicCatalogEntry, error)
	ActiveTopicKeys(ctx context.Context, keys []string) (map[string]struct{}, error)
	ListExplicitByUser(ctx context.Context, userID uuid.UUID) ([]userprofile.TopicInterest, error)
	ReplaceExplicit(ctx context.Context, userID uuid.UUID, interests []userprofile.TopicInterest) error
}

// ConsentOutboxPayload is written to identity.outbox_events on consent-relevant preference changes.
type ConsentOutboxPayload struct {
	UserID                uuid.UUID `json:"user_id"`
	AllowDiscovery        bool      `json:"allow_discovery"`
	AllowBehaviorTracking bool      `json:"allow_behavior_tracking"`
	AllowAIFeatures       bool      `json:"allow_ai_features"`
	AllowModelTraining    bool      `json:"allow_model_training"`
	PrivacyPolicyVersion  string    `json:"privacy_policy_version"`
	Version               int64     `json:"version"`
}

// PreferencesRepository loads and updates identity.user_preferences (UNIQUE user_id).
type PreferencesRepository interface {
	FindByUserID(ctx context.Context, userID uuid.UUID) (userprofile.Preferences, error)
	// CreateDefaults inserts schema defaults; unique races are ignored (idempotent).
	CreateDefaults(ctx context.Context, userID uuid.UUID) error
	// UpdateIfVersion updates when version matches; writes consent outbox in the same TX when payload != nil.
	// Returns false when no row matched (stale version or missing).
	UpdateIfVersion(ctx context.Context, p userprofile.Preferences, expectedVersion int64, consent *ConsentOutboxPayload) (updated bool, err error)
}

// BlockListCursor is a keyset cursor for listing blocks (created_at DESC, id DESC).
type BlockListCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// BlockEventPayload is written to outbox on block/unblock.
type BlockEventPayload struct {
	BlockerUserID uuid.UUID `json:"blocker_user_id"`
	BlockedUserID uuid.UUID `json:"blocked_user_id"`
	OccurredAt    time.Time `json:"occurred_at"`
}

// BlockRepository manages identity.user_blocks for the authenticated blocker.
type BlockRepository interface {
	Upsert(ctx context.Context, b userprofile.Block, event *BlockEventPayload) (userprofile.Block, error)
	ListByBlocker(ctx context.Context, blockerID uuid.UUID, cursor *BlockListCursor, limit int) ([]userprofile.Block, error)
	Delete(ctx context.Context, blockerID, blockedID uuid.UUID, event *BlockEventPayload) (deleted bool, err error)
	Exists(ctx context.Context, blockerID, blockedID uuid.UUID) (bool, error)
}

// SessionListCursor is a keyset cursor for listing session audits (started_at DESC, id DESC).
type SessionListCursor struct {
	StartedAt time.Time
	ID        uuid.UUID
}

// SessionAuditRepository reads identity.user_sessions_audit (write lifecycle not wired yet).
type SessionAuditRepository interface {
	ListByUser(ctx context.Context, userID uuid.UUID, cursor *SessionListCursor, limit int) ([]session.Audit, error)
	// Write lifecycle (SESSIONS.md): hash = SHA-256 of the BFF's app session id.
	// family is the refresh-token family the device signed in with (nil if unknown).
	RegisterSession(ctx context.Context, userID uuid.UUID, hash []byte, family *uuid.UUID, deviceLabel *string, now time.Time) error
	TouchSession(ctx context.Context, userID uuid.UUID, hash []byte, now time.Time, minGap time.Duration) (revoked, found bool, err error)
	RevokeSession(ctx context.Context, userID, id uuid.UUID, reason string, now time.Time) (bool, error)
	RevokeSessionByHash(ctx context.Context, userID uuid.UUID, hash []byte, reason string, now time.Time) error
	// Revoking a session also revokes its refresh family. RevokeOtherSessions
	// additionally revokes every other refresh family of account when both
	// account and keepFamily are known.
	RevokeOtherSessions(ctx context.Context, userID uuid.UUID, keep []byte, account, keepFamily *uuid.UUID, now time.Time) (int64, error)
	CurrentSessionID(ctx context.Context, userID uuid.UUID, hash []byte) (uuid.UUID, error)
}

// DeletionRequestedPayload is written to outbox when a deletion request is accepted.
type DeletionRequestedPayload struct {
	UserID       uuid.UUID `json:"user_id"`
	RequestID    uuid.UUID `json:"request_id"`
	ScheduledFor time.Time `json:"scheduled_for"`
	OccurredAt   time.Time `json:"occurred_at"`
}

// DeletionRequestRepository manages identity.account_deletion_requests (accept path only).
type DeletionRequestRepository interface {
	// CreateOrGet inserts a SCHEDULED request + flips profile to DELETION_PENDING + outbox in one TX.
	// created=false when the same idempotency key already exists.
	CreateOrGet(ctx context.Context, req accountdeletion.Request, event *DeletionRequestedPayload) (out accountdeletion.Request, created bool, err error)
	FindByUserAndKey(ctx context.Context, userID, idempotencyKey uuid.UUID) (accountdeletion.Request, error)
	FindOpenByUser(ctx context.Context, userID uuid.UUID) (accountdeletion.Request, error)
	// Cancel withdraws the open request during its grace period and restores
	// the profile to ACTIVE (+ outbox) in one TX.
	Cancel(ctx context.Context, userID uuid.UUID, now time.Time) (accountdeletion.Request, error)
}

// OwnedCommunity is a community the user still owns (Community #61).
type OwnedCommunity struct {
	ID   uuid.UUID `json:"id"`
	Slug string    `json:"slug"`
	Name string    `json:"name"`
}

// CommunityOwnership asks Community (the authority) which communities a
// user owns; a deletion request is refused while the list is not empty.
type CommunityOwnership interface {
	OwnedCommunities(ctx context.Context, userID uuid.UUID) ([]OwnedCommunity, error)
}

// ObjectStore issues LocalStack-only presigned URLs and verifies uploaded objects.
type ObjectStore interface {
	PresignPut(ctx context.Context, objectKey, contentType string, maxBytes int64) (url string, err error)
	PresignGet(ctx context.Context, objectKey string) (url string, err error)
	HeadObject(ctx context.Context, objectKey string) (contentType string, size int64, err error)
	GetObjectHeadBytes(ctx context.Context, objectKey string, n int) ([]byte, error)
}
