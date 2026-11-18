package subscription

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Subscription is the paid or trial subscription aggregate.
type Subscription struct {
	ID                      uuid.UUID
	SubscriberType          SubscriberType
	SubscriberID            uuid.UUID
	PlanVersionID           uuid.UUID
	Status                  Status
	GraceUntil              *time.Time
	StartedAt               time.Time
	CurrentPeriodStart      time.Time
	CurrentPeriodEnd        time.Time
	CancelAtPeriodEnd       bool
	CanceledAt              *time.Time
	TrialEnd                *time.Time
	ProviderCustomerRef     *string
	ProviderSubscriptionRef *string
	BillingEpoch            int64
	NextTransitionAt        *time.Time
	ScheduledPlanVersionID  *uuid.UUID
	CreatedAt               time.Time
	UpdatedAt               time.Time
	Version                 int64
}

// Transition is an append-only billing state transition.
type Transition struct {
	ID             uuid.UUID
	SubscriptionID uuid.UUID
	FromStatus     *Status // nil for the creating transition
	ToStatus       Status
	EffectiveAt    time.Time
	Cause          TransitionCause
	EventID        uuid.UUID
	ActorUserID    *uuid.UUID
	Metadata       json.RawMessage
	CreatedAt      time.Time
}
