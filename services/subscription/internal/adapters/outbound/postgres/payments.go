package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var _ ports.PaymentStore = (*Store)(nil)

const attemptCols = `id, invoice_id, provider, order_code, payment_method_id, payment_intent_id, amount_minor, currency, status,
	COALESCE(checkout_url, ''), COALESCE(qr_code, ''), COALESCE(failure_code, ''), COALESCE(refund_reason, ''), idempotency_key,
	actor_user_id, expires_at, settled_at, created_at`

func scanAttempt(row pgx.Row) (ports.PaymentAttempt, error) {
	var a ports.PaymentAttempt
	err := row.Scan(&a.ID, &a.InvoiceID, &a.Provider, &a.OrderCode, &a.PaymentMethodID, &a.PaymentIntentID, &a.AmountMinor, &a.Currency,
		&a.Status, &a.CheckoutURL, &a.QRCode, &a.FailureCode, &a.RefundReason, &a.IdempotencyKey, &a.ActorUserID, &a.ExpiresAt,
		&a.SettledAt, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.PaymentAttempt{}, ports.ErrNotFound
	}
	return a, err
}

// CreateAttempt inserts once per (invoice, idempotency key).
func (s *Store) CreateAttempt(ctx context.Context, a ports.PaymentAttempt) (ports.PaymentAttempt, bool, error) {
	out, err := scanAttempt(s.pool.QueryRow(ctx, `
		INSERT INTO subscription.payment_attempts (id, invoice_id, provider, payment_method_id, amount_minor, currency,
		    idempotency_key, actor_user_id, expires_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)
		ON CONFLICT (invoice_id, idempotency_key) DO NOTHING
		RETURNING `+attemptCols,
		a.ID, a.InvoiceID, a.Provider, a.PaymentMethodID, a.AmountMinor, a.Currency, a.IdempotencyKey, a.ActorUserID,
		a.ExpiresAt, a.CreatedAt))
	if errors.Is(err, ports.ErrNotFound) {
		prev, err := scanAttempt(s.pool.QueryRow(ctx, `SELECT `+attemptCols+` FROM subscription.payment_attempts
		    WHERE invoice_id = $1 AND idempotency_key = $2`, a.InvoiceID, a.IdempotencyKey))
		return prev, false, err
	}
	return out, err == nil, err
}

// GetAttempt by id.
func (s *Store) GetAttempt(ctx context.Context, id uuid.UUID) (ports.PaymentAttempt, error) {
	return scanAttempt(s.pool.QueryRow(ctx, `SELECT `+attemptCols+` FROM subscription.payment_attempts WHERE id = $1`, id))
}

// FindAttempt looks up an attempt by its idempotency key.
func (s *Store) FindAttempt(ctx context.Context, invoiceID, key uuid.UUID) (ports.PaymentAttempt, error) {
	return scanAttempt(s.pool.QueryRow(ctx, `SELECT `+attemptCols+` FROM subscription.payment_attempts
	    WHERE invoice_id = $1 AND idempotency_key = $2`, invoiceID, key))
}

// OpenLink returns the newest unexpired pending PayOS attempt (idx_payment_attempts_invoice).
func (s *Store) OpenLink(ctx context.Context, invoiceID uuid.UUID, now time.Time) (*ports.PaymentAttempt, error) {
	a, err := scanAttempt(s.pool.QueryRow(ctx, `SELECT `+attemptCols+` FROM subscription.payment_attempts
	    WHERE invoice_id = $1 AND provider = 'PAYOS' AND status = 'PENDING' AND checkout_url IS NOT NULL
	      AND (expires_at IS NULL OR expires_at > $2)
	    ORDER BY created_at DESC LIMIT 1`, invoiceID, now))
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// SetAttemptIntent links a PENDING attempt to its intent (uq_payment_attempts_intent).
func (s *Store) SetAttemptIntent(ctx context.Context, id uuid.UUID, it ports.PaymentIntent, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE subscription.payment_attempts
	    SET payment_intent_id = $2, checkout_url = COALESCE(NULLIF($3, ''), checkout_url), expires_at = COALESCE($4, expires_at),
	        updated_at = $5, version = version + 1
	    WHERE id = $1 AND status = 'PENDING' AND payment_intent_id IS DISTINCT FROM $2`, id, it.ID, it.CheckoutURL, it.ExpiresAt, now)
	return err
}

// SettleAttempt finishes a pending attempt (guarded: settles once).
func (s *Store) SettleAttempt(ctx context.Context, id uuid.UUID, status, failureCode string, now time.Time) (bool, error) {
	var fc *string
	if failureCode != "" {
		fc = &failureCode
	}
	tag, err := s.pool.Exec(ctx, `UPDATE subscription.payment_attempts
	    SET status = $2, failure_code = $3, settled_at = $4, updated_at = $4, version = version + 1
	    WHERE id = $1 AND status = 'PENDING'`, id, status, fc, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ApplyAttempt applies a collected attempt to its invoice in one
// transaction: the subscription is locked first (the lock order of
// PaymentEvent), then the invoice; an invoice no longer ISSUED changes
// nothing (applied=false). Otherwise the event is recorded once (event_key
// = attempt id), the decision applied and the attempt SUCCEEDED. A repeat
// after a crash finds the event and the SUCCEEDED attempt: applied=true.
func (s *Store) ApplyAttempt(ctx context.Context, a ports.PaymentAttempt, now time.Time,
	decide func(ports.SubState, ports.Invoice) (ports.SubChange, error)) (bool, error) {
	applied := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var subID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT subscription_id FROM subscription.invoices WHERE id = $1`, a.InvoiceID).Scan(&subID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrNotFound
			}
			return err
		}
		sub, err := scanSub(tx.QueryRow(ctx, `SELECT `+subCols+` FROM subscription.subscriptions WHERE id = $1 FOR UPDATE`, subID))
		if err != nil {
			return err
		}
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM subscription.payment_attempts WHERE id = $1 FOR UPDATE`, a.ID).Scan(&status); err != nil {
			return err
		}
		if status == "SUCCEEDED" {
			applied = true // applied before (a repeated step)
			return nil
		}
		inv, err := scanInvoice(tx.QueryRow(ctx, `SELECT `+invoiceCols+` FROM subscription.invoices WHERE id = $1 FOR UPDATE`, a.InvoiceID))
		if err != nil {
			return err
		}
		if inv.Status != "ISSUED" || status != "PENDING" {
			return nil // paid by another attempt, voided or superseded; or the attempt closed
		}
		if _, err := tx.Exec(ctx, `INSERT INTO subscription.payment_simulator_events (id, invoice_id, event_key, simulated_status, simulated_at)
			VALUES ($1, $2, $3, 'SUCCEEDED', $4) ON CONFLICT (event_key) DO NOTHING`, uuid.Must(uuid.NewV7()), a.InvoiceID, a.ID, now); err != nil {
			return err
		}
		st, err := loadState(ctx, tx, sub)
		if err != nil {
			return err
		}
		ch, err := decide(st, inv)
		if err != nil && !errors.Is(err, subscription.ErrNoChange) {
			return err
		}
		if err == nil {
			if err := applyChange(ctx, tx, st, ch); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE subscription.payment_attempts SET status = 'SUCCEEDED', failure_code = NULL, settled_at = $2,
			updated_at = $2, version = version + 1 WHERE id = $1 AND status = 'PENDING'`, a.ID, now); err != nil {
			return err
		}
		applied = true
		return nil
	})
	return applied, err
}

// RefundedAttempt marks an attempt whose money went back (guarded: a
// SUCCEEDED attempt, whose payment paid the invoice, never changes).
func (s *Store) RefundedAttempt(ctx context.Context, id uuid.UUID, reason string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE subscription.payment_attempts SET status = 'REFUNDED', refund_reason = $2,
	    settled_at = COALESCE(settled_at, $3), updated_at = $3, version = version + 1
	    WHERE id = $1 AND status IN ('PENDING', 'FAILED', 'EXPIRED', 'CANCELLED')`, id, reason, now)
	return err
}

// DueAutoCharges: ISSUED invoices with no card attempt in the last 24 h,
// none SUCCEEDED, and fewer than 3 card attempts. Whether the subscriber
// has a default card is the Payment Service's to say (the caller asks).
// The next attempt's number makes its idempotency key, so two workers
// converge on one attempt.
func (s *Store) DueAutoCharges(ctx context.Context, now time.Time, limit int) ([]ports.AutoCharge, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.subscriber_type, i.subscriber_id,
		       (SELECT count(*) FROM subscription.payment_attempts a WHERE a.invoice_id = i.id AND a.provider = 'CARD')::int
		  FROM subscription.invoices i
		 WHERE i.status = 'ISSUED'
		   AND NOT EXISTS (SELECT 1 FROM subscription.payment_attempts a
		                    WHERE a.invoice_id = i.id AND a.provider = 'CARD'
		                      AND (a.created_at > $1::timestamptz - interval '24 hours' OR a.status = 'SUCCEEDED'))
		   AND (SELECT count(*) FROM subscription.payment_attempts a WHERE a.invoice_id = i.id AND a.provider = 'CARD') < 3
		 ORDER BY i.issued_at
		 LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.AutoCharge, error) {
		var a ports.AutoCharge
		err := r.Scan(&a.InvoiceID, &a.SubscriberType, &a.SubscriberID, &a.CardAttempts)
		return a, err
	})
}

// OrphanAttempts uses idx_payment_attempts_pending (the saga id is the attempt id).
func (s *Store) OrphanAttempts(ctx context.Context, cutoff time.Time, limit int) ([]ports.PaymentAttempt, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+attemptCols+` FROM subscription.payment_attempts a
	    WHERE a.status = 'PENDING' AND a.created_at < $1
	      AND NOT EXISTS (SELECT 1 FROM subscription.saga_instances si WHERE si.id = a.id)
	    ORDER BY a.created_at LIMIT $2`, cutoff, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.PaymentAttempt, error) { return scanAttempt(r) })
}
