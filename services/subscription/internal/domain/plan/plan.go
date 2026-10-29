package plan

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Plan is a commercial plan definition in the catalogue.
type Plan struct {
	ID            uuid.UUID
	Code          string
	Name          string
	Scope         Scope
	TierRank      int
	State         State
	BillingPeriod BillingPeriod
	PriceMinor    int64
	Currency      string
	TrialDays     *int
	EffectiveFrom time.Time
	EffectiveTo   *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Version       int64
}

// Version is an append-only feature catalogue snapshot for a plan.
type Version struct {
	ID           uuid.UUID
	PlanID       uuid.UUID
	Revision     int
	ValidFrom    time.Time
	ValidTo      *time.Time
	FeaturesJSON json.RawMessage
	Checksum     []byte
	CreatedAt    time.Time
}

// Entitlement is a normalized feature grant on a plan revision.
type Entitlement struct {
	ID            uuid.UUID
	PlanVersionID uuid.UUID
	FeatureKey    string
	IsEnabled     bool
	QuotaLimit    *int64
	QuotaPeriod   *QuotaPeriod
	Dimension     *string
	OveragePolicy *OveragePolicy
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Version       int64
}
