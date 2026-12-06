// Package ports are the Payment Service's boundaries (GL-ADR-053, 058).
package ports

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("ports: not found")
	ErrConflict = errors.New("ports: conflict")
	// ErrManualRefund: the provider has no refund API (real PayOS); an
	// operator returns the money by bank transfer and records it.
	ErrManualRefund = errors.New("ports: refund needs a manual bank transfer")
	ErrUnavailable  = errors.New("ports: unavailable")
	// ErrUnknownOutcome: the provider did not answer a call that changes
	// state (create a link): it may or may not have happened.
	ErrUnknownOutcome = errors.New("ports: provider outcome unknown")
	// ErrLinkNotFound: the provider has no link with this order code.
	ErrLinkNotFound = errors.New("ports: provider has no such link")
)

// Intent is one payment attempt for an owner's business record.
type Intent struct {
	ID              uuid.UUID
	Owner           string // owning service (commerce, subscription)
	OwnerRef        string // its record id (top-up order id); unique per owner
	Payer           uuid.UUID
	AmountMinor     int64
	Currency        string
	Method          string
	Description     string
	Purpose         string
	State           string
	ProviderRef     *int64 // PayOS order code
	CheckoutURL     string
	LinkState       string
	CardBrand       string
	CardLast4       string
	PaymentMethodID *uuid.UUID // a saved card that was charged
	FailureCode     string
	LateSuccess     bool
	ExpiresAt       *time.Time
	NextReconcileAt *time.Time
	ReconcileTries  int
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int64
	Refund          *Refund // the live (or last) refund, when read with it
}

// Refund is the return of a SUCCEEDED intent's money.
type Refund struct {
	ID          uuid.UUID
	IntentID    uuid.UUID
	AmountMinor int64
	Reason      string
	RequestedBy string
	Key         string
	State       string
	Attempts    int
	FailureCode string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Move is one guarded state change and why it happened.
type Move struct {
	From, To string
	Failure  string
	Source   string
	Reason   string
	// Reconcile: the next reconciliation time after the move (nil clears it:
	// the provider agrees with the new state).
	Reconcile *time.Time
}

// ProviderEvent is a verified webhook in the inbox.
type ProviderEvent struct {
	ID          uuid.UUID
	Provider    string
	EventID     string
	OrderCode   int64
	Paid        bool
	AmountMinor int64
	Payload     json.RawMessage
	Attempts    int
}

// Intents persists intents; every state change writes its outbox events and
// its transition row in the same transaction.
type Intents interface {
	// Create inserts an intent; an existing (owner, owner_ref) is returned
	// with created=false (idempotent create).
	Create(ctx context.Context, in Intent, now time.Time) (Intent, bool, error)
	Get(ctx context.Context, id uuid.UUID) (Intent, error)
	ByOwnerRef(ctx context.Context, owner, ownerRef string) (Intent, error)
	ByOrderCode(ctx context.Context, code int64) (Intent, error)
	// AttachLink stores the provider's link of a PENDING intent.
	AttachLink(ctx context.Context, id uuid.UUID, ref int64, url string, nextReconcile time.Time, now time.Time) (Intent, error)
	// MarkLinkUnknown records a link create that timed out (ref is the
	// order code that was sent).
	MarkLinkUnknown(ctx context.Context, id uuid.UUID, ref int64, nextReconcile time.Time, now time.Time) (Intent, error)
	// Transition changes state m.From → m.To (guarded) with its events and
	// history; moved=false when the intent was no longer in m.From.
	Transition(ctx context.Context, id uuid.UUID, m Move, now time.Time) (Intent, bool, error)
	// Reschedule sets the next reconciliation (provider unreachable or not
	// decided yet); tries counts failed provider calls (0 resets).
	Reschedule(ctx context.Context, id uuid.UUID, next *time.Time, failedCall bool, now time.Time) error
	// DueReconcile lists intents whose reconciliation is due.
	DueReconcile(ctx context.Context, now time.Time, limit int) ([]Intent, error)

	// RequestRefund records a refund once per (intent, key); a live refund
	// of the intent is returned for any other key (created=false).
	RequestRefund(ctx context.Context, r Refund, now time.Time) (Refund, bool, error)
	LiveRefund(ctx context.Context, intent uuid.UUID) (*Refund, error)
	DueRefunds(ctx context.Context, now time.Time, limit int) ([]Refund, error)
	// SettleRefund marks a PENDING refund SUCCEEDED and its intent REFUNDED
	// (one transaction, with the event).
	SettleRefund(ctx context.Context, id uuid.UUID, providerRef string, now time.Time) (Intent, error)
	// RefundAttemptFailed counts a failed provider call; at max attempts the
	// refund is FAILED and payment.refund_failed is written.
	RefundAttemptFailed(ctx context.Context, id uuid.UUID, code string, max int, now time.Time) (Refund, error)
	// RetryRefund puts a FAILED refund back to PENDING (operator).
	RetryRefund(ctx context.Context, id uuid.UUID, operator string, now time.Time) (Refund, error)
	// SettleRefundManually records a bank transfer an operator made for a
	// PENDING or FAILED refund: refund SUCCEEDED, intent REFUNDED, one event.
	SettleRefundManually(ctx context.Context, id uuid.UUID, operator, bankRef string, now time.Time) (Intent, error)

	// SaveProviderEvent stores a verified webhook once; dup=true when the
	// provider sent it before.
	SaveProviderEvent(ctx context.Context, e ProviderEvent, now time.Time) (dup bool, err error)
	DueProviderEvents(ctx context.Context, now time.Time, limit int) ([]ProviderEvent, error)
	FinishProviderEvent(ctx context.Context, id uuid.UUID, outcome string, now time.Time) error
	RetryProviderEvent(ctx context.Context, id uuid.UUID, now time.Time) error
}

// PaymentMethod is a saved card (never the number or the CVC; GL-ADR-059).
type PaymentMethod struct {
	ID             uuid.UUID
	HolderType     string // USER | COMMUNITY
	HolderID       uuid.UUID
	Brand          string
	Last4          string
	ExpMonth       int
	ExpYear        int
	Holder         string
	Fingerprint    []byte
	ChargeBehavior string
	IsDefault      bool
	CreatedAt      time.Time
}

// Vault persists saved cards.
type Vault interface {
	// AddMethod saves a card; the same card already saved for the holder is
	// returned with created=false (an idempotent re-add).
	AddMethod(ctx context.Context, m PaymentMethod) (PaymentMethod, bool, error)
	ListMethods(ctx context.Context, holderType string, holderID uuid.UUID) ([]PaymentMethod, error)
	// GetMethod loads an ACTIVE card (ErrNotFound otherwise).
	GetMethod(ctx context.Context, id uuid.UUID) (PaymentMethod, error)
	RemoveMethod(ctx context.Context, id uuid.UUID, now time.Time) error
	SetDefaultMethod(ctx context.Context, id uuid.UUID, now time.Time) error
	// EraseHolder removes every card of a holder (account erasure).
	EraseHolder(ctx context.Context, holderType string, holderID uuid.UUID, now time.Time) (int64, error)
}

// PaymentLinks is a hosted-checkout provider (PayOS).
type PaymentLinks interface {
	// CreateLink returns ErrUnknownOutcome when the call timed out (the link
	// may exist) and ErrUnavailable when it surely failed.
	CreateLink(ctx context.Context, orderCode, amount int64, description, returnURL, cancelURL string, expires time.Time) (string, error)
	// LinkStatus is PENDING, PAID, CANCELLED or EXPIRED; ErrLinkNotFound
	// when the provider never created it.
	LinkStatus(ctx context.Context, orderCode int64) (string, error)
	// CancelLink stops a PENDING link (idempotent).
	CancelLink(ctx context.Context, orderCode int64, reason string) error
}

// Refunder returns money through a provider (simulated locally: the card
// network and the PayOS mock; PayOS has no public refund API).
type Refunder interface {
	Refund(ctx context.Context, method string, orderCode *int64, refundID uuid.UUID, amount int64) (providerRef string, err error)
}

// Metrics is what the use cases report (adapters implement it; nil-safe).
type Metrics interface {
	Transition(owner, from, to, source string)
	Refund(reason, outcome string)
	ProviderEvent(outcome string)
}
