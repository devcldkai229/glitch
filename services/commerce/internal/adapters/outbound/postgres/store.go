// Package postgres is the commerce schema adapter (pgx, one pool). Every
// ledger change is one transaction: entries + balance cache + business row +
// outbox, committed before the caller answers. No network call runs inside a
// transaction.
package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/events"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/commerce/internal/domain/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// Store implements ports.Store.
type Store struct {
	Pool *pgxpool.Pool
}

func newID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

const syncLock int64 = 0x464c4152 // "FLAR"

// SyncGifts upserts the catalog by sku. A price change bumps price_revision;
// an effect pin follows the seed (earlier sends keep their own pin).
func (s *Store) SyncGifts(ctx context.Context, seeds []ports.GiftSeed) (int, error) {
	changed := 0
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, syncLock); err != nil {
			return err
		}
		for _, g := range seeds {
			tag, err := tx.Exec(ctx, `
				INSERT INTO commerce.gift_definitions (id, sku, name, name_vi, price_units, tier, sort_order, state,
				       effect_item_id, effect_revision, rarity)
				VALUES ($1, $2, $3, $4, $5, $6, $7, 'ACTIVE', $8, $9, $10)
				ON CONFLICT (sku) DO UPDATE SET name = EXCLUDED.name, name_vi = EXCLUDED.name_vi, tier = EXCLUDED.tier,
				    rarity = EXCLUDED.rarity,
				    sort_order = EXCLUDED.sort_order, state = 'ACTIVE', effect_item_id = EXCLUDED.effect_item_id,
				    effect_revision = EXCLUDED.effect_revision,
				    price_revision = commerce.gift_definitions.price_revision
				        + CASE WHEN commerce.gift_definitions.price_units <> EXCLUDED.price_units THEN 1 ELSE 0 END,
				    price_units = EXCLUDED.price_units, updated_at = now(), version = commerce.gift_definitions.version + 1
				WHERE (commerce.gift_definitions.name, commerce.gift_definitions.name_vi, commerce.gift_definitions.tier,
				       commerce.gift_definitions.sort_order, commerce.gift_definitions.state, commerce.gift_definitions.effect_item_id,
				       commerce.gift_definitions.effect_revision, commerce.gift_definitions.price_units, commerce.gift_definitions.rarity)
				      IS DISTINCT FROM (EXCLUDED.name, EXCLUDED.name_vi, EXCLUDED.tier, EXCLUDED.sort_order, 'ACTIVE',
				       EXCLUDED.effect_item_id, EXCLUDED.effect_revision, EXCLUDED.price_units, EXCLUDED.rarity)`,
				newID(), g.SKU, g.NameEN, g.NameVI, g.Price, g.Tier, g.Sort, g.EffectItemID, g.EffectRevision, rarityOr(g.Rarity))
			if err != nil {
				return fmt.Errorf("gift %s: %w", g.SKU, err)
			}
			changed += int(tag.RowsAffected())
		}
		// Whatever is no longer offered stops being sendable.
		skus := make([]string, len(seeds))
		for i, g := range seeds {
			skus[i] = g.SKU
		}
		tag, err := tx.Exec(ctx, `UPDATE commerce.gift_definitions SET state = 'RETIRED', updated_at = now(), version = version + 1
			WHERE state = 'ACTIVE' AND NOT (sku = ANY($1))`, skus)
		if err != nil {
			return err
		}
		changed += int(tag.RowsAffected())
		return nil
	})
	return changed, err
}

const giftCols = `id, sku, name, name_vi, price_units, price_revision, tier, effect_item_id, effect_revision, rarity`

func rarityOr(r string) string {
	if r == "" {
		return "COMMON"
	}
	return r
}

func scanGift(row pgx.Row) (ports.Gift, error) {
	var g ports.Gift
	err := row.Scan(&g.ID, &g.SKU, &g.NameEN, &g.NameVI, &g.Price, &g.PriceRevision, &g.Tier, &g.EffectItemID, &g.EffectRevision, &g.Rarity)
	return g, err
}

// Gifts lists ACTIVE gifts in display order.
func (s *Store) Gifts(ctx context.Context) ([]ports.Gift, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+giftCols+` FROM commerce.gift_definitions WHERE state = 'ACTIVE' ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Gift
	for rows.Next() {
		g, err := scanGift(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Gift reads one ACTIVE gift.
func (s *Store) Gift(ctx context.Context, id uuid.UUID) (ports.Gift, error) {
	g, err := scanGift(s.Pool.QueryRow(ctx, `SELECT `+giftCols+` FROM commerce.gift_definitions WHERE id = $1 AND state = 'ACTIVE'`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return g, ports.ErrNotFound
	}
	return g, err
}

// Wallet reads the user's balance (0 before the first grant) and whether
// today's grant was claimed.
func (s *Store) Wallet(ctx context.Context, user uuid.UUID, dailyKey string) (ports.Wallet, error) {
	var w ports.Wallet
	err := s.Pool.QueryRow(ctx, `
		SELECT coalesce((SELECT balance_cache FROM commerce.wallet_accounts
		                  WHERE owner_type = 'USER' AND owner_id = $1 AND unit_code = $3 AND purpose = 'SPENDABLE'), 0),
		       EXISTS (SELECT 1 FROM commerce.ledger_transactions WHERE actor_id = $1 AND idempotency_key = $2)`,
		user, dailyKey, flares.Unit).Scan(&w.Balance, &w.ClaimedToday)
	return w, err
}

// account returns the user's spendable account id, creating it on first use.
func account(ctx context.Context, tx pgx.Tx, user uuid.UUID) (uuid.UUID, error) {
	if _, err := tx.Exec(ctx, `
		INSERT INTO commerce.wallet_accounts (id, owner_type, owner_id, unit_code, purpose)
		VALUES ($1, 'USER', $2, $3, 'SPENDABLE') ON CONFLICT (owner_type, owner_id, unit_code, purpose) DO NOTHING`,
		newID(), user, flares.Unit); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM commerce.wallet_accounts
		WHERE owner_type = 'USER' AND owner_id = $1 AND unit_code = $2 AND purpose = 'SPENDABLE'`, user, flares.Unit).Scan(&id)
	return id, err
}

// lockBalance row-locks one USER account. Gifts and grants lock exactly one
// user account (platform accounts are never locked), so lock order is fixed.
func lockBalance(ctx context.Context, tx pgx.Tx, acct uuid.UUID) (int64, error) {
	var bal int64
	err := tx.QueryRow(ctx, `SELECT balance_cache FROM commerce.wallet_accounts WHERE id = $1 FOR UPDATE`, acct).Scan(&bal)
	return bal, err
}

// leg is one entry of a transaction.
type leg struct {
	acct  uuid.UUID
	delta int64
}

func post(ctx context.Context, tx pgx.Tx, txID uuid.UUID, now time.Time, legs ...leg) error {
	for _, l := range legs {
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_entries (id, transaction_id, account_id, unit_code, delta_units, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)`, newID(), txID, l.acct, flares.Unit, l.delta, now); err != nil {
			return err
		}
	}
	return nil
}

func moveCache(ctx context.Context, tx pgx.Tx, acct uuid.UUID, delta int64) (int64, error) {
	var bal int64
	err := tx.QueryRow(ctx, `UPDATE commerce.wallet_accounts SET balance_cache = balance_cache + $2, updated_at = now(),
		version = version + 1 WHERE id = $1 RETURNING balance_cache`, acct, delta).Scan(&bal)
	return bal, err
}

func isUnique(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && (constraint == "" || pg.ConstraintName == constraint)
}

// ClaimDaily grants today's credits once (UNIQUE (actor, key) decides).
func (s *Store) ClaimDaily(ctx context.Context, user uuid.UUID, key string, amount func(int64) int64, now time.Time) (ports.Grant, error) {
	var g ports.Grant
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		acct, err := account(ctx, tx, user)
		if err != nil {
			return err
		}
		bal, err := lockBalance(ctx, tx, acct)
		if err != nil {
			return err
		}
		g.Balance = bal
		var done bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM commerce.ledger_transactions WHERE actor_id = $1 AND idempotency_key = $2)`,
			user, key).Scan(&done); err != nil {
			return err
		}
		if done {
			g.Already = true
			return nil
		}
		n := amount(bal)
		if n <= 0 {
			return nil
		}
		txID := newID()
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key,
			request_hash, created_at) VALUES ($1, 'DAILY_GRANT', $1, $2, $3, $4, $5)`, txID, user, key, flares.GrantHash(key), now); err != nil {
			return err
		}
		if err := post(ctx, tx, txID, now, leg{flares.GrantSource, -n}, leg{acct, n}); err != nil {
			return err
		}
		if g.Balance, err = moveCache(ctx, tx, acct, n); err != nil {
			return err
		}
		g.Granted = n
		return nil
	})
	if isUnique(err, "uq_ledger_transactions_idempotency") {
		// A concurrent claim won; report it as already claimed.
		w, werr := s.Wallet(ctx, user, key)
		return ports.Grant{Already: true, Balance: w.Balance}, werr
	}
	return g, err
}

const receiptCols = `s.id, s.ledger_transaction_id, s.sender_id, s.recipient_id, s.broadcast_id, s.generation, s.gift_id, d.sku,
	s.quantity, s.unit_price, s.total_units, s.effect_item_id, s.effect_revision, s.state, s.created_at`

func scanReceipt(row pgx.Row) (ports.Receipt, error) {
	var r ports.Receipt
	err := row.Scan(&r.ID, &r.TransactionID, &r.SenderID, &r.RecipientID, &r.BroadcastID, &r.Generation, &r.GiftID, &r.SKU,
		&r.Quantity, &r.UnitPrice, &r.Total, &r.EffectItemID, &r.EffectRevision, &r.State, &r.CreatedAt)
	return r, err
}

// ReceiptByKey finds the send made with (actor, key).
func (s *Store) ReceiptByKey(ctx context.Context, actor uuid.UUID, key string) (ports.Receipt, []byte, error) {
	var hash []byte
	var r ports.Receipt
	row := s.Pool.QueryRow(ctx, `
		SELECT `+receiptCols+`, t.request_hash
		FROM commerce.ledger_transactions t
		JOIN commerce.gift_sends s ON s.ledger_transaction_id = t.id
		JOIN commerce.gift_definitions d ON d.id = s.gift_id
		WHERE t.actor_id = $1 AND t.idempotency_key = $2 AND t.business_type = 'GIFT_SEND'`, actor, key)
	err := row.Scan(&r.ID, &r.TransactionID, &r.SenderID, &r.RecipientID, &r.BroadcastID, &r.Generation, &r.GiftID, &r.SKU,
		&r.Quantity, &r.UnitPrice, &r.Total, &r.EffectItemID, &r.EffectRevision, &r.State, &r.CreatedAt, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, nil, ports.ErrNotFound
	}
	return r, hash, err
}

// Send charges the sender and records the gift in one transaction.
func (s *Store) Send(ctx context.Context, in ports.SendInput) (ports.Receipt, bool, error) {
	total := in.Gift.Price * int64(in.Quantity)
	var r ports.Receipt
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		acct, err := account(ctx, tx, in.Sender)
		if err != nil {
			return err
		}
		bal, err := lockBalance(ctx, tx, acct)
		if err != nil {
			return err
		}
		// Under the account lock, a retry with the same key sees the first
		// commit: no second charge.
		var prior []byte
		err = tx.QueryRow(ctx, `SELECT request_hash FROM commerce.ledger_transactions WHERE actor_id = $1 AND idempotency_key = $2`,
			in.Sender, in.Key).Scan(&prior)
		switch {
		case err == nil:
			return errReplay
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		// A voucher (free send of this gift) is paid by the platform; the
		// sender's wallet is untouched.
		var voucher *uuid.UUID
		if in.UseVoucher {
			var v uuid.UUID
			err := tx.QueryRow(ctx, `SELECT id FROM commerce.gift_vouchers WHERE user_id = $1 AND gift_sku = $2 AND uses_left > 0
				ORDER BY created_at, id LIMIT 1 FOR UPDATE`, in.Sender, in.Gift.SKU).Scan(&v)
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrNoVoucher
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE commerce.gift_vouchers SET uses_left = uses_left - 1, updated_at = $2, version = version + 1
				WHERE id = $1`, v, in.Now); err != nil {
				return err
			}
			voucher = &v
		} else if bal < total {
			return ports.ErrInsufficient
		}
		txID, sendID := newID(), newID()
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key,
			request_hash, created_at) VALUES ($1, 'GIFT_SEND', $2, $3, $4, $5, $6)`, txID, sendID, in.Sender, in.Key, in.Hash, in.Now); err != nil {
			return err
		}
		payer, after := acct, bal
		if voucher != nil {
			payer = flares.GrantSource
		}
		if err := post(ctx, tx, txID, in.Now, leg{payer, -total}, leg{flares.GiftSink, total}); err != nil {
			return err
		}
		if voucher == nil {
			if after, err = moveCache(ctx, tx, acct, -total); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.gift_sends (id, sender_id, recipient_id, broadcast_id, generation, gift_id,
			price_revision, quantity, unit_price, total_units, ledger_transaction_id, effect_item_id, effect_revision, created_at, updated_at,
			voucher_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14, $15)`,
			sendID, in.Sender, in.Recipient, in.Broadcast, in.Generation, in.Gift.ID, in.Gift.PriceRevision, in.Quantity, in.Gift.Price,
			total, txID, in.Gift.EffectItemID, in.Gift.EffectRevision, in.Now, voucher); err != nil {
			return err
		}
		r = ports.Receipt{ID: sendID, TransactionID: txID, SenderID: in.Sender, RecipientID: in.Recipient, BroadcastID: in.Broadcast,
			Generation: in.Generation, GiftID: in.Gift.ID, SKU: in.Gift.SKU, Quantity: in.Quantity, UnitPrice: in.Gift.Price,
			Total: total, EffectItemID: in.Gift.EffectItemID, EffectRevision: in.Gift.EffectRevision, State: "COMMITTED",
			CreatedAt: in.Now, BalanceAfter: after}
		return outbox(ctx, tx, "gift_send", sendID, "gift.sent", in.Now, map[string]any{
			"gift_send_id": sendID, "broadcast_id": in.Broadcast, "generation": in.Generation, "sender_id": in.Sender,
			"recipient_id": in.Recipient, "gift_id": in.Gift.ID, "sku": in.Gift.SKU, "tier": in.Gift.Tier, "quantity": in.Quantity,
			"rarity": in.Gift.Rarity, "name_en": in.Gift.NameEN, "name_vi": in.Gift.NameVI,
			"effect_item_id": in.Gift.EffectItemID, "effect_revision": in.Gift.EffectRevision, "sent_at": in.Now})
	})
	if errors.Is(err, errReplay) || isUnique(err, "uq_ledger_transactions_idempotency") {
		prev, hash, rerr := s.ReceiptByKey(ctx, in.Sender, in.Key)
		if errors.Is(rerr, ports.ErrNotFound) {
			// The key was used for something that is not a gift send.
			return ports.Receipt{}, false, ports.ErrKeyConflict
		}
		if rerr != nil {
			return ports.Receipt{}, false, rerr
		}
		if !bytes.Equal(hash, in.Hash) {
			return ports.Receipt{}, false, ports.ErrKeyConflict
		}
		w, werr := s.Wallet(ctx, in.Sender, "")
		prev.BalanceAfter = w.Balance
		return prev, true, werr
	}
	return r, false, err
}

var errReplay = errors.New("postgres: replay")

func outbox(ctx context.Context, tx pgx.Tx, aggType string, aggID uuid.UUID, eventType string, now time.Time, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO commerce.outbox_events (event_id, aggregate_type, aggregate_id, event_type, occurred_at,
		payload, next_attempt_at, trace_parent) VALUES ($1, $2, $3, $4, $5, $6, now(), NULLIF($7, ''))`,
		newID(), aggType, aggID, eventType, now, raw, events.TraceParent(ctx))
	return err
}

// Receipts lists a sender's gifts, newest first (keyset on created_at, id).
func (s *Store) Receipts(ctx context.Context, sender uuid.UUID, before *time.Time, beforeID *uuid.UUID, limit int) ([]ports.Receipt, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+receiptCols+`
		FROM commerce.gift_sends s JOIN commerce.gift_definitions d ON d.id = s.gift_id
		WHERE s.sender_id = $1 AND ($2::timestamptz IS NULL OR (s.created_at, s.id) < ($2, $3))
		ORDER BY s.created_at DESC, s.id DESC
		LIMIT $4`, sender, before, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Receipt
	for rows.Next() {
		r, err := scanReceipt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Refund reverses a send once: entries sink → sender, the send becomes
// REFUNDED. A second call returns the refunded receipt.
func (s *Store) Refund(ctx context.Context, sendID, operator uuid.UUID, now time.Time) (ports.Receipt, error) {
	var r ports.Receipt
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		r, err = scanReceipt(tx.QueryRow(ctx, `SELECT `+receiptCols+`
			FROM commerce.gift_sends s JOIN commerce.gift_definitions d ON d.id = s.gift_id
			WHERE s.id = $1 FOR UPDATE OF s`, sendID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil || r.State == "REFUNDED" {
			return err
		}
		acct, err := account(ctx, tx, r.SenderID)
		if err != nil {
			return err
		}
		if _, err := lockBalance(ctx, tx, acct); err != nil {
			return err
		}
		refundID := newID()
		key := "refund:" + sendID.String()
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key,
			request_hash, reversal_of, created_at) VALUES ($1, 'GIFT_REFUND', $2, $3, $4, $5, $6, $7)`,
			refundID, sendID, operator, key, flares.RefundHash(sendID), r.TransactionID, now); err != nil {
			return err
		}
		if err := post(ctx, tx, refundID, now, leg{flares.GiftSink, -r.Total}, leg{acct, r.Total}); err != nil {
			return err
		}
		if r.BalanceAfter, err = moveCache(ctx, tx, acct, r.Total); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.gift_sends SET state = 'REFUNDED', refund_transaction_id = $2, updated_at = $3,
			version = version + 1 WHERE id = $1`, sendID, refundID, now); err != nil {
			return err
		}
		r.State = "REFUNDED"
		if err := opskit.AuditTx(ctx, tx, map[string]any{"sender_id": r.SenderID, "total_units": r.Total}); err != nil {
			return err
		}
		return outbox(ctx, tx, "gift_send", sendID, "gift.refunded", now, map[string]any{
			"gift_send_id": sendID, "broadcast_id": r.BroadcastID, "sender_id": r.SenderID, "total_units": r.Total, "refunded_at": now,
			// The windows the refund changes are those of the original send.
			"sent_at": r.CreatedAt})
	})
	return r, err
}

// Reconcile compares every USER cache with its entries and checks that the
// whole ledger sums to zero.
func (s *Store) Reconcile(ctx context.Context) (ports.Reconciliation, error) {
	var rep ports.Reconciliation
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM commerce.wallet_accounts WHERE owner_type = 'USER'`).Scan(&rep.Accounts); err != nil {
		return rep, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT a.id, a.balance_cache, coalesce(e.total, 0)
		FROM commerce.wallet_accounts a
		LEFT JOIN (SELECT account_id, sum(delta_units) AS total FROM commerce.ledger_entries GROUP BY account_id) e ON e.account_id = a.id
		WHERE a.owner_type = 'USER' AND a.balance_cache <> coalesce(e.total, 0)
		LIMIT 100`)
	if err != nil {
		return rep, err
	}
	defer rows.Close()
	for rows.Next() {
		var m ports.Mismatch
		if err := rows.Scan(&m.AccountID, &m.Cached, &m.Entries); err != nil {
			return rep, err
		}
		rep.Mismatches = append(rep.Mismatches, m)
	}
	if err := rows.Err(); err != nil {
		return rep, err
	}
	err = s.Pool.QueryRow(ctx, `SELECT coalesce(sum(delta_units), 0) FROM commerce.ledger_entries`).Scan(&rep.Imbalance)
	return rep, err
}
