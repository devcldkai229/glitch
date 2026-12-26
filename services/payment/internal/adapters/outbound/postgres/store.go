// Package postgres is the Payment Service's store (schema payment).
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/events"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Store implements ports.Intents and payos.CallLog.
type Store struct {
	Pool *pgxpool.Pool
	// Bus: also write the event-bus copy of each event (Notification).
	Bus bool
}

var (
	_ ports.Intents = (*Store)(nil)
	_ payos.CallLog = (*Store)(nil)
)

const cols = `id, owner, owner_ref, payer_id, amount_minor, currency, method, description, purpose, state, provider_ref,
	COALESCE(checkout_url, ''), link_state, COALESCE(card_brand, ''), COALESCE(card_last4, ''), COALESCE(failure_code, ''),
	late_success, expires_at, next_reconcile_at, reconcile_attempts, created_at, updated_at, version, payment_method_id`

func scan(row pgx.Row) (ports.Intent, error) {
	var i ports.Intent
	err := row.Scan(&i.ID, &i.Owner, &i.OwnerRef, &i.Payer, &i.AmountMinor, &i.Currency, &i.Method, &i.Description, &i.Purpose, &i.State,
		&i.ProviderRef, &i.CheckoutURL, &i.LinkState, &i.CardBrand, &i.CardLast4, &i.FailureCode, &i.LateSuccess, &i.ExpiresAt,
		&i.NextReconcileAt, &i.ReconcileTries, &i.CreatedAt, &i.UpdatedAt, &i.Version, &i.PaymentMethodID)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, ports.ErrNotFound
	}
	return i, err
}

const refundCols = `id, intent_id, amount_minor, reason, requested_by, idempotency_key, state, attempts, COALESCE(failure_code, ''), created_at, updated_at`

func scanRefund(row pgx.Row) (ports.Refund, error) {
	var r ports.Refund
	err := row.Scan(&r.ID, &r.IntentID, &r.AmountMinor, &r.Reason, &r.RequestedBy, &r.Key, &r.State, &r.Attempts, &r.FailureCode, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ports.ErrNotFound
	}
	return r, err
}

// outbox writes the event of an intent (same transaction) on each channel,
// with the trace of the request that caused it (GL-ADR-051). The payload
// carries the payer, purpose and late flag Notification needs.
func (s *Store) outbox(ctx context.Context, tx pgx.Tx, eventType string, i ports.Intent, r *ports.Refund, now time.Time) error {
	body := map[string]any{
		"intent_id": i.ID, "owner": i.Owner, "owner_ref": i.OwnerRef, "payer_id": i.Payer, "amount_minor": i.AmountMinor,
		"currency": i.Currency, "method": i.Method, "purpose": i.Purpose, "state": i.State, "failure_code": i.FailureCode,
		"card_brand": i.CardBrand, "card_last4": i.CardLast4, "late": i.LateSuccess, "at": now.UTC().Format(time.RFC3339Nano),
	}
	if r != nil {
		body["refund"] = map[string]any{"id": r.ID, "state": r.State, "reason": r.Reason, "amount_minor": r.AmountMinor, "failure_code": r.FailureCode}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	channels := []string{"callback"}
	if s.Bus {
		channels = append(channels, "bus")
	}
	for _, ch := range channels {
		// next_attempt_at uses the database clock (its default now()), the
		// same clock the relay compares with.
		if _, err := tx.Exec(ctx, `INSERT INTO payment.outbox_events (event_id, aggregate_id, event_type, owner, occurred_at, payload, trace_parent, channel)
			VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8)`,
			uuid.Must(uuid.NewV7()), i.ID, eventType, i.Owner, now, payload, events.TraceParent(ctx), ch); err != nil {
			return err
		}
	}
	return nil
}

func history(ctx context.Context, tx pgx.Tx, id uuid.UUID, from, to, source, reason string, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO payment.intent_transitions (intent_id, from_state, to_state, source, reason, trace_parent, created_at)
		VALUES ($1, NULLIF($2, ''), $3, $4, NULLIF($5, ''), NULLIF($6, ''), $7)`, id, from, to, source, reason, events.TraceParent(ctx), now)
	return err
}

// Create inserts the intent with its history (and its event when it is
// already final, e.g. a card that succeeded or failed at once); an existing
// (owner, owner_ref) wins.
func (s *Store) Create(ctx context.Context, in ports.Intent, now time.Time) (ports.Intent, bool, error) {
	var out ports.Intent
	created := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `INSERT INTO payment.payment_intents (id, owner, owner_ref, payer_id, amount_minor, currency, method,
				description, purpose, state, card_brand, card_last4, failure_code, expires_at, next_reconcile_at, created_at, updated_at, payment_method_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), NULLIF($12, ''), NULLIF($13, ''), $14, $15, $16, $16, $17)
			ON CONFLICT (owner, owner_ref) DO NOTHING RETURNING `+cols,
			in.ID, in.Owner, in.OwnerRef, in.Payer, in.AmountMinor, in.Currency, in.Method, in.Description, in.Purpose, in.State,
			in.CardBrand, in.CardLast4, in.FailureCode, in.ExpiresAt, in.NextReconcileAt, now, in.PaymentMethodID)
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
		if err := history(ctx, tx, out.ID, "", out.State, payment.SourceAPI, out.FailureCode, now); err != nil {
			return err
		}
		if out.State != payment.StatePending {
			return s.outbox(ctx, tx, payment.EventType(out.State), out, nil, now)
		}
		return nil
	})
	return out, created, err
}

// Get reads one intent.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (ports.Intent, error) {
	return scan(s.Pool.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE id = $1`, id))
}

// ByOwnerRef reads the intent of an owner's record (uq_payment_intents_owner_ref).
func (s *Store) ByOwnerRef(ctx context.Context, owner, ref string) (ports.Intent, error) {
	return scan(s.Pool.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE owner = $1 AND owner_ref = $2`, owner, ref))
}

// ByOrderCode reads the intent of a PayOS order code (uq_payment_intents_provider_ref).
func (s *Store) ByOrderCode(ctx context.Context, code int64) (ports.Intent, error) {
	return scan(s.Pool.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE provider_ref = $1`, code))
}

// AttachLink stores the PayOS link of a PENDING intent.
func (s *Store) AttachLink(ctx context.Context, id uuid.UUID, ref int64, url string, next time.Time, now time.Time) (ports.Intent, error) {
	return scan(s.Pool.QueryRow(ctx, `UPDATE payment.payment_intents SET provider_ref = $2, checkout_url = $3, link_state = 'CREATED',
		next_reconcile_at = $4, updated_at = $5, version = version + 1 WHERE id = $1 AND state = 'PENDING' RETURNING `+cols, id, ref, url, next, now))
}

// MarkLinkUnknown records a link create that timed out.
func (s *Store) MarkLinkUnknown(ctx context.Context, id uuid.UUID, ref int64, next time.Time, now time.Time) (ports.Intent, error) {
	return scan(s.Pool.QueryRow(ctx, `UPDATE payment.payment_intents SET provider_ref = $2, link_state = 'UNKNOWN',
		next_reconcile_at = $3, updated_at = $4, version = version + 1 WHERE id = $1 AND state = 'PENDING' RETURNING `+cols, id, ref, next, now))
}

// Transition is a guarded state change (WHERE state = from) with its history
// and events in one transaction.
func (s *Store) Transition(ctx context.Context, id uuid.UUID, m ports.Move, now time.Time) (ports.Intent, bool, error) {
	if !payment.CanMove(m.From, m.To) {
		return ports.Intent{}, false, payment.ErrTransition
	}
	late := payment.LateSuccess(m.From, m.To)
	var out ports.Intent
	moved := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		out, err = scan(tx.QueryRow(ctx, `UPDATE payment.payment_intents SET state = $3, failure_code = NULLIF($4, ''),
			late_success = late_success OR $5, next_reconcile_at = $6, reconcile_attempts = 0,
			updated_at = $7, version = version + 1 WHERE id = $1 AND state = $2 RETURNING `+cols,
			id, m.From, m.To, m.Failure, late, m.Reconcile, now))
		if errors.Is(err, ports.ErrNotFound) {
			out, err = scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE id = $1`, id))
			return err
		}
		if err != nil {
			return err
		}
		moved = true
		reason := m.Reason
		if reason == "" {
			reason = m.Failure
		}
		if err := history(ctx, tx, id, m.From, m.To, m.Source, reason, now); err != nil {
			return err
		}
		return s.outbox(ctx, tx, payment.EventType(m.To), out, nil, now)
	})
	return out, moved, err
}

// Reschedule sets the next reconciliation of an intent.
func (s *Store) Reschedule(ctx context.Context, id uuid.UUID, next *time.Time, failed bool, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE payment.payment_intents SET next_reconcile_at = $2,
		reconcile_attempts = CASE WHEN $3 THEN reconcile_attempts + 1 ELSE 0 END, updated_at = $4 WHERE id = $1`, id, next, failed, now)
	return err
}

// DueReconcile claims due intents (idx_payment_intents_reconcile): each is
// pushed 2 minutes ahead so a second worker skips it while this one asks.
func (s *Store) DueReconcile(ctx context.Context, now time.Time, limit int) ([]ports.Intent, error) {
	rows, err := s.Pool.Query(ctx, `UPDATE payment.payment_intents SET next_reconcile_at = $1::timestamptz + interval '2 minutes'
		WHERE id IN (SELECT id FROM payment.payment_intents WHERE next_reconcile_at <= $1
			ORDER BY next_reconcile_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING `+cols, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.Intent, error) { return scan(r) })
}

// RequestRefund records a refund once per (intent, key) under the intent's
// lock; a live refund is returned for any other key.
func (s *Store) RequestRefund(ctx context.Context, r ports.Refund, now time.Time) (ports.Refund, bool, error) {
	var out ports.Refund
	created := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var state string
		if err := tx.QueryRow(ctx, `SELECT state FROM payment.payment_intents WHERE id = $1 FOR UPDATE`, r.IntentID).Scan(&state); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrNotFound
			}
			return err
		}
		var err error
		out, err = scanRefund(tx.QueryRow(ctx, `SELECT `+refundCols+` FROM payment.refunds WHERE intent_id = $1 AND idempotency_key = $2`, r.IntentID, r.Key))
		if err == nil || !errors.Is(err, ports.ErrNotFound) {
			return err
		}
		out, err = scanRefund(tx.QueryRow(ctx, `SELECT `+refundCols+` FROM payment.refunds WHERE intent_id = $1 AND state IN ('PENDING', 'SUCCEEDED')`, r.IntentID))
		if err == nil || !errors.Is(err, ports.ErrNotFound) {
			return err
		}
		if state != payment.StateSucceeded {
			return ports.ErrConflict
		}
		out, err = scanRefund(tx.QueryRow(ctx, `INSERT INTO payment.refunds (id, intent_id, amount_minor, reason, requested_by, idempotency_key,
				created_at, updated_at, next_attempt_at)
			SELECT $1, id, amount_minor, $3, $4, $5, $6, $6, $6 FROM payment.payment_intents WHERE id = $2 RETURNING `+refundCols,
			r.ID, r.IntentID, r.Reason, r.RequestedBy, r.Key, now))
		created = err == nil
		if err != nil {
			return err
		}
		return opskit.AuditTx(ctx, tx, map[string]any{"refund_id": out.ID, "reason": out.Reason, "amount_minor": out.AmountMinor})
	})
	return out, created, err
}

// LiveRefund is the intent's newest refund (nil when none).
func (s *Store) LiveRefund(ctx context.Context, intent uuid.UUID) (*ports.Refund, error) {
	r, err := scanRefund(s.Pool.QueryRow(ctx, `SELECT `+refundCols+` FROM payment.refunds WHERE intent_id = $1 ORDER BY created_at DESC LIMIT 1`, intent))
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	return &r, err
}

// DueRefunds claims PENDING refunds (idx_refunds_due), pushed a minute ahead.
func (s *Store) DueRefunds(ctx context.Context, now time.Time, limit int) ([]ports.Refund, error) {
	rows, err := s.Pool.Query(ctx, `UPDATE payment.refunds SET next_attempt_at = $1::timestamptz + interval '1 minute'
		WHERE id IN (SELECT id FROM payment.refunds WHERE state = 'PENDING' AND next_attempt_at <= $1
			ORDER BY next_attempt_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING `+refundCols, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.Refund, error) { return scanRefund(r) })
}

// SettleRefund marks the refund SUCCEEDED and its intent REFUNDED with the
// event (one transaction); a refund already settled returns the intent.
func (s *Store) SettleRefund(ctx context.Context, id uuid.UUID, providerRef string, now time.Time) (ports.Intent, error) {
	var out ports.Intent
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := scanRefund(tx.QueryRow(ctx, `UPDATE payment.refunds SET state = 'SUCCEEDED', provider_ref = NULLIF($2, ''), failure_code = NULL,
			updated_at = $3, version = version + 1 WHERE id = $1 AND state = 'PENDING' RETURNING `+refundCols, id, providerRef, now))
		if errors.Is(err, ports.ErrNotFound) {
			out, err = scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE id = (SELECT intent_id FROM payment.refunds WHERE id = $1)`, id))
			return err
		}
		if err != nil {
			return err
		}
		out, err = scan(tx.QueryRow(ctx, `UPDATE payment.payment_intents SET state = 'REFUNDED', next_reconcile_at = NULL,
			updated_at = $2, version = version + 1 WHERE id = $1 AND state = 'SUCCEEDED' RETURNING `+cols, r.IntentID, now))
		if errors.Is(err, ports.ErrNotFound) {
			out, err = scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE id = $1`, r.IntentID))
			return err
		}
		if err != nil {
			return err
		}
		if err := history(ctx, tx, out.ID, payment.StateSucceeded, payment.StateRefunded, payment.SourceRefund, r.Reason, now); err != nil {
			return err
		}
		return s.outbox(ctx, tx, payment.EventType(payment.StateRefunded), out, &r, now)
	})
	return out, err
}

// RefundAttemptFailed counts a failed provider call; at max the refund is
// FAILED and payment.refund_failed is written for the owner and the alert.
func (s *Store) RefundAttemptFailed(ctx context.Context, id uuid.UUID, code string, max int, now time.Time) (ports.Refund, error) {
	var out ports.Refund
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		out, err = scanRefund(tx.QueryRow(ctx, `UPDATE payment.refunds SET attempts = attempts + 1, failure_code = $2,
			state = CASE WHEN attempts + 1 >= $3 THEN 'FAILED' ELSE state END,
			next_attempt_at = $4::timestamptz + make_interval(secs => least(300, 5 * power(2, least(attempts, 6)))),
			updated_at = $4, version = version + 1 WHERE id = $1 AND state = 'PENDING' RETURNING `+refundCols, id, code, max, now))
		if err != nil || out.State != payment.RefundFailed {
			if errors.Is(err, ports.ErrNotFound) {
				out, err = scanRefund(tx.QueryRow(ctx, `SELECT `+refundCols+` FROM payment.refunds WHERE id = $1`, id))
			}
			return err
		}
		it, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE id = $1`, out.IntentID))
		if err != nil {
			return err
		}
		return s.outbox(ctx, tx, payment.EventRefundFailed, it, &out, now)
	})
	return out, err
}

// SettleRefundManually marks a PENDING or FAILED refund SUCCEEDED with the
// operator's bank reference and the intent REFUNDED, in one transaction with
// the history row and the event. A refund already SUCCEEDED returns the
// intent (idempotent); ErrConflict when another refund of the intent is live.
func (s *Store) SettleRefundManually(ctx context.Context, id uuid.UUID, operator, bankRef string, now time.Time) (ports.Intent, error) {
	var out ports.Intent
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		r, err := scanRefund(tx.QueryRow(ctx, `UPDATE payment.refunds SET state = 'SUCCEEDED', provider_ref = 'MANUAL:' || $2,
			failure_code = NULL, requested_by = requested_by || ' settled-by:' || $3, updated_at = $4, version = version + 1
			WHERE id = $1 AND state IN ('PENDING', 'FAILED') RETURNING `+refundCols, id, bankRef, operator, now))
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return ports.ErrConflict
		}
		if errors.Is(err, ports.ErrNotFound) {
			var state string
			if qerr := tx.QueryRow(ctx, `SELECT state FROM payment.refunds WHERE id = $1`, id).Scan(&state); qerr != nil {
				if errors.Is(qerr, pgx.ErrNoRows) {
					return ports.ErrNotFound
				}
				return qerr
			}
			out, err = scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE id = (SELECT intent_id FROM payment.refunds WHERE id = $1)`, id))
			return err
		}
		if err != nil {
			return err
		}
		out, err = scan(tx.QueryRow(ctx, `UPDATE payment.payment_intents SET state = 'REFUNDED', next_reconcile_at = NULL,
			updated_at = $2, version = version + 1 WHERE id = $1 AND state = 'SUCCEEDED' RETURNING `+cols, r.IntentID, now))
		if errors.Is(err, ports.ErrNotFound) {
			out, err = scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM payment.payment_intents WHERE id = $1`, r.IntentID))
			return err
		}
		if err != nil {
			return err
		}
		if err := history(ctx, tx, out.ID, payment.StateSucceeded, payment.StateRefunded, payment.SourceOperator, r.Reason, now); err != nil {
			return err
		}
		// The operator's audit row: never the whole bank reference.
		if err := opskit.AuditTx(ctx, tx, map[string]any{"intent_id": out.ID, "amount_minor": r.AmountMinor,
			"bank_reference_last4": bankRef[max(0, len(bankRef)-4):]}); err != nil {
			return err
		}
		return s.outbox(ctx, tx, payment.EventType(payment.StateRefunded), out, &r, now)
	})
	return out, err
}

// RetryRefund puts a FAILED refund back to PENDING (operator); ErrConflict
// when another live refund exists.
func (s *Store) RetryRefund(ctx context.Context, id uuid.UUID, operator string, now time.Time) (ports.Refund, error) {
	var r ports.Refund
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		if r, err = scanRefund(tx.QueryRow(ctx, `UPDATE payment.refunds SET state = 'PENDING', attempts = 0, next_attempt_at = $2,
		requested_by = requested_by || ' retried-by:' || $3, updated_at = $2, version = version + 1
		WHERE id = $1 AND state = 'FAILED' RETURNING `+refundCols, id, now, operator)); err != nil {
			return err
		}
		return opskit.AuditTx(ctx, tx, map[string]any{"intent_id": r.IntentID, "amount_minor": r.AmountMinor})
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return r, ports.ErrConflict
	}
	if errors.Is(err, ports.ErrNotFound) {
		if _, err := scanRefund(s.Pool.QueryRow(ctx, `SELECT `+refundCols+` FROM payment.refunds WHERE id = $1`, id)); err != nil {
			return r, err
		}
		return r, ports.ErrConflict // not FAILED: nothing to retry
	}
	return r, err
}

// SaveProviderEvent stores a verified webhook once (uq_provider_events).
func (s *Store) SaveProviderEvent(ctx context.Context, e ports.ProviderEvent, now time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `INSERT INTO payment.provider_events (id, provider, provider_event_id, order_code, paid, amount_minor, payload, received_at, next_attempt_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8) ON CONFLICT (provider, provider_event_id) DO NOTHING`,
		e.ID, e.Provider, e.EventID, e.OrderCode, e.Paid, e.AmountMinor, e.Payload, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 0, nil
}

// DueProviderEvents claims unprocessed webhooks (idx_provider_events_due).
func (s *Store) DueProviderEvents(ctx context.Context, now time.Time, limit int) ([]ports.ProviderEvent, error) {
	rows, err := s.Pool.Query(ctx, `UPDATE payment.provider_events SET next_attempt_at = $1::timestamptz + interval '1 minute'
		WHERE id IN (SELECT id FROM payment.provider_events WHERE processed_at IS NULL AND next_attempt_at <= $1
			ORDER BY next_attempt_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		RETURNING id, provider, provider_event_id, order_code, paid, amount_minor, payload, attempts`, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.ProviderEvent, error) {
		var e ports.ProviderEvent
		err := r.Scan(&e.ID, &e.Provider, &e.EventID, &e.OrderCode, &e.Paid, &e.AmountMinor, &e.Payload, &e.Attempts)
		return e, err
	})
}

// FinishProviderEvent records how a webhook was applied.
func (s *Store) FinishProviderEvent(ctx context.Context, id uuid.UUID, outcome string, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE payment.provider_events SET processed_at = $2, outcome = $3 WHERE id = $1`, id, now, outcome)
	return err
}

// RetryProviderEvent backs a webhook off after a failed apply.
func (s *Store) RetryProviderEvent(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE payment.provider_events SET attempts = attempts + 1,
		next_attempt_at = $2::timestamptz + make_interval(secs => least(300, 2 * power(2, least(attempts, 7)))) WHERE id = $1`, id, now)
	return err
}

// RecordCall implements payos.CallLog (best effort: a failed insert is logged).
func (s *Store) RecordCall(ctx context.Context, provider string, c payos.Call) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var status *int
	if c.HTTPStatus != 0 {
		status = &c.HTTPStatus
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO payment.provider_calls (provider, op, order_code, http_status, latency_ms, outcome, detail)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))`, provider, c.Op, c.OrderCode, status, int(c.Latency.Milliseconds()), c.Outcome, c.Detail); err != nil {
		obs.Logf(ctx, "payment: record provider call: %v", err)
	}
}

// Gauges are the worker's alert inputs.
type Gauges struct {
	Unresolved, LateUnrefunded, RefundsFailed, DeadLetters int
	// OutboxOldest / WebhookOldest: seconds the oldest pending row has waited.
	OutboxOldest, WebhookOldest float64
}

// ReadGauges counts what the alert rules watch.
func (s *Store) ReadGauges(ctx context.Context, now time.Time) (Gauges, error) {
	var g Gauges
	grace := now.Add(-payment.UnreachableGrace)
	err := s.Pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM payment.payment_intents WHERE next_reconcile_at IS NOT NULL
			AND ((state = 'PENDING' AND expires_at < $2) OR failure_code = 'PSP_UNREACHABLE')),
		(SELECT count(*) FROM payment.payment_intents WHERE late_success AND state = 'SUCCEEDED' AND updated_at < $1::timestamptz - interval '1 hour'),
		(SELECT count(*) FROM payment.refunds WHERE state = 'FAILED'),
		(SELECT count(*) FROM payment.outbox_events WHERE published_at IS NULL AND failure_code = 'dead_letter'),
		coalesce((SELECT extract(epoch FROM $1::timestamptz - min(created_at)) FROM payment.outbox_events
			WHERE published_at IS NULL AND next_attempt_at < 'infinity'), 0),
		coalesce((SELECT extract(epoch FROM $1::timestamptz - min(received_at)) FROM payment.provider_events WHERE processed_at IS NULL), 0)`,
		now, grace).Scan(&g.Unresolved, &g.LateUnrefunded, &g.RefundsFailed, &g.DeadLetters, &g.OutboxOldest, &g.WebhookOldest)
	return g, err
}

// DeadLetter is an outbox event that gave up.
type DeadLetter struct {
	EventID   uuid.UUID `json:"event_id"`
	EventType string    `json:"event_type"`
	Owner     string    `json:"owner"`
	Channel   string    `json:"channel"`
	Attempts  int       `json:"attempts"`
	CreatedAt time.Time `json:"created_at"`
}

// DeadLetters lists dead letters, oldest first.
func (s *Store) DeadLetters(ctx context.Context, limit int) ([]DeadLetter, error) {
	rows, err := s.Pool.Query(ctx, `SELECT event_id, event_type, owner, channel, attempts, created_at FROM payment.outbox_events
		WHERE published_at IS NULL AND failure_code = 'dead_letter' ORDER BY created_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DeadLetter, error) {
		var d DeadLetter
		err := r.Scan(&d.EventID, &d.EventType, &d.Owner, &d.Channel, &d.Attempts, &d.CreatedAt)
		return d, err
	})
}

// ReplayDeadLetters makes the given dead letters due again.
func (s *Store) ReplayDeadLetters(ctx context.Context, ids []uuid.UUID) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE payment.outbox_events SET attempts = 0, failure_code = NULL, next_attempt_at = now()
		WHERE event_id = ANY($1) AND published_at IS NULL AND failure_code = 'dead_letter'`, ids)
	return tag.RowsAffected(), err
}
