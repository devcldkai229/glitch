package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AdvanceReadCursorSQL is #21 as ONE statement (1 RTT, atomic):
//   - s:  clamp the requested seq to channel_sequences.last_seq (uq channel_id), so
//     unread = last_seq - last_read_seq can never go negative;
//   - up: upsert on uq_read_cursors_user_channel, only forward. No indexed column
//     changes (00007 dropped the last_read_seq index, fillfactor 80) → HOT update;
//   - ob/n: outbox row + relay NOTIFY only when the cursor actually moved.
//
// read_cursor.advanced routes to rt:user:{aggregate_id}, so aggregate_id = user_id
// and the payload carries channel_id (relay.BuildEnvelope requires it).
const AdvanceReadCursorSQL = `
WITH s AS (
    SELECT LEAST($4::bigint, COALESCE(
        (SELECT last_seq FROM messaging.channel_sequences WHERE channel_id = $3), 0)) AS seq
), up AS (
    INSERT INTO messaging.read_cursors (id, user_id, channel_id, last_read_seq, read_at, device_sync_version)
    SELECT $1, $2, $3, s.seq, $6, 1 FROM s WHERE s.seq > 0
    ON CONFLICT (user_id, channel_id) DO UPDATE
       SET last_read_seq = EXCLUDED.last_read_seq,
           read_at = EXCLUDED.read_at,
           device_sync_version = messaging.read_cursors.device_sync_version + 1,
           updated_at = EXCLUDED.read_at,
           version = messaging.read_cursors.version + 1
     WHERE messaging.read_cursors.last_read_seq < EXCLUDED.last_read_seq
    RETURNING last_read_seq, device_sync_version
), ob AS (
    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
    SELECT $5, 'read_cursor', $2, up.device_sync_version, 'read_cursor.advanced', 1, $6, $6,
           jsonb_build_object('user_id', $2::uuid, 'channel_id', $3::uuid,
                              'last_read_seq', up.last_read_seq, 'device_sync_version', up.device_sync_version),
           $6, $7::text
    FROM up
    RETURNING 1
), n AS (
    SELECT pg_notify('messaging_outbox', '') FROM ob
)
SELECT up.last_read_seq, (SELECT count(*) FROM n) FROM up`

// Read-state lookups (#22): both are range probes on unique indexes.
const (
	ReadStatesSequencesSQL = `
		SELECT channel_id, last_seq, updated_at_source FROM messaging.channel_sequences
		WHERE channel_id = ANY($1)`
	ReadStatesCursorsSQL = `
		SELECT channel_id, last_read_seq FROM messaging.read_cursors
		WHERE user_id = $2 AND channel_id = ANY($1)`
)

// ReadStateRepo implements ports.ReadStateRepository.
type ReadStateRepo struct {
	pool *pgxpool.Pool
}

// NewReadStateRepo constructs a ReadStateRepo.
func NewReadStateRepo(pool *pgxpool.Pool) *ReadStateRepo { return &ReadStateRepo{pool: pool} }

var _ ports.ReadStateRepository = (*ReadStateRepo)(nil)

// AdvanceReadCursor implements ports.ReadStateRepository.
func (r *ReadStateRepo) AdvanceReadCursor(ctx context.Context, in ports.AdvanceCursorInput) (bool, int64, error) {
	var last, notified int64
	err := r.pool.QueryRow(ctx, AdvanceReadCursorSQL,
		in.CursorID, in.UserID, in.ChannelID, in.Seq, in.OutboxEventID, in.Now, traceOf(ctx)).Scan(&last, &notified)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	return true, last, nil
}

// QueryReadStates implements ports.ReadStateRepository with one pgx.Batch (1 RTT).
func (r *ReadStateRepo) QueryReadStates(ctx context.Context, userID uuid.UUID, channelIDs []uuid.UUID) ([]ports.ReadState, error) {
	if len(channelIDs) == 0 {
		return []ports.ReadState{}, nil
	}
	batch := &pgx.Batch{}
	batch.Queue(ReadStatesSequencesSQL, channelIDs)
	batch.Queue(ReadStatesCursorsSQL, channelIDs, userID)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	states := make(map[uuid.UUID]*ports.ReadState, len(channelIDs))
	out := make([]ports.ReadState, len(channelIDs))
	for i, id := range channelIDs {
		out[i].ChannelID = id
		states[id] = &out[i]
	}

	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var seq int64
		var at *time.Time
		if err := rows.Scan(&id, &seq, &at); err != nil {
			rows.Close()
			return nil, err
		}
		if s := states[id]; s != nil {
			s.LastSeq = seq
			if at != nil {
				s.LastActivityAt = at
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = br.Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var seq int64
		if err := rows.Scan(&id, &seq); err != nil {
			return nil, err
		}
		if s := states[id]; s != nil {
			s.LastReadSeq = seq
		}
	}
	return out, rows.Err()
}
