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
	// ErrNoVoucher: the sender has no free send of this gift left.
	ErrNoVoucher = errors.New("ports: no free send of this gift left")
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
	// UseVoucher pays with one of the sender's free sends of this gift.
	UseVoucher bool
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
// Goal is a live's gift goal (GL-ADR-046): a Coin target, gift targets
// (which gifts, how many of each), or both. Reached when every part is.
type Goal struct {
	ID          uuid.UUID
	BroadcastID uuid.UUID
	HostID      uuid.UUID
	Title       string
	// Target in Coins; 0 = no Coin target.
	Target    int64
	StartedAt time.Time
	// Progress: coins of committed gifts to the broadcast since StartedAt.
	Progress int64
	Items    []GoalItem
}

// GoalItem is "n of this gift" within a goal; Progress counts the gift's
// committed quantity since the goal started.
type GoalItem struct {
	GiftID   uuid.UUID
	SKU      string
	Quantity int64
	Progress int64
}

// Reached: every part of the goal is met.
func (g Goal) Reached() bool {
	if g.Target > 0 && g.Progress < g.Target {
		return false
	}
	for _, it := range g.Items {
		if it.Progress < it.Quantity {
			return false
		}
	}
	return g.Target > 0 || len(g.Items) > 0
}

// ErrGoalGift: a goal names a gift that is not offered.
var ErrGoalGift = errors.New("ports: goal gift not offered")

// Supporter is one sender's total on a broadcast, or a user's total in a leaderboard window.
type Supporter struct {
	UserID uuid.UUID
	Coins  int64
	Gifts  int64
}

// Engagement is goals, top supporters and leaderboards (all from gift_sends).
type Engagement interface {
	// SetGoal ends the broadcast's active goal (if any) and starts g, with an outbox event.
	SetGoal(ctx context.Context, g Goal, now time.Time) (Goal, error)
	// EndGoal ends the active goal; false when there was none.
	EndGoal(ctx context.Context, broadcast uuid.UUID, now time.Time) (bool, error)
	// ActiveGoal returns the active goal with its progress (ErrNotFound: none).
	ActiveGoal(ctx context.Context, broadcast uuid.UUID) (Goal, error)
	// Supporters ranks a broadcast's senders by coins (committed gifts).
	Supporters(ctx context.Context, broadcast uuid.UUID, limit int) ([]Supporter, error)
	// Leaderboard ranks recipients (side RECEIVED) or senders (SENT) in [from, to).
	Leaderboard(ctx context.Context, side string, from, to time.Time, limit int) ([]Supporter, error)
	// CloseWindow records the top 3 of a finished window once and pays their
	// rewards, in one transaction (false: it was already closed).
	CloseWindow(ctx context.Context, w ClosedWindow, rewards [3]int64, now time.Time) (bool, error)
	// Hall returns the winners of the latest closed windows (newest first).
	Hall(ctx context.Context, period, side string, windows int) ([]Winner, error)
	// Titles returns the recent wins of these people (newest first, ≤ 3 each).
	Titles(ctx context.Context, users []uuid.UUID) ([]Winner, error)
}

// ClosedWindow is one period window and side that has ended.
type ClosedWindow struct {
	Period string // day | week | month
	Side   string // RECEIVED | SENT
	From   time.Time
	To     time.Time
}

// Winner is a top-3 place of a closed window and the reward paid for it.
type Winner struct {
	Period      string
	Side        string
	WindowStart time.Time
	Rank        int
	UserID      uuid.UUID
	Coins       int64
	Gifts       int64
	RewardCoins int64
}

// Board is the leaderboard read model (Redis sorted sets). Postgres stays the
// source of truth: a board is rebuilt from it when missing or invalidated.
type Board interface {
	// Fresh reports whether the board exists and was not invalidated.
	Fresh(ctx context.Context, key string) (bool, error)
	// Replace swaps in a whole board atomically and marks it fresh for ttl.
	Replace(ctx context.Context, key string, rows []Supporter, ttl time.Duration) error
	// Top returns the first n (rank order) and ok false when the board is missing.
	Top(ctx context.Context, key string, n int) ([]Supporter, bool, error)
	// Rank is the 1-based place of user and its row (0 when not on the board).
	Rank(ctx context.Context, key string, user uuid.UUID) (int64, Supporter, error)
	// Ranks returns the 1-based place of each user (0 when absent).
	Ranks(ctx context.Context, key string, users []uuid.UUID) (map[uuid.UUID]int64, error)
	// Invalidate marks boards stale; their data is served until rebuilt.
	Invalidate(ctx context.Context, keys ...string) error
	// Lock lets one process rebuild a board at a time (false: someone else is).
	Lock(ctx context.Context, key string, ttl time.Duration) (bool, error)
}

type Store interface {
	PackStore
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

	// Coin top-ups (GL-ADR-043).
	TopupOffer(ctx context.Context, user uuid.UUID) (TopupOffer, error)
	// CreateTopup records a PENDING order once per (user, key); replay=true
	// returns the existing order (ErrKeyConflict when the request differs).
	CreateTopup(ctx context.Context, in TopupInput) (o TopupOrder, replay bool, err error)
	// AttachIntent links a PENDING order to its payment intent (and link).
	AttachIntent(ctx context.Context, order uuid.UUID, it PaymentIntent) error
	// SettleTopup credits a PENDING order once (PAID orders are returned as they are).
	SettleTopup(ctx context.Context, order uuid.UUID, now time.Time) (TopupOrder, error)
	CloseTopup(ctx context.Context, order uuid.UUID, state string) (TopupOrder, error)
	TopupOrder(ctx context.Context, user, order uuid.UUID) (TopupOrder, error)
	// TopupOrderByID reads any order (sagas, callbacks).
	TopupOrderByID(ctx context.Context, order uuid.UUID) (TopupOrder, error)
	// RefundedTopup marks an unpaid (PENDING or closed) order REFUNDED once its
	// money went back; a PAID order is never touched.
	RefundedTopup(ctx context.Context, order uuid.UUID, reason string) (TopupOrder, error)
	// OrphanTopups lists PENDING orders created before cutoff that have no
	// saga (the request died between the order and the saga).
	OrphanTopups(ctx context.Context, cutoff time.Time, limit int) ([]TopupOrder, error)
	Vouchers(ctx context.Context, user uuid.UUID) ([]Voucher, error)
}

// TopupOffer is what the top-up screen shows a user.
type TopupOffer struct {
	FirstBonusPercent int
	// First: the user has no paid top-up yet (the bonus applies).
	First bool
	// WelcomeGift is the gift granted once with the first top-up (nil: none).
	WelcomeGift *Gift
}

// TopupInput is one validated top-up request.
type TopupInput struct {
	User                 uuid.UUID
	Package              string
	Coins, AmountVND     int64
	Method               string
	Key                  string
	Hash                 []byte
	CardBrand, CardLast4 string
	Now                  time.Time
}

// TopupOrder is a top-up as its buyer sees it.
type TopupOrder struct {
	ID                   uuid.UUID
	UserID               uuid.UUID
	Package              string
	Coins, BonusCoins    int64
	AmountVND            int64
	Method, State        string
	CardBrand, CardLast4 string
	ProviderOrderCode    *int64
	CheckoutURL          string
	PaymentIntentID      *uuid.UUID
	RefundReason         string
	FirstTopup           bool
	// WelcomeGiftSKU is set when this order granted the welcome gift.
	WelcomeGiftSKU string
	PaidAt         *time.Time
	CreatedAt      time.Time
	// Balance is the buyer's balance after settling (0 on plain reads).
	Balance int64
}

// Voucher is a number of free sends of one gift.
type Voucher struct {
	GiftSKU  string
	UsesLeft int
}

// CardDetails is the card form, passed through to the Payment Service and
// never stored here.
type CardDetails struct {
	Number, CVC, Name, Expiry string
}

// PaymentRequest asks the Payment Service to collect a top-up order.
type PaymentRequest struct {
	OrderID     uuid.UUID
	Payer       uuid.UUID
	AmountVND   int64
	Method      string // CARD | PAYOS
	Description string
	Purpose     string // TOPUP
	ReturnURL   string
	Card        *CardDetails
}

// PaymentIntent is the Payment Service's view of one payment.
type PaymentIntent struct {
	ID          uuid.UUID
	State       string // PENDING, SUCCEEDED, FAILED, CANCELLED, EXPIRED, REFUNDED
	CheckoutURL string
	ProviderRef *int64
	CardBrand   string
	CardLast4   string
	FailureCode string
	ExpiresAt   *time.Time
	// Late: the provider confirmed the payment after the intent was closed
	// (GL-ADR-058); the order is closed, so its money is refunded.
	Late bool
	// RefundState is the intent's refund (PENDING, SUCCEEDED, FAILED; "" none).
	RefundState string
}

// Payments is the Payment Service (GL-ADR-053).
type Payments interface {
	CreateIntent(ctx context.Context, r PaymentRequest) (PaymentIntent, error)
	GetIntent(ctx context.Context, id uuid.UUID, refresh bool) (PaymentIntent, error)
	CancelIntent(ctx context.Context, id uuid.UUID) (PaymentIntent, error)
	// RefundIntent asks for the money back, idempotent on key (one live
	// refund per intent); the intent comes back with its refund state.
	RefundIntent(ctx context.Context, id uuid.UUID, key, reason string) (PaymentIntent, error)
	// FindIntent is the intent of one of our orders (ErrNotFound: none).
	FindIntent(ctx context.Context, orderID uuid.UUID) (PaymentIntent, error)
}

// ErrConflict: the Payment Service refused the request (bad input or an
// owner_ref already used for another payment).
var ErrConflict = errors.New("ports: payment conflict")

// ErrPayOSOff: the Payment Service does not offer PayOS.
var ErrPayOSOff = errors.New("ports: PayOS is not configured")
