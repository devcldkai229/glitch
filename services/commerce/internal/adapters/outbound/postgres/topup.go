package postgres

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/devcldkai229/glitch/services/commerce/internal/domain/coins"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// TopupSource is the platform account bought Coins come from (migration 00004).
var TopupSource = uuid.MustParse("01a2f000-0000-7000-8000-000000000003")

const orderCols = `o.id, o.user_id, o.package_code, o.coins, o.bonus_coins, o.amount_vnd, o.method, o.state,
	coalesce(o.card_brand, ''), coalesce(o.card_last4, ''), o.provider_order_code, coalesce(o.checkout_url, ''), o.first_topup,
	coalesce((SELECT v.gift_sku FROM commerce.gift_vouchers v WHERE v.source_order_id = o.id), ''), o.paid_at, o.created_at,
	o.payment_intent_id, coalesce(o.refund_reason, '')`

func scanOrder(row pgx.Row) (ports.TopupOrder, error) {
	var o ports.TopupOrder
	err := row.Scan(&o.ID, &o.UserID, &o.Package, &o.Coins, &o.BonusCoins, &o.AmountVND, &o.Method, &o.State,
		&o.CardBrand, &o.CardLast4, &o.ProviderOrderCode, &o.CheckoutURL, &o.FirstTopup, &o.WelcomeGiftSKU, &o.PaidAt, &o.CreatedAt,
		&o.PaymentIntentID, &o.RefundReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ports.ErrNotFound
	}
	return o, err
}

// TopupOffer reads the first top-up offer and whether it still applies to user.
func (s *Store) TopupOffer(ctx context.Context, user uuid.UUID) (ports.TopupOffer, error) {
	var off ports.TopupOffer
	var sku *string
	if err := s.Pool.QueryRow(ctx, `
		SELECT f.first_bonus_percent, f.welcome_gift_sku,
		       NOT EXISTS (SELECT 1 FROM commerce.topup_orders o WHERE o.user_id = $1 AND o.state = 'PAID')
		FROM commerce.topup_offer f WHERE f.id = 1`, user).Scan(&off.FirstBonusPercent, &sku, &off.First); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return off, nil
		}
		return off, err
	}
	if sku != nil {
		g, err := scanGift(s.Pool.QueryRow(ctx, `SELECT `+giftCols+` FROM commerce.gift_definitions WHERE sku = $1 AND state = 'ACTIVE'`, *sku))
		switch {
		case err == nil:
			off.WelcomeGift = &g
		case !errors.Is(err, pgx.ErrNoRows):
			return off, err
		}
	}
	return off, nil
}

// CreateTopup records a PENDING order (UNIQUE (user, key) decides replays).
func (s *Store) CreateTopup(ctx context.Context, in ports.TopupInput) (ports.TopupOrder, bool, error) {
	id := newID()
	var brand, last4 *string
	if in.CardLast4 != "" {
		brand, last4 = &in.CardBrand, &in.CardLast4
	}
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO commerce.topup_orders (id, user_id, package_code, coins, amount_vnd, method, idempotency_key, request_hash,
		       card_brand, card_last4, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
		ON CONFLICT (user_id, idempotency_key) DO NOTHING`,
		id, in.User, in.Package, in.Coins, in.AmountVND, in.Method, in.Key, in.Hash, brand, last4, in.Now)
	if err != nil {
		return ports.TopupOrder{}, false, err
	}
	if tag.RowsAffected() == 1 {
		o, err := s.TopupOrder(ctx, in.User, id)
		return o, false, err
	}
	var prevID uuid.UUID
	var hash []byte
	if err := s.Pool.QueryRow(ctx, `SELECT id, request_hash FROM commerce.topup_orders WHERE user_id = $1 AND idempotency_key = $2`,
		in.User, in.Key).Scan(&prevID, &hash); err != nil {
		return ports.TopupOrder{}, false, err
	}
	if !bytes.Equal(hash, in.Hash) {
		return ports.TopupOrder{}, false, ports.ErrKeyConflict
	}
	o, err := s.TopupOrder(ctx, in.User, prevID)
	return o, true, err
}

// AttachIntent links a PENDING order to its payment intent (idempotent:
// the same intent again changes nothing).
func (s *Store) AttachIntent(ctx context.Context, order uuid.UUID, it ports.PaymentIntent) error {
	_, err := s.Pool.Exec(ctx, `UPDATE commerce.topup_orders SET payment_intent_id = $2, provider_order_code = $3,
			checkout_url = NULLIF($4, ''), card_brand = COALESCE(NULLIF($5, ''), card_brand), card_last4 = COALESCE(NULLIF($6, ''), card_last4),
			updated_at = now(), version = version + 1
		WHERE id = $1 AND state = 'PENDING' AND payment_intent_id IS DISTINCT FROM $2`,
		order, it.ID, it.ProviderRef, it.CheckoutURL, it.CardBrand, it.CardLast4)
	return err
}

// SettleTopup credits a PENDING order in one transaction: TOP_UP entries
// (bought Coins from TOPUP_SOURCE, the first top-up bonus from GRANT_SOURCE),
// the wallet cache, the welcome-gift voucher and the outbox. The first paid
// order of a user is decided under the user's account lock.
func (s *Store) SettleTopup(ctx context.Context, order uuid.UUID, now time.Time) (ports.TopupOrder, error) {
	var out ports.TopupOrder
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		o, err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderCols+` FROM commerce.topup_orders o WHERE o.id = $1 FOR UPDATE`, order))
		if err != nil {
			return err
		}
		if o.State != coins.StatePending {
			out = o
			return nil
		}
		acct, err := account(ctx, tx, o.UserID)
		if err != nil {
			return err
		}
		if _, err := lockBalance(ctx, tx, acct); err != nil {
			return err
		}
		var percent int
		var giftSKU *string
		var first bool
		if err := tx.QueryRow(ctx, `
			SELECT f.first_bonus_percent, f.welcome_gift_sku,
			       NOT EXISTS (SELECT 1 FROM commerce.topup_orders p WHERE p.user_id = $1 AND p.state = 'PAID')
			FROM commerce.topup_offer f WHERE f.id = 1`, o.UserID).Scan(&percent, &giftSKU, &first); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		bonus := int64(0)
		if first {
			bonus = coins.Bonus(o.Coins, percent)
		}
		txID := newID()
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key,
			request_hash, created_at) VALUES ($1, 'TOP_UP', $2, $3, $4, $5, $6)`,
			txID, o.ID, o.UserID, "topup:"+o.ID.String(), coins.RequestHash(o.Package, o.Method), now); err != nil {
			return err
		}
		legs := []leg{{TopupSource, -o.Coins}, {acct, o.Coins}}
		if bonus > 0 {
			legs = append(legs, leg{flares.GrantSource, -bonus}, leg{acct, bonus})
		}
		if err := post(ctx, tx, txID, now, legs...); err != nil {
			return err
		}
		bal, err := moveCache(ctx, tx, acct, o.Coins+bonus)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.topup_orders SET state = 'PAID', bonus_coins = $2, first_topup = $3,
			ledger_transaction_id = $4, paid_at = $5, updated_at = $5, version = version + 1 WHERE id = $1`,
			o.ID, bonus, first, txID, now); err != nil {
			return err
		}
		gift := ""
		if first && giftSKU != nil && *giftSKU != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO commerce.gift_vouchers (id, user_id, gift_sku, uses_left, source_order_id, created_at, updated_at)
				VALUES ($1, $2, $3, 1, $4, $5, $5)`, newID(), o.UserID, *giftSKU, o.ID, now); err != nil {
				return err
			}
			gift = *giftSKU
		}
		o.State, o.BonusCoins, o.FirstTopup, o.WelcomeGiftSKU, o.PaidAt, o.Balance = coins.StatePaid, bonus, first, gift, &now, bal
		out = o
		return outbox(ctx, tx, "topup_order", o.ID, "coin.topped_up", now, map[string]any{
			"order_id": o.ID, "user_id": o.UserID, "coins": o.Coins, "bonus_coins": bonus, "method": o.Method, "paid_at": now})
	})
	if err == nil && out.Balance == 0 && out.State == coins.StatePaid {
		w, werr := s.Wallet(ctx, out.UserID, "")
		out.Balance = w.Balance
		err = werr
	}
	return out, err
}

// CloseTopup marks a PENDING order CANCELLED or EXPIRED (no ledger change).
func (s *Store) CloseTopup(ctx context.Context, order uuid.UUID, state string) (ports.TopupOrder, error) {
	if _, err := s.Pool.Exec(ctx, `UPDATE commerce.topup_orders SET state = $2, updated_at = now(), version = version + 1
		WHERE id = $1 AND state = 'PENDING'`, order, state); err != nil {
		return ports.TopupOrder{}, err
	}
	return scanOrder(s.Pool.QueryRow(ctx, `SELECT `+orderCols+` FROM commerce.topup_orders o WHERE o.id = $1`, order))
}

// TopupOrderByID reads any order (sagas, callbacks).
func (s *Store) TopupOrderByID(ctx context.Context, order uuid.UUID) (ports.TopupOrder, error) {
	return scanOrder(s.Pool.QueryRow(ctx, `SELECT `+orderCols+` FROM commerce.topup_orders o WHERE o.id = $1`, order))
}

// RefundedTopup marks an unpaid order REFUNDED (guarded: PAID never changes).
func (s *Store) RefundedTopup(ctx context.Context, order uuid.UUID, reason string) (ports.TopupOrder, error) {
	if _, err := s.Pool.Exec(ctx, `UPDATE commerce.topup_orders SET state = 'REFUNDED', refund_reason = $2, updated_at = now(), version = version + 1
		WHERE id = $1 AND state IN ('PENDING', 'CANCELLED', 'EXPIRED', 'FAILED')`, order, reason); err != nil {
		return ports.TopupOrder{}, err
	}
	return s.TopupOrderByID(ctx, order)
}

// OrphanTopups lists PENDING orders older than cutoff without a saga
// (idx_topup_orders_pending; the saga id is the order id).
func (s *Store) OrphanTopups(ctx context.Context, cutoff time.Time, limit int) ([]ports.TopupOrder, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+orderCols+` FROM commerce.topup_orders o
		WHERE o.state = 'PENDING' AND o.created_at < $1
		  AND NOT EXISTS (SELECT 1 FROM commerce.saga_instances si WHERE si.id = o.id)
		ORDER BY o.created_at LIMIT $2`, cutoff, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.TopupOrder, error) { return scanOrder(r) })
}

// TopupOrder reads one of user's orders (ErrNotFound for anyone else's).
func (s *Store) TopupOrder(ctx context.Context, user, order uuid.UUID) (ports.TopupOrder, error) {
	return scanOrder(s.Pool.QueryRow(ctx, `SELECT `+orderCols+` FROM commerce.topup_orders o WHERE o.id = $1 AND o.user_id = $2`, order, user))
}

// Vouchers lists user's free sends left, per gift.
func (s *Store) Vouchers(ctx context.Context, user uuid.UUID) ([]ports.Voucher, error) {
	rows, err := s.Pool.Query(ctx, `SELECT gift_sku, sum(uses_left)::int FROM commerce.gift_vouchers
		WHERE user_id = $1 AND uses_left > 0 GROUP BY gift_sku ORDER BY gift_sku`, user)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.Voucher, error) {
		var v ports.Voucher
		err := r.Scan(&v.GiftSKU, &v.UsesLeft)
		return v, err
	})
}
