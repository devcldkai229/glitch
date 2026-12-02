package postgres

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Exported so integration tests EXPLAIN the exact statements.
const (
	// PinLockSQL serializes pins of ONE channel for the rest of the implicit
	// transaction, so the 50-pin cap is exact (no count/insert race) while pins in
	// other channels never wait. Released automatically at the end of the batch.
	PinLockSQL = `SELECT pg_advisory_xact_lock(hashtextextended('messaging.pins:' || $1::text, 0))`

	// PinSQL (#18): message by PK + channel, cap counted on the channel's pins
	// (index-only, bounded by LIMIT), insert guarded by uq_message_pins_channel_message,
	// messages.pinned_at set (version untouched so an author's If-Match edit is not
	// invalidated; pinned_at is not indexed → HOT), outbox message.pinned.
	PinSQL = `
		WITH m AS (
		    SELECT id, channel_seq FROM messaging.messages
		    WHERE id = $2 AND channel_id = $1 AND status = 'ACTIVE'
		), existing AS (
		    SELECT 1 FROM messaging.message_pins WHERE channel_id = $1 AND message_id = $2
		), cap AS (
		    SELECT count(*) AS n FROM (
		        SELECT 1 FROM messaging.message_pins WHERE channel_id = $1 LIMIT $6) q
		), p AS (
		    INSERT INTO messaging.message_pins (id, channel_id, message_id, pinned_by_user_id, pinned_at, created_at, updated_at)
		    SELECT $3, $1, m.id, $4, $5, $5, $5
		    FROM m, cap
		    WHERE cap.n < $6 AND NOT EXISTS (SELECT 1 FROM existing)
		    ON CONFLICT (channel_id, message_id) DO NOTHING
		    RETURNING message_id
		), u AS (
		    -- Re-checked on the locked row: a delete that committed while this
		    -- statement waited must not get pinned_at (assert below rolls back the pin).
		    UPDATE messaging.messages SET pinned_at = $5
		     WHERE id IN (SELECT message_id FROM p) AND status = 'ACTIVE'
		    RETURNING id, channel_seq
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $7, 'message', u.id, NULL, 'message.pinned', 1, $5, $5,
		           jsonb_build_object('id', u.id, 'channel_id', $1::uuid, 'seq', u.channel_seq,
		               'pinned_by', $4::uuid, 'pinned_at', $5::timestamptz), $5, $8::text
		    FROM u
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob
		)
		SELECT (SELECT count(*) FROM m), EXISTS (SELECT 1 FROM existing), (SELECT n FROM cap),
		       (SELECT count(*) FROM u), (SELECT count(*) FROM n),
		       messaging.assert_true((SELECT count(*) FROM p) = (SELECT count(*) FROM u), 'MESSAGE_DELETED')`

	// UnpinSQL (#19): delete by uq_message_pins_channel_message, clear pinned_at,
	// outbox message.unpinned only when a pin was removed (idempotent).
	UnpinSQL = `
		WITH p AS (
		    DELETE FROM messaging.message_pins WHERE channel_id = $1 AND message_id = $2
		    RETURNING message_id
		), u AS (
		    UPDATE messaging.messages SET pinned_at = NULL
		     WHERE id IN (SELECT message_id FROM p) AND channel_id = $1
		    RETURNING id, channel_seq
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $3, 'message', u.id, NULL, 'message.unpinned', 1, $4, $4,
		           jsonb_build_object('id', u.id, 'channel_id', $1::uuid, 'seq', u.channel_seq,
		               'unpinned_by', $5::uuid), $4, $6::text
		    FROM u
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob
		)
		SELECT (SELECT count(*) FROM p), (SELECT count(*) FROM n)`

	// pinRowLimit bounds #20 (the cap is 50, so this is the whole list).
	pinRowLimit = 50
)

// ListPinsSQL (#20): idx_message_pins_channel_pinned (channel_id, pinned_at DESC)
// in index order, messages by PK. No Sort, ≤ 50 rows.
var ListPinsSQL = `
	SELECT p.pinned_at, p.pinned_by_user_id, ` + qualifiedMessageCols("m") + `
	FROM messaging.message_pins p
	JOIN messaging.messages m ON m.id = p.message_id
	WHERE p.channel_id = $1
	ORDER BY p.pinned_at DESC
	LIMIT $2`

// PinRepo implements ports.PinRepository.
type PinRepo struct{ pool *pgxpool.Pool }

// NewPinRepo constructs a PinRepo.
func NewPinRepo(pool *pgxpool.Pool) *PinRepo { return &PinRepo{pool: pool} }

var _ ports.PinRepository = (*PinRepo)(nil)

// Pin implements ports.PinRepository (lock + statement, one implicit-tx batch).
func (r *PinRepo) Pin(ctx context.Context, in ports.PinInput) (ports.PinOutcome, error) {
	batch := &pgx.Batch{}
	batch.Queue(PinLockSQL, in.ChannelID)
	batch.Queue(PinSQL, in.ChannelID, in.MessageID, in.PinID, in.UserID, in.Now, in.Max, in.OutboxEventID, traceOf(ctx))
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	if _, err := br.Exec(); err != nil {
		return ports.PinOutcome{}, err
	}
	var found, notified, changed int64
	var existing bool
	var count int64
	if err := br.QueryRow().Scan(&found, &existing, &count, &changed, &notified, nil); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == assertSQLState && pgErr.Message == "MESSAGE_DELETED" {
			return ports.PinOutcome{}, nil // deleted while we waited: same as not found
		}
		return ports.PinOutcome{}, err
	}
	return ports.PinOutcome{
		MessageFound: found == 1,
		LimitReached: found == 1 && !existing && changed == 0 && count >= int64(in.Max),
		Changed:      changed == 1,
	}, nil
}

// Unpin implements ports.PinRepository.
func (r *PinRepo) Unpin(ctx context.Context, in ports.PinInput) (ports.PinOutcome, error) {
	var removed, notified int64
	if err := r.pool.QueryRow(ctx, UnpinSQL, in.ChannelID, in.MessageID, in.OutboxEventID, in.Now, in.UserID, traceOf(ctx)).
		Scan(&removed, &notified); err != nil {
		return ports.PinOutcome{}, err
	}
	return ports.PinOutcome{MessageFound: true, Changed: removed == 1}, nil
}

// ListPins implements ports.PinRepository.
func (r *PinRepo) ListPins(ctx context.Context, channelID uuid.UUID, limit int) ([]ports.PinnedMessage, error) {
	if limit <= 0 || limit > pinRowLimit {
		limit = pinRowLimit
	}
	rows, err := r.pool.Query(ctx, ListPinsSQL, channelID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.PinnedMessage{}
	for rows.Next() {
		var pm ports.PinnedMessage
		m, err := scanMessage(rows, &pm.PinnedAt, &pm.PinnedBy)
		if err != nil {
			return nil, err
		}
		pm.Message = m
		out = append(out, pm)
	}
	return out, rows.Err()
}
