package usage

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Period is a persistent counter bucket for metered features.
type Period struct {
	ID             uuid.UUID
	SubscriberType SubscriberType
	SubscriberID   uuid.UUID
	FeatureKey     string
	PeriodStart    time.Time
	PeriodEnd      time.Time
	Consumed       int64
	Reserved       int64
	HardLimit      *int64
	CounterVersion int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Version        int64
}

// Reservation is a lease-based quota claim against a usage period.
type Reservation struct {
	ID             uuid.UUID
	UsagePeriodID  uuid.UUID
	OperationKey   uuid.UUID
	Units          int64
	State          ReservationState
	LeasedUntil    *time.Time
	CommittedAt    *time.Time
	ReleasedAt     *time.Time
	FeatureContext json.RawMessage
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Version        int64
}

// Event is an append-only ingested usage fact.
type Event struct {
	ID             uuid.UUID
	EventKey       uuid.UUID
	SubscriberType SubscriberType
	SubscriberID   uuid.UUID
	FeatureKey     string
	Units          int64
	OccurredAt     time.Time
	IngestedAt     time.Time
	SourceEventID  *uuid.UUID
	OriginService  *string
	PeriodStart    time.Time
	CreatedAt      time.Time
}
