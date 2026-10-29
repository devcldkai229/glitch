package entitlement

import (
	"time"

	"github.com/google/uuid"
)

// Snapshot is an evaluated entitlement right with policy version fencing.
type Snapshot struct {
	ID                   uuid.UUID
	SubscriberType       SubscriberType
	SubscriberID         uuid.UUID
	FeatureKey           string
	Allowed              bool
	HardLimit            *int64
	EffectiveFrom        time.Time
	ExpiresAt            *time.Time
	PolicyVersion        int64
	SourceSubscriptionID *uuid.UUID
	CreatedAt            time.Time
	UpdatedAt            time.Time
	Version              int64
}
