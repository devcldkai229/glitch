package models

import (
	"time"

	"github.com/google/uuid"
)

// UserProfile maps identity.user_profiles.
type UserProfile struct {
	ID                    uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	OIDCIssuer            string     `gorm:"column:oidc_issuer"`
	OIDCSubject           string     `gorm:"column:oidc_subject"`
	Handle                string     `gorm:"column:handle"`
	HandleNormalized      string     `gorm:"column:handle_normalized"`
	DisplayName           string     `gorm:"column:display_name"`
	Bio                   *string    `gorm:"column:bio"`
	AvatarKind            string     `gorm:"column:avatar_kind"`
	AvatarStyle           *string    `gorm:"column:avatar_style"`
	AvatarSeed            *string    `gorm:"column:avatar_seed"`
	AvatarObjectKey       *string    `gorm:"column:avatar_object_key"`
	Locale                *string    `gorm:"column:locale"`
	Timezone              *string    `gorm:"column:timezone"`
	Status                string     `gorm:"column:status"`
	StatusReason          *string    `gorm:"column:status_reason"`
	StatusChangedAt       *time.Time `gorm:"column:status_changed_at"`
	LastSeenAt            *time.Time `gorm:"column:last_seen_at"`
	ProfileVisibility     string     `gorm:"column:profile_visibility"`
	OnboardingCompletedAt *time.Time `gorm:"column:onboarding_completed_at"`
	DeletedAt             *time.Time `gorm:"column:deleted_at"`
	CreatedAt             time.Time  `gorm:"column:created_at"`
	UpdatedAt             time.Time  `gorm:"column:updated_at"`
	Version               int64      `gorm:"column:version"`
}

func (UserProfile) TableName() string { return "identity.user_profiles" }

// TopicCatalog maps identity.topic_catalog.
type TopicCatalog struct {
	TopicKey  string    `gorm:"column:topic_key;primaryKey"`
	Label     string    `gorm:"column:label"`
	SortOrder int       `gorm:"column:sort_order"`
	Active    bool      `gorm:"column:active"`
	CreatedAt time.Time `gorm:"column:created_at"`
}

func (TopicCatalog) TableName() string { return "identity.topic_catalog" }

// UserPreferences maps identity.user_preferences.
type UserPreferences struct {
	ID                    uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	UserID                uuid.UUID  `gorm:"column:user_id;type:uuid"`
	AllowDM               bool       `gorm:"column:allow_dm"`
	AllowMentions         bool       `gorm:"column:allow_mentions"`
	AllowDiscovery        bool       `gorm:"column:allow_discovery"`
	AllowBehaviorTracking bool       `gorm:"column:allow_behavior_tracking"`
	AllowAIFeatures       bool       `gorm:"column:allow_ai_features"`
	AllowModelTraining    bool       `gorm:"column:allow_model_training"`
	SafetyFilterLevel     int16      `gorm:"column:safety_filter_level"`
	NotifyPush            bool       `gorm:"column:notify_push"`
	NotifyEmail           bool       `gorm:"column:notify_email"`
	DigestFrequency       string     `gorm:"column:digest_frequency"`
	PrivacyPolicyVersion  *string    `gorm:"column:privacy_policy_version"`
	ConsentUpdatedAt      *time.Time `gorm:"column:consent_updated_at"`
	CreatedAt             time.Time  `gorm:"column:created_at"`
	UpdatedAt             time.Time  `gorm:"column:updated_at"`
	Version               int64      `gorm:"column:version"`
}

func (UserPreferences) TableName() string { return "identity.user_preferences" }

// UserTopicInterest maps identity.user_topic_interests.
type UserTopicInterest struct {
	ID         uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	UserID     uuid.UUID  `gorm:"column:user_id;type:uuid"`
	TopicKey   string     `gorm:"column:topic_key"`
	Weight     float64    `gorm:"column:weight;type:numeric(5,4)"`
	Source     string     `gorm:"column:source"`
	CapturedAt time.Time  `gorm:"column:captured_at"`
	ExpiresAt  *time.Time `gorm:"column:expires_at"`
	CreatedAt  time.Time  `gorm:"column:created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at"`
	Version    int64      `gorm:"column:version"`
}

func (UserTopicInterest) TableName() string { return "identity.user_topic_interests" }

// UserBlock maps identity.user_blocks.
type UserBlock struct {
	ID            uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	BlockerUserID uuid.UUID  `gorm:"column:blocker_user_id;type:uuid"`
	BlockedUserID uuid.UUID  `gorm:"column:blocked_user_id;type:uuid"`
	ReasonCode    *string    `gorm:"column:reason_code"`
	ExpiresAt     *time.Time `gorm:"column:expires_at"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at"`
	Version       int64      `gorm:"column:version"`
}

func (UserBlock) TableName() string { return "identity.user_blocks" }

// Friendship maps identity.friendships (00009): one row per unordered pair,
// UserLowID < UserHighID. Status PENDING|ACCEPTED; decline/cancel/unfriend delete the row.
type Friendship struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	UserLowID       uuid.UUID  `gorm:"column:user_low_id;type:uuid"`
	UserHighID      uuid.UUID  `gorm:"column:user_high_id;type:uuid"`
	RequesterUserID uuid.UUID  `gorm:"column:requester_user_id;type:uuid"`
	Status          string     `gorm:"column:status"`
	RequestedAt     time.Time  `gorm:"column:requested_at"`
	AcceptedAt      *time.Time `gorm:"column:accepted_at"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	Version         int64      `gorm:"column:version"`
}

func (Friendship) TableName() string { return "identity.friendships" }

// UserSessionAudit maps identity.user_sessions_audit.
type UserSessionAudit struct {
	ID               uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	UserID           uuid.UUID  `gorm:"column:user_id;type:uuid"`
	SessionHash      []byte     `gorm:"column:session_hash"`
	DeviceLabel      *string    `gorm:"column:device_label"`
	StartedAt        time.Time  `gorm:"column:started_at"`
	LastActiveAt     *time.Time `gorm:"column:last_active_at"`
	RevokedAt        *time.Time `gorm:"column:revoked_at"`
	RevocationReason *string    `gorm:"column:revocation_reason"`
	IPPrefix         *string    `gorm:"column:ip_prefix;type:inet"`
	UserAgentHash    []byte     `gorm:"column:user_agent_hash"`
	RefreshFamilyID  *uuid.UUID `gorm:"column:refresh_family_id;type:uuid"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at"`
	Version          int64      `gorm:"column:version"`
}

func (UserSessionAudit) TableName() string { return "identity.user_sessions_audit" }

// AccountDeletionRequest maps identity.account_deletion_requests.
type AccountDeletionRequest struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	UserID         uuid.UUID  `gorm:"column:user_id;type:uuid"`
	RequestedAt    time.Time  `gorm:"column:requested_at"`
	ScheduledFor   *time.Time `gorm:"column:scheduled_for"`
	State          string     `gorm:"column:state"`
	LegalHold      bool       `gorm:"column:legal_hold"`
	ProcessedAt    *time.Time `gorm:"column:processed_at"`
	FailureCode    *string    `gorm:"column:failure_code"`
	IdempotencyKey uuid.UUID  `gorm:"column:idempotency_key;type:uuid"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at"`
	Version        int64      `gorm:"column:version"`
	LeaseOwner     *string    `gorm:"column:lease_owner"`
	LeaseUntil     *time.Time `gorm:"column:lease_until"`
	Attempts       int        `gorm:"column:attempts"`
	StartedAt      *time.Time `gorm:"column:started_at"`
	LastEmittedAt  *time.Time `gorm:"column:last_emitted_at"`
	CancelledAt    *time.Time `gorm:"column:cancelled_at"`
}

// AccountDeletionStep maps identity.account_deletion_steps (one row per
// service that must confirm erasure).
type AccountDeletionStep struct {
	RequestID   uuid.UUID  `gorm:"column:request_id;type:uuid;primaryKey"`
	Service     string     `gorm:"column:service;primaryKey"`
	Status      string     `gorm:"column:status"`
	CompletedAt *time.Time `gorm:"column:completed_at"`
	UpdatedAt   time.Time  `gorm:"column:updated_at"`
}

func (AccountDeletionStep) TableName() string { return "identity.account_deletion_steps" }

func (AccountDeletionRequest) TableName() string { return "identity.account_deletion_requests" }

// OutboxEvent maps identity.outbox_events.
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

func (OutboxEvent) TableName() string { return "identity.outbox_events" }

// ConsumerInbox maps identity.consumer_inbox.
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

func (ConsumerInbox) TableName() string { return "identity.consumer_inbox" }
