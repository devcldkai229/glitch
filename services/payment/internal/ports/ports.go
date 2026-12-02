// Package ports are the Payment Service's boundaries (GL-ADR-053).
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound    = errors.New("ports: not found")
	ErrConflict    = errors.New("ports: conflict")
	ErrUnavailable = errors.New("ports: unavailable")
)

// Intent is one payment attempt for an owner's business record.
type Intent struct {
	ID          uuid.UUID
	Owner       string // owning service (commerce, subscription)
	OwnerRef    string // its record id (top-up order id); unique per owner
	Payer       uuid.UUID
	AmountMinor int64
	Currency    string
	Method      string
	Description string
	State       string
	ProviderRef *int64 // PayOS order code
	CheckoutURL string
	CardBrand   string
	CardLast4   string
	FailureCode string
	ExpiresAt   *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Version     int64
}

// Intents persists intents; every state change writes its outbox event in
// the same transaction.
type Intents interface {
	// Create inserts an intent; an existing (owner, owner_ref) is returned
	// with created=false (idempotent create).
	Create(ctx context.Context, in Intent, now time.Time) (Intent, bool, error)
	Get(ctx context.Context, id uuid.UUID) (Intent, error)
	// AttachLink stores the provider's link of a PENDING intent.
	AttachLink(ctx context.Context, id uuid.UUID, ref int64, url string, now time.Time) (Intent, error)
	// Move changes state from → to (guarded) with its event; false when the
	// intent was no longer in from.
	Move(ctx context.Context, id uuid.UUID, from, to, failure string, now time.Time) (Intent, bool, error)
	// DuePending lists PENDING intents past their expiry.
	DuePending(ctx context.Context, now time.Time, limit int) ([]Intent, error)
}

// PaymentLinks is a hosted-checkout provider (PayOS).
type PaymentLinks interface {
	CreateLink(ctx context.Context, orderCode, amount int64, description, returnURL, cancelURL string, expires time.Time) (string, error)
	// LinkStatus is PENDING, PAID, CANCELLED or EXPIRED.
	LinkStatus(ctx context.Context, orderCode int64) (string, error)
}
