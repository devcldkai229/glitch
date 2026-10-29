package userprofile

import (
	"time"

	"github.com/google/uuid"
)

// Profile is the platform user identity aggregate.
type Profile struct {
	ID                    uuid.UUID
	OIDCIssuer            string
	OIDCSubject           string
	Handle                string
	HandleNormalized      string
	DisplayName           string
	Bio                   *string
	AvatarKind            AvatarKind
	AvatarStyle           *string
	AvatarSeed            *string
	AvatarObjectKey       *string
	Locale                *string
	Timezone              *string
	Status                UserStatus
	StatusReason          *string
	StatusChangedAt       *time.Time
	LastSeenAt            *time.Time
	ProfileVisibility     Visibility
	OnboardingCompletedAt *time.Time
	DeletedAt             *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
	Version               int64
}

// TopicCatalogEntry is an active onboarding topic from identity.topic_catalog.
type TopicCatalogEntry struct {
	TopicKey  string
	Label     string
	SortOrder int
	Active    bool
}

// Preferences holds privacy and notification defaults for a user.
type Preferences struct {
	ID                    uuid.UUID
	UserID                uuid.UUID
	AllowDM               bool
	AllowMentions         bool
	AllowDiscovery        bool
	AllowBehaviorTracking bool
	AllowAIFeatures       bool
	AllowModelTraining    bool
	SafetyFilterLevel     int16
	NotifyPush            bool
	NotifyEmail           bool
	DigestFrequency       DigestFrequency
	PrivacyPolicyVersion  *string
	ConsentUpdatedAt      *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
	Version               int64
}

// TopicInterest is an explicit topic signal for cold-start recommendation.
type TopicInterest struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	TopicKey   string
	Weight     float64
	Source     InterestSource
	CapturedAt time.Time
	ExpiresAt  *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Version    int64
}

// Block is a user-to-user block relationship.
type Block struct {
	ID            uuid.UUID
	BlockerUserID uuid.UUID
	BlockedUserID uuid.UUID
	ReasonCode    *BlockReason
	ExpiresAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Version       int64
}
