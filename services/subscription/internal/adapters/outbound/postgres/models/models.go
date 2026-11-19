package models

import (
	"time"

	"github.com/google/uuid"
)

// Plan maps subscription.plans.
type Plan struct {
	ID            uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	Code          string     `gorm:"column:code"`
	Name          string     `gorm:"column:name"`
	Scope         string     `gorm:"column:scope"`
	TierRank      int        `gorm:"column:tier_rank"`
	State         string     `gorm:"column:state"`
	BillingPeriod string     `gorm:"column:billing_period"`
	PriceMinor    int64      `gorm:"column:price_minor"`
	Currency      string     `gorm:"column:currency"`
	TrialDays     *int       `gorm:"column:trial_days"`
	EffectiveFrom time.Time  `gorm:"column:effective_from"`
	EffectiveTo   *time.Time `gorm:"column:effective_to"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at"`
	Version       int64      `gorm:"column:version"`
}

func (Plan) TableName() string { return "subscription.plans" }

// PlanVersion maps subscription.plan_versions.
type PlanVersion struct {
	ID           uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	PlanID       uuid.UUID  `gorm:"column:plan_id;type:uuid"`
	Revision     int        `gorm:"column:revision"`
	ValidFrom    time.Time  `gorm:"column:valid_from"`
	ValidTo      *time.Time `gorm:"column:valid_to"`
	FeaturesJSON []byte     `gorm:"column:features_json;type:jsonb"`
	Checksum     []byte     `gorm:"column:checksum"`
	CreatedAt    time.Time  `gorm:"column:created_at"`
}

func (PlanVersion) TableName() string { return "subscription.plan_versions" }

// PlanEntitlement maps subscription.plan_entitlements.
type PlanEntitlement struct {
	ID            uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	PlanVersionID uuid.UUID `gorm:"column:plan_version_id;type:uuid"`
	FeatureKey    string    `gorm:"column:feature_key"`
	IsEnabled     bool      `gorm:"column:is_enabled"`
	QuotaLimit    *int64    `gorm:"column:quota_limit"`
	QuotaPeriod   *string   `gorm:"column:quota_period"`
	Dimension     *string   `gorm:"column:dimension"`
	OveragePolicy *string   `gorm:"column:overage_policy"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
	Version       int64     `gorm:"column:version"`
}

func (PlanEntitlement) TableName() string { return "subscription.plan_entitlements" }

// Subscription maps subscription.subscriptions.
type Subscription struct {
	ID                      uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	SubscriberType          string     `gorm:"column:subscriber_type"`
	SubscriberID            uuid.UUID  `gorm:"column:subscriber_id;type:uuid"`
	PlanVersionID           uuid.UUID  `gorm:"column:plan_version_id;type:uuid"`
	Status                  string     `gorm:"column:status"`
	GraceUntil              *time.Time `gorm:"column:grace_until"`
	StartedAt               time.Time  `gorm:"column:started_at"`
	CurrentPeriodStart      time.Time  `gorm:"column:current_period_start"`
	CurrentPeriodEnd        time.Time  `gorm:"column:current_period_end"`
	CancelAtPeriodEnd       bool       `gorm:"column:cancel_at_period_end"`
	CanceledAt              *time.Time `gorm:"column:canceled_at"`
	TrialEnd                *time.Time `gorm:"column:trial_end"`
	ProviderCustomerRef     *string    `gorm:"column:provider_customer_ref"`
	ProviderSubscriptionRef *string    `gorm:"column:provider_subscription_ref"`
	BillingEpoch            int64      `gorm:"column:billing_epoch"`
	NextTransitionAt        *time.Time `gorm:"column:next_transition_at"`
	ScheduledPlanVersionID  *uuid.UUID `gorm:"column:scheduled_plan_version_id;type:uuid"`
	CreatedAt               time.Time  `gorm:"column:created_at"`
	UpdatedAt               time.Time  `gorm:"column:updated_at"`
	Version                 int64      `gorm:"column:version"`
}

func (Subscription) TableName() string { return "subscription.subscriptions" }

// UsagePeriod maps subscription.usage_periods.
type UsagePeriod struct {
	ID             uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	SubscriberType string    `gorm:"column:subscriber_type"`
	SubscriberID   uuid.UUID `gorm:"column:subscriber_id;type:uuid"`
	FeatureKey     string    `gorm:"column:feature_key"`
	PeriodStart    time.Time `gorm:"column:period_start"`
	PeriodEnd      time.Time `gorm:"column:period_end"`
	Consumed       int64     `gorm:"column:consumed"`
	Reserved       int64     `gorm:"column:reserved"`
	HardLimit      *int64    `gorm:"column:hard_limit"`
	CounterVersion int64     `gorm:"column:counter_version"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
	Version        int64     `gorm:"column:version"`
}

func (UsagePeriod) TableName() string { return "subscription.usage_periods" }

// Invoice maps subscription.invoices.
type Invoice struct {
	ID             uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	SubscriberType string     `gorm:"column:subscriber_type"`
	SubscriberID   uuid.UUID  `gorm:"column:subscriber_id;type:uuid"`
	SubscriptionID uuid.UUID  `gorm:"column:subscription_id;type:uuid"`
	InvoiceNumber  string     `gorm:"column:invoice_number"`
	Status         string     `gorm:"column:status"`
	PeriodStart    time.Time  `gorm:"column:period_start"`
	PeriodEnd      time.Time  `gorm:"column:period_end"`
	SubtotalMinor  int64      `gorm:"column:subtotal_minor"`
	TaxMinor       int64      `gorm:"column:tax_minor"`
	TotalMinor     int64      `gorm:"column:total_minor"`
	Currency       string     `gorm:"column:currency"`
	IssuedAt       *time.Time `gorm:"column:issued_at"`
	DueAt          *time.Time `gorm:"column:due_at"`
	PaidAt         *time.Time `gorm:"column:paid_at"`
	CreatedAt      time.Time  `gorm:"column:created_at"`
	UpdatedAt      time.Time  `gorm:"column:updated_at"`
	Version        int64      `gorm:"column:version"`
}

func (Invoice) TableName() string { return "subscription.invoices" }

// OutboxEvent maps subscription.outbox_events.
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

func (OutboxEvent) TableName() string { return "subscription.outbox_events" }

// ConsumerInbox maps subscription.consumer_inbox.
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

func (ConsumerInbox) TableName() string { return "subscription.consumer_inbox" }
