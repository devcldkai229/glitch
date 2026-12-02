package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Pack orders (GL-ADR-057): a cosmetic pack bought with Coins.
const (
	PackPending   = "PENDING"
	PackPaid      = "PAID"
	PackCompleted = "COMPLETED"
	PackRefunded  = "REFUNDED"
	PackFailed    = "FAILED"
)

// PackOrder is one purchase.
type PackOrder struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Pack        string
	PriceCoins  int64
	State       string
	FailureCode string
	CompletedAt *time.Time
	CreatedAt   time.Time
	Version     int64
	// Balance is the buyer's balance after the purchase (set by the use case).
	Balance int64
}

// PackOffer is a pack as Cosmetics sells it.
type PackOffer struct {
	Slug         string
	Status       string
	PriceCoins   int64
	Items, Owned int
}

// Packs is the Cosmetics side of a purchase.
type Packs interface {
	// Offer returns the pack's price and how much of it the user owns; ErrNotFound when unknown.
	Offer(ctx context.Context, slug string, user uuid.UUID) (PackOffer, error)
	// Grant gives the user the pack's items for order, idempotently;
	// ErrNotForSale when Cosmetics refuses (retired / unpriced), ErrNotFound when unknown.
	Grant(ctx context.Context, slug string, user, order uuid.UUID) error
	// Revoke undoes an order's grants (saga compensation, GL-ADR-058),
	// idempotently; nothing to revoke is not an error.
	Revoke(ctx context.Context, user, order uuid.UUID, reason string) error
}

// ErrNotForSale: Cosmetics does not sell this pack (any more).
var ErrNotForSale = errors.New("ports: pack not for sale")

// PackStore persists pack orders and their ledger legs.
type PackStore interface {
	// CreatePackOrder inserts a PENDING order once per (user, key); replay=true
	// returns the existing one (ErrKeyConflict when the key named another pack).
	CreatePackOrder(ctx context.Context, o PackOrder, key string) (out PackOrder, replay bool, err error)
	PackOrder(ctx context.Context, user, id uuid.UUID) (PackOrder, error)
	// DebitPack moves the price from the buyer to the sales account
	// (PENDING → PAID); a short balance leaves the order FAILED with
	// INSUFFICIENT_COINS. Idempotent.
	DebitPack(ctx context.Context, id uuid.UUID, now time.Time) (PackOrder, error)
	// RefundPack reverses a PAID order's debit (→ REFUNDED). Idempotent.
	RefundPack(ctx context.Context, id uuid.UUID, now time.Time) (PackOrder, error)
	// CompletePack moves a PAID order to COMPLETED.
	CompletePack(ctx context.Context, id uuid.UUID, now time.Time) error
	// FailPack closes a PENDING order FAILED with a code.
	FailPack(ctx context.Context, id uuid.UUID, code string, now time.Time) error
}
