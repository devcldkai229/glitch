package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// SalesSink collects Coins spent on cosmetic packs (migration 00010).
var SalesSink = uuid.MustParse("01a2f000-0000-7000-8000-000000000004")

const packCols = `id, user_id, pack_slug, price_coins, state, coalesce(failure_code, ''), completed_at, created_at, version`

func scanPack(row pgx.Row) (ports.PackOrder, error) {
	var o ports.PackOrder
	err := row.Scan(&o.ID, &o.UserID, &o.Pack, &o.PriceCoins, &o.State, &o.FailureCode, &o.CompletedAt, &o.CreatedAt, &o.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ports.ErrNotFound
	}
	return o, err
}

var _ ports.PackStore = (*Store)(nil)

// CreatePackOrder implements ports.PackStore.
func (s *Store) CreatePackOrder(ctx context.Context, o ports.PackOrder, key string) (ports.PackOrder, bool, error) {
	_, err := s.Pool.Exec(ctx, `INSERT INTO commerce.pack_orders (id, user_id, pack_slug, price_coins, idempotency_key, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)`, o.ID, o.UserID, o.Pack, o.PriceCoins, key, o.CreatedAt)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		got, err := scanPack(s.Pool.QueryRow(ctx, `SELECT `+packCols+` FROM commerce.pack_orders WHERE user_id = $1 AND idempotency_key = $2`, o.UserID, key))
		if err != nil {
			return got, false, err
		}
		if got.Pack != o.Pack {
			return got, true, ports.ErrKeyConflict
		}
		return got, true, nil
	}
	if err != nil {
		return ports.PackOrder{}, false, err
	}
	out, err := scanPack(s.Pool.QueryRow(ctx, `SELECT `+packCols+` FROM commerce.pack_orders WHERE id = $1`, o.ID))
	return out, false, err
}

// PackOrder implements ports.PackStore (the buyer's own orders only).
func (s *Store) PackOrder(ctx context.Context, user, id uuid.UUID) (ports.PackOrder, error) {
	return scanPack(s.Pool.QueryRow(ctx, `SELECT `+packCols+` FROM commerce.pack_orders WHERE id = $1 AND user_id = $2`, id, user))
}

// DebitPack implements ports.PackStore: the order row locked, then the
// buyer's account (one user lock, like a gift send); the balance is checked
// under the lock, so two concurrent purchases never overdraw it.
func (s *Store) DebitPack(ctx context.Context, id uuid.UUID, now time.Time) (ports.PackOrder, error) {
	var out ports.PackOrder
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		o, err := scanPack(tx.QueryRow(ctx, `SELECT `+packCols+` FROM commerce.pack_orders WHERE id = $1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		out = o
		if o.State != ports.PackPending {
			return nil
		}
		acct, err := account(ctx, tx, o.UserID)
		if err != nil {
			return err
		}
		bal, err := lockBalance(ctx, tx, acct)
		if err != nil {
			return err
		}
		if bal < o.PriceCoins {
			if _, err := tx.Exec(ctx, `UPDATE commerce.pack_orders SET state = 'FAILED', failure_code = 'INSUFFICIENT_COINS',
				updated_at = $2, version = version + 1 WHERE id = $1`, o.ID, now); err != nil {
				return err
			}
			out.State, out.FailureCode, out.Balance = ports.PackFailed, "INSUFFICIENT_COINS", bal
			return nil
		}
		txID := newID()
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key,
			request_hash, created_at) VALUES ($1, 'PACK_PURCHASE', $2, $3, $4, $5, $6)`,
			txID, o.ID, o.UserID, "pack:"+o.ID.String(), o.Pack, now); err != nil {
			return err
		}
		if err := post(ctx, tx, txID, now, leg{acct, -o.PriceCoins}, leg{SalesSink, o.PriceCoins}); err != nil {
			return err
		}
		if out.Balance, err = moveCache(ctx, tx, acct, -o.PriceCoins); err != nil {
			return err
		}
		if _, err := moveCache(ctx, tx, SalesSink, o.PriceCoins); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.pack_orders SET state = 'PAID', debit_transaction_id = $2, updated_at = $3,
			version = version + 1 WHERE id = $1`, o.ID, txID, now); err != nil {
			return err
		}
		out.State = ports.PackPaid
		return outbox(ctx, tx, "pack_order", o.ID, "pack.purchased", now, map[string]any{
			"order_id": o.ID, "user_id": o.UserID, "pack": o.Pack, "price_coins": o.PriceCoins, "paid_at": now})
	})
	return out, err
}

// RefundPack implements ports.PackStore: the debit's legs reversed in a new
// transaction (the ledger is append-only).
func (s *Store) RefundPack(ctx context.Context, id uuid.UUID, now time.Time) (ports.PackOrder, error) {
	var out ports.PackOrder
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		o, err := scanPack(tx.QueryRow(ctx, `SELECT `+packCols+` FROM commerce.pack_orders WHERE id = $1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		out = o
		if o.State != ports.PackPaid {
			return nil
		}
		acct, err := account(ctx, tx, o.UserID)
		if err != nil {
			return err
		}
		if _, err := lockBalance(ctx, tx, acct); err != nil {
			return err
		}
		txID := newID()
		if _, err := tx.Exec(ctx, `INSERT INTO commerce.ledger_transactions (id, business_type, business_id, actor_id, idempotency_key,
			request_hash, created_at) VALUES ($1, 'PACK_REFUND', $2, $3, $4, $5, $6)`,
			txID, o.ID, o.UserID, "pack-refund:"+o.ID.String(), o.Pack, now); err != nil {
			return err
		}
		if err := post(ctx, tx, txID, now, leg{SalesSink, -o.PriceCoins}, leg{acct, o.PriceCoins}); err != nil {
			return err
		}
		if out.Balance, err = moveCache(ctx, tx, acct, o.PriceCoins); err != nil {
			return err
		}
		if _, err := moveCache(ctx, tx, SalesSink, -o.PriceCoins); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE commerce.pack_orders SET state = 'REFUNDED', refund_transaction_id = $2,
			failure_code = coalesce(failure_code, 'GRANT_FAILED'), updated_at = $3, version = version + 1 WHERE id = $1`, o.ID, txID, now); err != nil {
			return err
		}
		out.State = ports.PackRefunded
		return outbox(ctx, tx, "pack_order", o.ID, "pack.refunded", now, map[string]any{
			"order_id": o.ID, "user_id": o.UserID, "pack": o.Pack, "price_coins": o.PriceCoins, "refunded_at": now})
	})
	return out, err
}

// CompletePack implements ports.PackStore.
func (s *Store) CompletePack(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE commerce.pack_orders SET state = 'COMPLETED', completed_at = $2, updated_at = $2,
		version = version + 1 WHERE id = $1 AND state = 'PAID'`, id, now)
	return err
}

// FailPack implements ports.PackStore.
func (s *Store) FailPack(ctx context.Context, id uuid.UUID, code string, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE commerce.pack_orders SET state = 'FAILED', failure_code = $2, updated_at = $3,
		version = version + 1 WHERE id = $1 AND state = 'PENDING'`, id, code, now)
	return err
}
