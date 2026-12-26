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

// UserResolver maps the token (issuer, subject) to an Identity user id.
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

// ---- Payments (GL-ADR-028, collected by the Payment Service: GL-ADR-059) ----

// PaymentMethod is a saved card in the Payment Service's vault (never the
// number or the CVC). Subscriber* name its holder.
type PaymentMethod struct {
	ID             uuid.UUID
	SubscriberType string
	SubscriberID   uuid.UUID
	Brand          string
	Last4          string
	ExpMonth       int
	ExpYear        int
	Holder         string
	IsDefault      bool
	CreatedAt      time.Time
}

// CardForm is the card form, passed through to the Payment Service once
// and never stored or logged here.
type CardForm struct {
	Number   string
	ExpMonth int
	ExpYear  int
	CVC      string
	Holder   string
}

// CardFieldError: the Payment Service refused a card form field.
type CardFieldError struct{ Field string }

func (e CardFieldError) Error() string { return "subscription: invalid card " + e.Field }

// PaymentIntent is the Payment Service's view of one payment.
type PaymentIntent struct {
	ID          uuid.UUID
	State       string // PENDING, SUCCEEDED, FAILED, CANCELLED, EXPIRED, REFUNDED
	CheckoutURL string
	FailureCode string
	CardBrand   string
	CardLast4   string
	ExpiresAt   *time.Time
	// Late: confirmed after the intent was closed (the attempt is refunded).
	Late bool
	// RefundState is the intent's refund (PENDING, SUCCEEDED, FAILED; "" none).
	RefundState string
}

// IntentRequest asks the Payment Service to collect one attempt.
type IntentRequest struct {
	AttemptID       uuid.UUID // owner_ref
	Payer           uuid.UUID
	AmountMinor     int64
	Method          string // CARD | PAYOS
	Description     string
	ReturnURL       string
	PaymentMethodID *uuid.UUID
	HolderType      string
	HolderID        uuid.UUID
}

// ErrPaymentConflict: the Payment Service refused the request (bad input,
// an owner_ref used for another payment, or a refund of an unpaid intent).
var ErrPaymentConflict = errors.New("subscription: payment conflict")

// ErrPaymentUnavailable: the Payment Service did not answer (retry).
var ErrPaymentUnavailable = errors.New("subscription: payment service unavailable")

// Payments is the Payment Service (GL-ADR-053, 059): intents and the vault.
type Payments interface {
	CreateIntent(ctx context.Context, r IntentRequest) (PaymentIntent, error)
	GetIntent(ctx context.Context, id uuid.UUID, refresh bool) (PaymentIntent, error)
	CancelIntent(ctx context.Context, id uuid.UUID) (PaymentIntent, error)
	RefundIntent(ctx context.Context, id uuid.UUID, idemKey, reason string) (PaymentIntent, error)
	// FindIntent is the intent of one of our attempts (ErrNotFound: none).
	FindIntent(ctx context.Context, attemptID uuid.UUID) (PaymentIntent, error)

	ListMethods(ctx context.Context, subscriberType string, subscriberID uuid.UUID) ([]PaymentMethod, error)
	// AddMethod saves a card; the same card again returns the saved one.
	AddMethod(ctx context.Context, subscriberType string, subscriberID uuid.UUID, c CardForm) (PaymentMethod, error)
	GetMethod(ctx context.Context, id uuid.UUID) (PaymentMethod, error)
	RemoveMethod(ctx context.Context, id uuid.UUID) error
	SetDefaultMethod(ctx context.Context, id uuid.UUID) error
	EraseHolder(ctx context.Context, subscriberType string, subscriberID uuid.UUID) error
}

// PaymentAttempt is one try to pay an invoice (the order of its intent).
type PaymentAttempt struct {
	ID              uuid.UUID
	InvoiceID       uuid.UUID
	Provider        string // PAYOS | CARD
	OrderCode       int64
	PaymentMethodID *uuid.UUID
	PaymentIntentID *uuid.UUID
	AmountMinor     int64
	Currency        string
	Status          string // PENDING | SUCCEEDED | FAILED | EXPIRED | CANCELLED | REFUNDED
	CheckoutURL     string
	QRCode          string
	FailureCode     string
	RefundReason    string
	IdempotencyKey  uuid.UUID
	ActorUserID     *uuid.UUID
	ExpiresAt       *time.Time
	SettledAt       *time.Time
	CreatedAt       time.Time
}

// AutoCharge is an open invoice to charge on the subscriber's default card;
// CardAttempts numbers the next renewal attempt (its idempotency key).
type AutoCharge struct {
	InvoiceID      uuid.UUID
	SubscriberType string
	SubscriberID   uuid.UUID
	CardAttempts   int
}

// PaymentStore persists payment attempts.
type PaymentStore interface {
	// CreateAttempt is idempotent on (invoice, key): created=false returns the earlier attempt.
	CreateAttempt(ctx context.Context, a PaymentAttempt) (PaymentAttempt, bool, error)
	GetAttempt(ctx context.Context, id uuid.UUID) (PaymentAttempt, error)
	// FindAttempt is the idempotent replay lookup (uq_payment_attempts_idempotency).
	FindAttempt(ctx context.Context, invoiceID, idempotencyKey uuid.UUID) (PaymentAttempt, error)
	// OpenLink returns an unexpired PENDING PayOS attempt of the invoice, if any.
	OpenLink(ctx context.Context, invoiceID uuid.UUID, now time.Time) (*PaymentAttempt, error)
	// SetAttemptIntent links a PENDING attempt to its intent (and checkout link).
	SetAttemptIntent(ctx context.Context, id uuid.UUID, it PaymentIntent, now time.Time) error
	// SettleAttempt moves a PENDING attempt to status; changed=false if it was already settled.
	SettleAttempt(ctx context.Context, id uuid.UUID, status, failureCode string, now time.Time) (bool, error)
	// ApplyAttempt applies a collected attempt to its invoice in one
	// transaction (subscription and invoice locked, event recorded once,
	// attempt SUCCEEDED). applied=false when the invoice is no longer open:
	// nothing changes and the money must go back.
	ApplyAttempt(ctx context.Context, a PaymentAttempt, now time.Time, decide func(SubState, Invoice) (SubChange, error)) (applied bool, err error)
	// RefundedAttempt marks an attempt whose money went back (never a SUCCEEDED one).
	RefundedAttempt(ctx context.Context, id uuid.UUID, reason string, now time.Time) error
	DueAutoCharges(ctx context.Context, now time.Time, limit int) ([]AutoCharge, error)
	// OrphanAttempts lists PENDING attempts created before cutoff without a saga.
	OrphanAttempts(ctx context.Context, cutoff time.Time, limit int) ([]PaymentAttempt, error)
}
