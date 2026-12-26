package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// WriteErasureCompleted writes subscription.user_erasure_completed (the
// account erasure saga answer) and wakes the relay.
func (s *Store) WriteErasureCompleted(ctx context.Context, userID, requestID uuid.UUID, now time.Time) error {
	var n, notified int64
	err := s.pool.QueryRow(ctx, `
		WITH ob AS (
		    INSERT INTO subscription.outbox_events (event_id, aggregate_type, aggregate_id, event_type,
		        schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    VALUES ($1, 'user', $2, 'subscription.user_erasure_completed', 1, $4, $4,
		            jsonb_build_object('user_id', $2::uuid, 'request_id', $3::uuid, 'service', 'subscription'), $4, $5)
		    RETURNING 1
		)
		SELECT count(*), (SELECT count(*) FROM (SELECT pg_notify('subscription_outbox', '') FROM ob LIMIT 1) x) FROM ob`,
		uuid.Must(uuid.NewV7()), userID, requestID, now, traceOf(ctx)).Scan(&n, &notified)
	if err != nil {
		return fmt.Errorf("postgres: erasure completion: %w", err)
	}
	return nil
}
