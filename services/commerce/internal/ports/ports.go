// Package ports declares what the Flares use cases need from the outside:
// the ledger store, Identity (who is calling), Broadcast Control (may this
// gift be sent now) and Cosmetics (which effect revision a gift draws).
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Sentinel errors of the adapters.
var (
	ErrNotFound    = errors.New("ports: not found")
	ErrInactive    = errors.New("ports: account not active")
	ErrUnavailable = errors.New("ports: authority unavailable")
	// ErrKeyConflict: the idempotency key was used for another request.
	ErrKeyConflict = errors.New("ports: idempotency key reused for a different request")
	// ErrInsufficient: the sender's balance does not cover the send.
	ErrInsufficient = errors.New("ports: insufficient balance")
)

// Users resolves the verified principal to an ACTIVE Identity user id.
type Users interface {
	Resolve(ctx context.Context, issuer, subject string) (uuid.UUID, error)
}

// GiftPolicy is Broadcast Control's answer for one sender.
type GiftPolicy struct {
	Live, GiftsEnabled, MayWatch bool
	Generation                   int
	HostID                       uuid.UUID
}

// Broadcasts asks Broadcast Control before a gift (ErrNotFound: unknown).
type Broadcasts interface {
	GiftPolicy(ctx context.Context, broadcast, sender uuid.UUID) (GiftPolicy, error)
}

// GiftEffect is a Cosmetics GIFT_EFFECT item at its current revision.
// Designer-made effects carry their own listing (Price, Tier set); launch
// effects are priced by Commerce's embedded catalog.
type GiftEffect struct {
	ItemID         uuid.UUID
	Slug           string
	Revision       int
	NameEN, NameVI string
	Origin         string
	Rarity         string // COMMON | RARE | EPIC | LEGENDARY (the effect's)
	Price          *int64
	Tier           *string
}

// Effects lists published gift effects (Cosmetics internal read).
type Effects interface {
	GiftEffects(ctx context.Context) ([]GiftEffect, error)
}

// GiftSeed is one catalog gift with its effect pinned.
type GiftSeed struct {
	SKU            string
	NameEN, NameVI string
	Price          int64
	Tier           string
	Rarity         string
	Sort           int
	EffectItemID   uuid.UUID
	EffectRevision int
}

// Gift is an ACTIVE gift definition.
type Gift struct {
	ID             uuid.UUID
	SKU            string
	NameEN, NameVI string
	Price          int64
	PriceRevision  int
	Tier           string
	Rarity         string
	EffectItemID   uuid.UUID
	EffectRevision int
}

// Wallet is a user's simulated balance.
type Wallet struct {
	Balance      int64
	ClaimedToday bool
}

// Receipt is one gift send as the sender sees it.
type Receipt struct {
	ID             uuid.UUID
	TransactionID  uuid.UUID
	SenderID       uuid.UUID
	RecipientID    uuid.UUID
	BroadcastID    uuid.UUID
	Generation     int
	GiftID         uuid.UUID
	SKU            string
	Quantity       int
	UnitPrice      int64
	Total          int64
	EffectItemID   uuid.UUID
	EffectRevision int
	State          string
	CreatedAt      time.Time
	// BalanceAfter is the sender's balance right after the send (0 on reads).
	BalanceAfter int64
}

// SendInput is one validated gift send.
type SendInput struct {
	Sender, Recipient, Broadcast uuid.UUID
	Generation                   int
	Gift                         Gift
	Quantity                     int
	Key                          string
	Hash                         []byte
	Now                          time.Time
}

// Grant is the outcome of a daily claim.
type Grant struct {
	Granted int64
	Balance int64
	// Already: today's grant had been claimed before.
	Already bool
}

// Mismatch is a USER account whose cache disagrees with its entries.
type Mismatch struct {
	AccountID uuid.UUID
	Cached    int64
	Entries   int64
}

// Reconciliation is the ledger health report.
type Reconciliation struct {
	Accounts   int
	Mismatches []Mismatch
	// Imbalance is the sum of every entry (must be 0).
	Imbalance int64
}

// Store is the ledger. Every money-like change is one transaction that
// writes entries, caches, the business row and the outbox together.
type Store interface {
	// SyncGifts upserts the seeds and retires every ACTIVE gift not among them.
	SyncGifts(ctx context.Context, seeds []GiftSeed) (changed int, err error)
	Gifts(ctx context.Context) ([]Gift, error)
	Gift(ctx context.Context, id uuid.UUID) (Gift, error)
	Wallet(ctx context.Context, user uuid.UUID, dailyKey string) (Wallet, error)
	ClaimDaily(ctx context.Context, user uuid.UUID, key string, amount func(balance int64) int64, now time.Time) (Grant, error)
	// ReceiptByKey returns a send made with (actor, key) and its request hash.
	ReceiptByKey(ctx context.Context, actor uuid.UUID, key string) (Receipt, []byte, error)
	// Send charges the sender and records the gift; replay=true when the same
	// key and request had already been committed.
	Send(ctx context.Context, in SendInput) (r Receipt, replay bool, err error)
	Receipts(ctx context.Context, sender uuid.UUID, before *time.Time, beforeID *uuid.UUID, limit int) ([]Receipt, error)
	// Refund posts the compensating transaction once (idempotent).
	Refund(ctx context.Context, sendID, operator uuid.UUID, now time.Time) (Receipt, error)
	Reconcile(ctx context.Context) (Reconciliation, error)
}
