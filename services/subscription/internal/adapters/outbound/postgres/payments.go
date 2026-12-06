package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ ports.PaymentStore = (*Store)(nil)

const cardCols = `id, subscriber_type, subscriber_id, brand, last4, exp_month, exp_year, holder_name,
	fingerprint, charge_behavior, is_default, created_at`

func scanCard(row pgx.Row) (ports.PaymentMethod, error) {
	var m ports.PaymentMethod
	var em, ey int16
	err := row.Scan(&m.ID, &m.SubscriberType, &m.SubscriberID, &m.Brand, &m.Last4, &em, &ey, &m.Holder,
		&m.Fingerprint, &m.ChargeBehavior, &m.IsDefault, &m.CreatedAt)
	m.ExpMonth, m.ExpYear = int(em), int(ey)
	return m, err
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// AddCard saves a card; the first card of a subscriber becomes the default.
func (s *Store) AddCard(ctx context.Context, m ports.PaymentMethod) (ports.PaymentMethod, error) {
	var out ports.PaymentMethod
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var others int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM subscription.payment_methods
		    WHERE subscriber_type = $1 AND subscriber_id = $2 AND status = 'ACTIVE'`, m.SubscriberType, m.SubscriberID).Scan(&others); err != nil {
			return err
		}
		var err error
		out, err = scanCard(tx.QueryRow(ctx, `
			INSERT INTO subscription.payment_methods (id, subscriber_type, subscriber_id, brand, last4, exp_month, exp_year,
			    holder_name, fingerprint, charge_behavior, is_default, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$12)
			RETURNING `+cardCols,
			m.ID, m.SubscriberType, m.SubscriberID, m.Brand, m.Last4, m.ExpMonth, m.ExpYear, m.Holder,
			m.Fingerprint, m.ChargeBehavior, others == 0, m.CreatedAt))
		if isUnique(err) {
			return ports.ErrDuplicateCard
		}
		return err
	})
	return out, err
}

// ListCards uses idx_payment_methods_subscriber.
func (s *Store) ListCards(ctx context.Context, subscriberType string, subscriberID uuid.UUID) ([]ports.PaymentMethod, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+cardCols+` FROM subscription.payment_methods
	    WHERE subscriber_type = $1 AND subscriber_id = $2 AND status = 'ACTIVE'
	    ORDER BY created_at DESC LIMIT 20`, subscriberType, subscriberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.PaymentMethod{}
	for rows.Next() {
		m, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetCard loads an ACTIVE card.
func (s *Store) GetCard(ctx context.Context, id uuid.UUID) (ports.PaymentMethod, error) {
	m, err := scanCard(s.pool.QueryRow(ctx, `SELECT `+cardCols+` FROM subscription.payment_methods WHERE id = $1 AND status = 'ACTIVE'`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.PaymentMethod{}, ports.ErrNotFound
	}
	return m, err
}

// RemoveCard deletes a card; when it was the default the newest other card
// takes over (so auto-renewal keeps working).
func (s *Store) RemoveCard(ctx context.Context, id uuid.UUID, now time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var st string
		var sid uuid.UUID
		var wasDefault bool
		err := tx.QueryRow(ctx, `UPDATE subscription.payment_methods
		    SET status = 'REMOVED', is_default = false, updated_at = $2, version = version + 1
		    WHERE id = $1 AND status = 'ACTIVE'
		    RETURNING subscriber_type, subscriber_id, (SELECT is_default FROM subscription.payment_methods WHERE id = $1)`,
			id, now).Scan(&st, &sid, &wasDefault)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil || !wasDefault {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE subscription.payment_methods SET is_default = true, updated_at = $3, version = version + 1
		    WHERE id = (SELECT id FROM subscription.payment_methods
		                WHERE subscriber_type = $1 AND subscriber_id = $2 AND status = 'ACTIVE'
		                ORDER BY created_at DESC LIMIT 1)`, st, sid, now)
		return err
	})
}

// SetDefaultCard makes one card the default (uq_payment_methods_default).
func (s *Store) SetDefaultCard(ctx context.Context, id uuid.UUID, now time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var st string
		var sid uuid.UUID
		err := tx.QueryRow(ctx, `SELECT subscriber_type, subscriber_id FROM subscription.payment_methods
		    WHERE id = $1 AND status = 'ACTIVE' FOR UPDATE`, id).Scan(&st, &sid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE subscription.payment_methods SET is_default = false, updated_at = $3, version = version + 1
		    WHERE subscriber_type = $1 AND subscriber_id = $2 AND status = 'ACTIVE' AND is_default`, st, sid, now); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE subscription.payment_methods SET is_default = true, updated_at = $2, version = version + 1 WHERE id = $1`, id, now)
		return err
	})
}

// RemoveAllCards is account erasure.
func (s *Store) RemoveAllCards(ctx context.Context, subscriberType string, subscriberID uuid.UUID, now time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE subscription.payment_methods
	    SET status = 'REMOVED', is_default = false, holder_name = '', updated_at = $3, version = version + 1
	    WHERE subscriber_type = $1 AND subscriber_id = $2 AND status = 'ACTIVE'`, subscriberType, subscriberID, now)
	if err != nil {
		return 0, fmt.Errorf("postgres: remove cards: %w", err)
	}
	return tag.RowsAffected(), nil
}

const attemptCols = `id, invoice_id, provider, order_code, payment_method_id, amount_minor, currency, status,
	COALESCE(checkout_url, ''), COALESCE(qr_code, ''), COALESCE(failure_code, ''), idempotency_key,
	actor_user_id, expires_at, settled_at, created_at`

func scanAttempt(row pgx.Row) (ports.PaymentAttempt, error) {
	var a ports.PaymentAttempt
	err := row.Scan(&a.ID, &a.InvoiceID, &a.Provider, &a.OrderCode, &a.PaymentMethodID, &a.AmountMinor, &a.Currency,
		&a.Status, &a.CheckoutURL, &a.QRCode, &a.FailureCode, &a.IdempotencyKey, &a.ActorUserID, &a.ExpiresAt,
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

// SetAttemptLink stores the PayOS checkout data.
func (s *Store) SetAttemptLink(ctx context.Context, id uuid.UUID, l ports.Link, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE subscription.payment_attempts
	    SET checkout_url = $2, qr_code = $3, provider_ref = $4, updated_at = $5, version = version + 1 WHERE id = $1`,
		id, l.CheckoutURL, l.QRCode, l.ProviderRef, now)
	return err
}

// GetAttempt by id.
func (s *Store) GetAttempt(ctx context.Context, id uuid.UUID) (ports.PaymentAttempt, error) {
	return scanAttempt(s.pool.QueryRow(ctx, `SELECT `+attemptCols+` FROM subscription.payment_attempts WHERE id = $1`, id))
}

// GetAttemptByOrderCode uses uq_payment_attempts_order_code (webhooks).
func (s *Store) GetAttemptByOrderCode(ctx context.Context, orderCode int64) (ports.PaymentAttempt, error) {
	return scanAttempt(s.pool.QueryRow(ctx, `SELECT `+attemptCols+` FROM subscription.payment_attempts WHERE order_code = $1`, orderCode))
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

// DueAutoCharges: ISSUED invoices whose subscriber has a default card, with
// no card attempt in the last 24 h and fewer than 3 card attempts overall.
// Runs from the worker every cycle; the open-invoice set is small.
func (s *Store) DueAutoCharges(ctx context.Context, now time.Time, limit int) ([]ports.AutoCharge, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, pm.id
		  FROM subscription.invoices i
		  JOIN subscription.payment_methods pm
		    ON pm.subscriber_type = i.subscriber_type AND pm.subscriber_id = i.subscriber_id
		   AND pm.status = 'ACTIVE' AND pm.is_default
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
	defer rows.Close()
	var out []ports.AutoCharge
	for rows.Next() {
		var a ports.AutoCharge
		if err := rows.Scan(&a.InvoiceID, &a.PaymentMethodID); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
