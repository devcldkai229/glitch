package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Account erasure (identity.user.deletion_started), in batches of
// erasureBatch rows per short transaction:
//  1. the user's own inbox (deliveries cascade), by idx_notifications_inbox;
//  2. previews of others' notifications whose actor is the user, and the
//     matching message_states previews, by idx_notifications_actor_message;
//  3. preferences and push devices (tickets cascade), then the saga answer
//     notification.user_erasure_completed.
const erasureBatch = 1000

const (
	eraseInboxSQL = `
		WITH d AS (
		    DELETE FROM notification.notifications
		     WHERE id IN (SELECT id FROM notification.notifications WHERE recipient_user_id = $1 LIMIT $2)
		    RETURNING 1
		)
		SELECT count(*) FROM d`

	scrubActorSQL = `
		WITH pick AS (
		    SELECT id, object_id FROM notification.notifications
		     WHERE actor_user_id = $1 AND object_type = 'message' AND body_preview IS NOT NULL
		     LIMIT $2
		), upd AS (
		    UPDATE notification.notifications n
		       SET body_preview = NULL, version = n.version + 1, updated_at = $3
		      FROM pick WHERE n.id = pick.id
		    RETURNING 1
		), st AS (
		    UPDATE notification.message_states s
		       SET preview = NULL, deleted = true, updated_at = $3
		     WHERE s.message_id IN (SELECT object_id FROM pick WHERE object_id IS NOT NULL)
		    RETURNING 1
		)
		SELECT (SELECT count(*) FROM upd), (SELECT count(*) FROM st)`

	finishErasureSQL = `
		WITH p AS (
		    DELETE FROM notification.notification_preferences WHERE user_id = $1 RETURNING 1
		), pd AS (
		    DELETE FROM notification.push_devices WHERE user_id = $1 RETURNING 1
		), ob AS (
		    INSERT INTO notification.outbox_events (event_id, aggregate_type, aggregate_id, event_type,
		        schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    VALUES ($3, 'user', $1, 'notification.user_erasure_completed', 1, $4, $4,
		            jsonb_build_object('user_id', $1::uuid, 'request_id', $2::uuid, 'service', 'notification'), $4, $5)
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('notification_outbox', '') FROM ob LIMIT 1
		)
		SELECT (SELECT count(*) FROM p) + (SELECT count(*) FROM pd), (SELECT count(*) FROM n)`
)

// EraseUserStep implements ports.Store: one batch per call; done=true once
// the completion event is written.
func (s *Store) EraseUserStep(ctx context.Context, userID, requestID uuid.UUID, now time.Time) (bool, error) {
	var deleted int64
	if err := s.pool.QueryRow(ctx, eraseInboxSQL, userID, erasureBatch).Scan(&deleted); err != nil {
		return false, fmt.Errorf("postgres: erase inbox: %w", err)
	}
	if deleted == erasureBatch {
		return false, nil
	}
	var scrubbed, states int64
	if err := s.pool.QueryRow(ctx, scrubActorSQL, userID, erasureBatch, now).Scan(&scrubbed, &states); err != nil {
		return false, fmt.Errorf("postgres: scrub actor previews: %w", err)
	}
	if scrubbed == erasureBatch {
		return false, nil
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var p, n int64
		return tx.QueryRow(ctx, finishErasureSQL, userID, requestID, uuid.Must(uuid.NewV7()), now, traceOf(ctx)).Scan(&p, &n)
	})
	if err != nil {
		return false, fmt.Errorf("postgres: finish erasure: %w", err)
	}
	return true, nil
}
