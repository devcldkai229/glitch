package relay

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/devcldkai229/glitch/services/commerce/internal/platform/obs"
)

// MaxAttempts: an event that failed this many deliveries becomes a dead
// letter (failure_code dead_letter, never retried) until replayed.
const MaxAttempts = 10

var (
	published = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "outbox_published_total", Help: "Outbox events delivered, by type.",
	}, []string{"service", "event_type"})
	publishFailures = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "outbox_publish_failures_total", Help: "Failed deliveries, by type.",
	}, []string{"service", "event_type"})
	outboxLag = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "outbox_oldest_pending_seconds", Help: "Age of the oldest undelivered (not dead) event.", ConstLabels: prometheus.Labels{"service": "commerce"},
	})
	deadLetters = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "outbox_dead_letters", Help: "Events that exhausted their retries.", ConstLabels: prometheus.Labels{"service": "commerce"},
	})
	reconcileMismatches = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "ledger_reconcile_mismatched_accounts", Help: "Wallets whose cache differs from their entries (last run).", ConstLabels: prometheus.Labels{"service": "commerce"},
	})
	reconcileImbalance = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "ledger_reconcile_imbalance_units", Help: "Sum of all entries (must be 0) at the last run.", ConstLabels: prometheus.Labels{"service": "commerce"},
	})
	// WindowsClosed counts leaderboard windows closed by the relay (GL-ADR-047).
	WindowsClosed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "leaderboard_windows_closed_total", Help: "Leaderboard windows closed (or close errors).", ConstLabels: prometheus.Labels{"service": "commerce"},
	}, []string{"outcome"})
)

func init() {
	obs.Registry.MustRegister(published, publishFailures, outboxLag, deadLetters, reconcileMismatches, reconcileImbalance, WindowsClosed)
}

// RecordReconcile exports the last ledger reconciliation.
func RecordReconcile(mismatches int, imbalance int64) {
	reconcileMismatches.Set(float64(mismatches))
	reconcileImbalance.Set(float64(imbalance))
}

// Observe refreshes the outbox lag and dead-letter gauges (both read the
// partial index idx_commerce_outbox_due: only undelivered rows).
func (r *Relay) Observe(ctx context.Context) error {
	var lag float64
	var dead int64
	err := r.Pool.QueryRow(ctx, `SELECT
			COALESCE(EXTRACT(EPOCH FROM now() - min(created_at) FILTER (WHERE failure_code IS DISTINCT FROM 'dead_letter')), 0),
			count(*) FILTER (WHERE failure_code = 'dead_letter')
		FROM commerce.outbox_events WHERE published_at IS NULL`).Scan(&lag, &dead)
	if err != nil {
		return err
	}
	outboxLag.Set(lag)
	deadLetters.Set(float64(dead))
	return nil
}

// DeadLetter is one event that exhausted its retries.
type DeadLetter struct {
	EventID   uuid.UUID `json:"event_id"`
	EventType string    `json:"event_type"`
	Attempts  int       `json:"attempts"`
	CreatedAt time.Time `json:"created_at"`
}

// DeadLetters lists dead letters, oldest first (payloads are not exposed).
func DeadLetters(ctx context.Context, pool *pgxpool.Pool, limit int) ([]DeadLetter, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := pool.Query(ctx, `SELECT event_id, event_type, attempts, created_at FROM commerce.outbox_events
		WHERE published_at IS NULL AND failure_code = 'dead_letter' ORDER BY created_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DeadLetter])
}

// Replay puts dead letters back in the queue (all when ids is empty) with a
// fresh retry budget; returns how many.
func Replay(ctx context.Context, pool *pgxpool.Pool, ids []uuid.UUID) (int64, error) {
	tag, err := pool.Exec(ctx, `UPDATE commerce.outbox_events SET attempts = 0, failure_code = NULL, next_attempt_at = now()
		WHERE published_at IS NULL AND failure_code = 'dead_letter' AND ($1::uuid[] IS NULL OR cardinality($1::uuid[]) = 0 OR event_id = ANY($1))`, ids)
	return tag.RowsAffected(), err
}
