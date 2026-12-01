// Package postgres is the Payment Service's store (schema payment).
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/events"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
)

// Store implements ports.Intents.
type Store struct{ Pool *pgxpool.Pool }

var _ ports.Intents = (*Store)(nil)

const cols = `id, owner, owner_ref, payer_id, amount_minor, currency, method, description, state, provider_ref,
	COALESCE(checkout_url, ''), COALESCE(card_brand, ''), COALESCE(card_last4, ''), COALESCE(failure_code, ''),
	expires_at, created_at, updated_at, version`

func scan(row pgx.Row) (ports.Intent, error) {
	var i ports.Intent
	err := row.Scan(&i.ID, &i.Owner, &i.OwnerRef, &i.Payer, &i.AmountMinor, &i.Currency, &i.Method, &i.Description, &i.State,
		&i.ProviderRef, &i.CheckoutURL, &i.CardBrand, &i.CardLast4, &i.FailureCode, &i.ExpiresAt, &i.CreatedAt, &i.UpdatedAt, &i.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, ports.ErrNotFound
	}
	return i, err
}

// outbox writes the event of an intent reaching its state (same transaction),
// with the trace of the request that caused it (GL-ADR-051).
func outbox(ctx context.Context, tx pgx.Tx, i ports.Intent, now time.Time) error {
	payload, err := json.Marshal(map[string]any{
		"intent_id": i.ID, "owner": i.Owner, "owner_ref": i.OwnerRef, "payer_id": i.Payer, "amount_minor": i.AmountMinor,
		"currency": i.Currency, "method": i.Method, "state": i.State, "failure_code": i.FailureCode,
		"card_brand": i.CardBrand, "card_last4": i.CardLast4, "at": now.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return err
	}
	// next_attempt_at uses the database clock (its default now()), the same
	// clock the relay compares with: an app clock ahead of the database would
	// otherwise hold events back.
	_, err = tx.Exec(ctx, `INSERT INTO payment.outbox_events (event_id, aggregate_id, event_type, owner, occurred_at, payload, trace_parent)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))`,
		uuid.Must(uuid.NewV7()), i.ID, payment.EventType(i.State), i.Owner, now, payload, events.TraceParent(ctx))
	return err
}

// Create inserts the intent (and its event when it is already final, e.g. a
// card that succeeded or failed at once); an existing (owner, owner_ref) wins.
func (s *Store) Create(ctx context.Context, in ports.Intent, now time.Time) (ports.Intent, bool, error) {
	var out ports.Intent
	created := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `INSERT INTO payment.payment_intents (id, owner, owner_ref, payer_id, amount_minor, currency, method,
				description, state, card_brand, card_last4, failure_code, expires_at, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, ''), NULLIF($11, ''), NULLIF($12, ''), $13, $14, $14)
			ON CONFLICT (owner, owner_ref) DO NOTHING RETURNING `+cols,
			in.ID, in.Owner, in.OwnerRef, in.Payer, in.AmountMinor, in.Currency, in.Method, in.Description, in.State,
			in.CardBrand, in.CardLast4, in.FailureCode, in.ExpiresAt, now)
		var err error
		out, err = scan(row)
		if errors.Is(err, ports.ErrNotFound) {
			out, err = scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE owner = $1 AND owner_ref = $2`, in.Owner, in.OwnerRef))
			return err
		}
		if err != nil {
			return err
		}
		created = true
		if out.State != payment.StatePending {
			return outbox(ctx, tx, out, now)
		}
		return nil
	})
	return out, created, err
}

// Get reads one intent.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (ports.Intent, error) {
	return scan(s.Pool.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE id = $1`, id))
}

// AttachLink stores the PayOS link of a PENDING intent.
func (s *Store) AttachLink(ctx context.Context, id uuid.UUID, ref int64, url string, now time.Time) (ports.Intent, error) {
	return scan(s.Pool.QueryRow(ctx, `UPDATE payment.payment_intents SET provider_ref = $2, checkout_url = $3, updated_at = $4,
		version = version + 1 WHERE id = $1 AND state = 'PENDING' RETURNING `+cols, id, ref, url, now))
}

// Move is a guarded transition (WHERE state = from) with its outbox event.
func (s *Store) Move(ctx context.Context, id uuid.UUID, from, to, failure string, now time.Time) (ports.Intent, bool, error) {
	if !payment.CanMove(from, to) {
		return ports.Intent{}, false, payment.ErrTransition
	}
	var out ports.Intent
	moved := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		out, err = scan(tx.QueryRow(ctx, `UPDATE payment.payment_intents SET state = $3, failure_code = NULLIF($4, ''),
			updated_at = $5, version = version + 1 WHERE id = $1 AND state = $2 RETURNING `+cols, id, from, to, failure, now))
		if errors.Is(err, ports.ErrNotFound) {
			out, err = scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE id = $1`, id))
			return err
		}
		if err != nil {
			return err
		}
		moved = true
		return outbox(ctx, tx, out, now)
	})
	return out, moved, err
}

// DuePending: idx_payment_intents_pending_expiry.
func (s *Store) DuePending(ctx context.Context, now time.Time, limit int) ([]ports.Intent, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+cols+` FROM payment.payment_intents
		WHERE state = 'PENDING' AND expires_at < $1 ORDER BY expires_at LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.Intent, error) { return scan(r) })
}
