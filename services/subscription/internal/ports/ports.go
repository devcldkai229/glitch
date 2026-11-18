// Package ports declares the Subscription service's store and dependency
// boundaries. The postgres adapter implements the stores; use cases decide.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/google/uuid"
)

var (
	// ErrNotFound means the row does not exist.
	ErrNotFound = errors.New("subscription: not found")
	// ErrCurrentExists means the subscriber already has a current subscription (uq_subscriptions_current).
	ErrCurrentExists = errors.New("subscription: current subscription exists")
	// ErrVersion means an If-Match / epoch check failed.
	ErrVersion = errors.New("subscription: version conflict")
	// ErrQuotaExceeded means a reservation would pass hard_limit.
	ErrQuotaExceeded = errors.New("subscription: quota exceeded")
	// ErrReservationState means the reservation is no longer RESERVED.
	ErrReservationState = errors.New("subscription: reservation not reserved")
	// ErrTrialUsed means a TRIALING subscribe found an earlier subscription.
	ErrTrialUsed = errors.New("subscription: trial already used")
	// ErrIdempotencyMismatch means a key was reused for a different request.
	ErrIdempotencyMismatch = errors.New("subscription: idempotency key reused")
)

// UserResolver maps Cognito (issuer, subject) to an Identity user id.
type UserResolver interface {
	Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, string, error)
}

// CommunityDecision is Community #65.
type CommunityDecision struct {
	Allowed bool
	IsOwner bool
}

// CommunityAuthz asks Community whether a user may act on a community.
type CommunityAuthz interface {
	CommunityCheck(ctx context.Context, userID, communityID uuid.UUID, need []string) (CommunityDecision, error)
}

// PlanEntitlement is one feature of a plan version.
type PlanEntitlement struct {
	FeatureKey  string
	Enabled     bool
	QuotaLimit  *int64
	QuotaPeriod *string // MONTH | DAY | CONCURRENT; nil = static limit
}

// CatalogPlan is a plan and its current version's entitlements.
type CatalogPlan struct {
	ID            uuid.UUID
	VersionID     uuid.UUID
	Code          string
	Name          string
	Scope         string // USER | COMMUNITY
	TierRank      int
	BillingPeriod string // MONTHLY | YEARLY
	PriceMinor    int64
	Currency      string
	TrialDays     *int
	Version       int64
	Entitlements  []PlanEntitlement
}

// Monthly reports the billing period.
func (p CatalogPlan) Monthly() bool { return p.BillingPeriod != "YEARLY" }

// InvoiceLine is one billed line.
type InvoiceLine struct {
	ID             uuid.UUID
	FeatureKey     *string
	Description    string
	Quantity       string
	UnitPriceMinor int64
	AmountMinor    int64
}

// Invoice is a simulated invoice.
type Invoice struct {
	ID             uuid.UUID
	SubscriptionID uuid.UUID
	SubscriberType string
	SubscriberID   uuid.UUID
	Number         string
	Status         string // DRAFT | ISSUED | PAID | VOID
	PeriodStart    time.Time
	PeriodEnd      time.Time
	SubtotalMinor  int64
	TaxMinor       int64
	TotalMinor     int64
	Currency       string
	IssuedAt       *time.Time
	DueAt          *time.Time
	PaidAt         *time.Time
	Version        int64
	Lines          []InvoiceLine
}

// SubState is a subscription with what decisions need.
type SubState struct {
	Sub           subscription.Subscription
	Plan          CatalogPlan  // plan of Sub.PlanVersionID
	ScheduledPlan *CatalogPlan // plan of Sub.ScheduledPlanVersionID
	OpenInvoice   *Invoice     // the ISSUED invoice, if any (at most one)
}

// InvoiceDraft bills a period (amounts in minor units).
type InvoiceDraft struct {
	PeriodStart time.Time
	PeriodEnd   time.Time
	Currency    string
	Lines       []InvoiceLine
}

// SnapshotAction says what happens to entitlement_snapshots.
type SnapshotAction int

const (
	SnapshotKeep SnapshotAction = iota
	// SnapshotRebuild replaces the subscriber's snapshots from the (new) plan version.
	SnapshotRebuild
	// SnapshotClear deletes them (FREE default applies).
	SnapshotClear
)

// SubChange is a decided mutation; nil/false fields leave columns unchanged.
type SubChange struct {
	Status      subscription.Status
	Cause       subscription.TransitionCause
	EventID     uuid.UUID // transition event id (idempotency)
	ActorUserID *uuid.UUID

	PeriodStart *time.Time
	PeriodEnd   *time.Time

	TrialEnd      *time.Time
	ClearTrialEnd bool

	GraceUntil *time.Time
	ClearGrace bool

	CancelAtPeriodEnd *bool
	CanceledAt        *time.Time

	PlanVersionID          *uuid.UUID
	ScheduledPlanVersionID *uuid.UUID
	ClearScheduled         bool

	NextTransitionAt    *time.Time
	ClearNextTransition bool

	IssueInvoice    *InvoiceDraft
	PayOpenInvoice  bool
	VoidOpenInvoice bool

	Snapshot          SnapshotAction
	SnapshotExpiresAt *time.Time

	Now time.Time
}

// SubscribeInput creates a subscription (#4).
type SubscribeInput struct {
	SubscriptionID uuid.UUID
	IdempotencyKey uuid.UUID // stored as the SUBSCRIBE transition's event_id
	SubscriberType string
	SubscriberID   uuid.UUID
	Plan           CatalogPlan
	ActorUserID    uuid.UUID
	Change         SubChange // status, period, trial, invoice, snapshot
}

// Transition is one audit row (#8).
type Transition struct {
	ID          uuid.UUID
	FromStatus  *string
	ToStatus    string
	Cause       string
	EffectiveAt time.Time
	ActorUserID *uuid.UUID
}

// TransitionCursor is the #8 keyset (effective_at DESC, id DESC).
type TransitionCursor struct {
	EffectiveAt time.Time
	ID          uuid.UUID
}

// InvoiceCursor is the #9 keyset (issued_at DESC, id DESC).
type InvoiceCursor struct {
	IssuedAt time.Time
	ID       uuid.UUID
}

// Snapshot is a materialized entitlement (#13 hot path).
type Snapshot struct {
	FeatureKey    string
	Allowed       bool
	HardLimit     *int64
	PolicyVersion int64
	ExpiresAt     *time.Time
}

// UsagePeriod is one metered counter (#11).
type UsagePeriod struct {
	FeatureKey  string
	PeriodStart time.Time
	PeriodEnd   time.Time
	Consumed    int64
	Reserved    int64
	HardLimit   *int64
}

// ReserveInput is #14.
type ReserveInput struct {
	ReservationID  uuid.UUID
	PeriodID       uuid.UUID // used only when the usage_periods row is created
	OperationKey   uuid.UUID
	SubscriberType string
	SubscriberID   uuid.UUID
	FeatureKey     string
	Units          int64
	HardLimit      *int64 // nil = unlimited
	PeriodStart    time.Time
	PeriodEnd      time.Time
	Lease          time.Duration
	Now            time.Time
}

// Reservation is the state of one operation key.
type Reservation struct {
	OperationKey   uuid.UUID
	State          string // RESERVED | COMMITTED | RELEASED | EXPIRED
	Units          int64
	FeatureKey     string
	SubscriberType string
	SubscriberID   uuid.UUID
	LeasedUntil    *time.Time
	Consumed       int64
	Reserved       int64
	HardLimit      *int64
	Replayed       bool // the operation key already existed
}

// SubscriptionStore is the transactional subscription store.
type SubscriptionStore interface {
	ListPlans(ctx context.Context, scope string) ([]CatalogPlan, error)
	PlanByCode(ctx context.Context, code string) (CatalogPlan, error)
	CurrentFor(ctx context.Context, subscriberType string, subscriberID uuid.UUID) (*SubState, error)
	Get(ctx context.Context, id uuid.UUID) (SubState, error)
	// HasHistory reports whether the subscriber ever had a subscription (one trial each).
	HasHistory(ctx context.Context, subscriberType string, subscriberID uuid.UUID) (bool, error)

	// Subscribe returns created=false when the idempotency key already created
	// a subscription (that subscription is returned). ErrCurrentExists when the
	// subscriber already has another current subscription.
	Subscribe(ctx context.Context, in SubscribeInput) (SubState, bool, error)
	// Mutate locks the subscription, checks expectedVersion (when non-nil),
	// calls decide with the locked state and applies the change in the same
	// transaction. decide returning subscription.ErrNoChange is a no-op.
	Mutate(ctx context.Context, id uuid.UUID, expectedVersion *int64, decide func(SubState) (SubChange, error)) (SubState, error)
	// PaymentEvent records a simulator event once per event key and lets decide
	// react to it on the locked invoice + subscription. duplicate=true means the
	// key was already processed (nothing changed).
	PaymentEvent(ctx context.Context, invoiceID, eventKey uuid.UUID, outcome string, now time.Time,
		decide func(SubState, Invoice) (SubChange, error)) (inv Invoice, st SubState, duplicate bool, err error)

	DueSubscriptionIDs(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	ListTransitions(ctx context.Context, subscriptionID uuid.UUID, after *TransitionCursor, limit int) ([]Transition, error)
	ListInvoices(ctx context.Context, subscriberType string, subscriberID uuid.UUID, after *InvoiceCursor, limit int) ([]Invoice, error)
	GetInvoice(ctx context.Context, id uuid.UUID) (Invoice, error)
}

// EntitlementStore serves #13.
type EntitlementStore interface {
	Snapshots(ctx context.Context, subscriberType string, subscriberID uuid.UUID, features []string, now time.Time) ([]Snapshot, error)
}

// UsageStore serves #11 and #14–#16.
type UsageStore interface {
	Periods(ctx context.Context, subscriberType string, subscriberID uuid.UUID, periodStart time.Time) ([]UsagePeriod, error)
	Reserve(ctx context.Context, in ReserveInput) (Reservation, error)
	Commit(ctx context.Context, operationKey uuid.UUID, unitsActual int64, eventID uuid.UUID, now time.Time) (Reservation, error)
	Release(ctx context.Context, operationKey uuid.UUID, now time.Time) (Reservation, error)
	ExpireReservations(ctx context.Context, now time.Time, limit int) (int, error)
}
