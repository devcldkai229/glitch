package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// M3 statements (messaging-api-plan §3.2 #12, §3.7 #26–#28, D-M5).
//
// Every tombstone path (#7 user/mod delete, #28 account deletion, retention)
// runs two statements in one transaction:
//  1. the tombstone itself: rows locked FOR NO KEY UPDATE (FK checks of replies,
//     reactions and pins only need KEY SHARE, so they are not blocked), the
//     body cleared, attachment assets queued for purge, one message.deleted
//     event per message, relay NOTIFY;
//  2. TombstoneCleanupSQL with a fresh READ COMMITTED snapshot: revision bodies
//     wiped, pins removed, bodies scrubbed from unpublished events. Statement 1
//     cannot do this: a concurrent edit or pin that committed while statement 1
//     waited for the row lock is invisible to its snapshot.
//
// Row locks are always taken in (channel_id, channel_seq) order, so #28 and
// retention working on the same channel cannot deadlock.
const (
	// LastSeqsSQL (#26): one probe of UNIQUE(channel_id) per id. Channels that
	// never received a message have no row and are omitted.
	LastSeqsSQL = `
		SELECT channel_id, last_seq, updated_at_source
		FROM messaging.channel_sequences WHERE channel_id = ANY($1)`

	// BatchGetSQL (#27): PK probes. Caller rechecks ACL (plan §3.7).
	BatchGetSQL = `SELECT ` + messageSelectCols + ` FROM messaging.messages WHERE id = ANY($1)`

	// RangeSQL is one keyset page of a channel (Search indexing). Access path:
	// uq_messages_channel_seq (channel_id, channel_seq), already in seq order.
	RangeSQL = `SELECT ` + messageSelectCols + ` FROM messaging.messages
		WHERE channel_id = $1 AND channel_seq > $2 AND ($3::bigint IS NULL OR channel_seq < $3)
		ORDER BY channel_seq LIMIT $4`

	// contentDeletionTail continues a WITH whose `pick` holds one keyset page of
	// the author's messages (id, created_at): lock in channel order, tombstone,
	// purge, events, read cursors. $1 = user, $5 = now, $6 = event ids.
	contentDeletionTail = `, v AS (
		    SELECT id, channel_id, community_id, channel_seq, pinned_at, status
		    FROM messaging.messages
		    WHERE id IN (SELECT id FROM pick)
		    ORDER BY channel_id, channel_seq
		    FOR NO KEY UPDATE
		), upd AS (
		    UPDATE messaging.messages m
		       SET status = 'DELETED', body_text = NULL, deleted_at = $5, delete_reason = 'ACCOUNT_DELETION',
		           pinned_at = NULL, version = m.version + 1, updated_at = $5
		      FROM v
		     WHERE m.id = v.id AND m.status <> 'DELETED'
		    RETURNING m.id, m.channel_id, m.community_id, m.version, v.channel_seq, v.pinned_at, m.delete_reason
		)` + tombstoneSideEffectsCTE + `, rc AS (
		    DELETE FROM messaging.read_cursors WHERE user_id = $1 RETURNING 1
		), last AS (
		    SELECT created_at, id FROM pick ORDER BY created_at, id LIMIT 1
		)
		SELECT (SELECT count(*) FROM pick), (SELECT count(*) FROM upd),
		       (SELECT created_at FROM last), (SELECT id FROM last),
		       COALESCE((SELECT array_agg(id) FROM upd), '{}'::uuid[]),
		       (SELECT count(*) FROM n), (SELECT count(*) FROM rc)`

	// ContentDeletionFirstSQL / ContentDeletionAfterSQL (#28): one keyset page on
	// idx_messages_author_created (author_user_id, created_at DESC); ties on
	// created_at go by id (incremental sort over a handful of rows). Two
	// statements instead of "$2 IS NULL OR …" so a generic plan keeps the keyset
	// bound in the index condition. $2/$3 are unused in the first page.
	ContentDeletionFirstSQL = `
		WITH pick AS (
		    SELECT id, created_at FROM messaging.messages
		    WHERE author_user_id = $1 AND $2::timestamptz IS NULL AND $3::uuid IS NOT NULL
		    ORDER BY created_at DESC, id DESC
		    LIMIT $4
		)` + contentDeletionTail

	ContentDeletionAfterSQL = `
		WITH pick AS (
		    SELECT id, created_at FROM messaging.messages
		    WHERE author_user_id = $1 AND (created_at, id) < ($2::timestamptz, $3::uuid)
		    ORDER BY created_at DESC, id DESC
		    LIMIT $4
		)` + contentDeletionTail

	// tombstoneSideEffectsCTE continues a WITH whose `upd` returns
	// (id, channel_id, community_id, version, channel_seq, pinned_at, delete_reason)
	// for rows that just became DELETED, with pinned_at taken from the pre-image.
	// $5 = now (timestamptz), $6 = event ids (uuid[]). purge_after uses the
	// database clock, like LeasePurgeSQL, so an app/DB clock skew cannot delay it.
	tombstoneSideEffectsCTE = `, purge AS (
		    UPDATE messaging.uploaded_assets ua
		       SET upload_state = 'PURGE_PENDING', purge_after = now(), version = ua.version + 1, updated_at = $5
		      FROM messaging.message_attachments a
		     WHERE a.message_id IN (SELECT id FROM upd) AND ua.id = a.asset_id
		       AND ua.upload_state NOT IN ('PURGE_PENDING', 'PURGED')
		    RETURNING 1
		), numbered AS (
		    SELECT upd.*, row_number() OVER (ORDER BY upd.id) AS rn FROM upd
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at)
		    SELECT e.event_id, 'message', u.id, u.version, 'message.deleted', 1, $5, $5,
		           jsonb_build_object('id', u.id, 'channel_id', u.channel_id, 'community_id', u.community_id,
		               'seq', u.channel_seq, 'deleted', true, 'was_pinned', u.pinned_at IS NOT NULL,
		               'reason', u.delete_reason), $5
		    FROM numbered u
		    JOIN unnest($6::uuid[]) WITH ORDINALITY AS e(event_id, ord) ON e.ord = u.rn
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob LIMIT 1
		)`

	// TombstoneCleanupSQL is statement 2 of every tombstone (see the header).
	// $1 = message ids; only rows that are DELETED are touched, so it is safe to
	// pass ids whose tombstone was a no-op. Paths: revisions by
	// uq_message_revisions_message_revision prefix, pins by message PK then
	// uq_message_pins_channel_message, unpublished events by the partial
	// idx_messaging_outbox_due (the unpublished backlog is small).
	TombstoneCleanupSQL = `
		WITH dead AS (
		    SELECT id, channel_id FROM messaging.messages WHERE id = ANY($1) AND status = 'DELETED'
		), rev AS (
		    UPDATE messaging.message_revisions SET previous_body = NULL, new_body = NULL
		     WHERE message_id IN (SELECT id FROM dead)
		       AND (previous_body IS NOT NULL OR new_body IS NOT NULL)
		    RETURNING 1
		), pin AS (
		    DELETE FROM messaging.message_pins
		     WHERE (channel_id, message_id) IN (SELECT channel_id, id FROM dead)
		    RETURNING 1
		), scrub AS (
		    UPDATE messaging.outbox_events SET payload = payload - 'body'
		     WHERE published_at IS NULL AND aggregate_id IN (SELECT id FROM dead) AND payload ? 'body'
		    RETURNING 1
		)
		SELECT (SELECT count(*) FROM rev), (SELECT count(*) FROM pin), (SELECT count(*) FROM scrub)`

	// ClearReactionSQL (#12): moderator removes every reaction of one key.
	// Rows via idx_message_reactions_reactors (message_id, emoji_key, user_id)
	// WHERE active; lock order reaction rows → count row, same as add/remove.
	// The count is decremented by what was cleared (not set to 0): an add that
	// commits while this statement waits for the count row is not in `r`, and
	// must keep its +1. The leading comment names the statement in
	// pg_stat_activity, whose query text is cut at 1 kB.
	ClearReactionSQL = `
		/* clear_reaction */ WITH m AS (
		    SELECT id FROM messaging.messages WHERE id = $1 AND channel_id = $2
		), r AS (
		    UPDATE messaging.message_reactions
		       SET active = false, removed_at = $5, updated_at = $5, version = version + 1
		     WHERE message_id = (SELECT id FROM m) AND emoji_key = $3 AND active
		    RETURNING 1
		), c AS (
		    UPDATE messaging.message_reaction_counts
		       SET count = GREATEST(count - (SELECT count(*) FROM r), 0), updated_at = $5, version = version + 1
		     WHERE message_id = $1 AND emoji_key = $3 AND EXISTS (SELECT 1 FROM r)
		    RETURNING count
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, event_type,
		        schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $6, 'message', $1, 'reaction.changed', 1, $5, $5,
		           jsonb_build_object('message_id', $1::uuid, 'channel_id', $2::uuid, 'emoji', $3::text,
		                              'count', c.count, 'actor_id', $4::uuid, 'op', 'clear'),
		           $5, $7::text
		    FROM c
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob
		)
		SELECT EXISTS (SELECT 1 FROM m), (SELECT count(*) FROM r), (SELECT count(*) FROM n)`

	// EnqueueRetentionSQL: one open job per channel (uq_message_retention_jobs_open_channel).
	// The newest policy wins: a re-enqueue replaces the cutoff, so loosening a
	// policy (7 → 90 days) stops further deletion at once. Messages already
	// tombstoned stay tombstoned. A new job starts after the last DONE job's
	// cursor (idx_message_retention_jobs_done_channel): every seq at or below it
	// is already DELETED and seqs are never reissued.
	//
	// Tenant guards live in the statement so a mismatch writes nothing: the
	// channel's sequence row (PK probe; written with the authz community on first
	// send) must not name another community, and an open job is only updated by
	// its own community. No row → not found.
	EnqueueRetentionSQL = `
		INSERT INTO messaging.message_retention_jobs (id, community_id, channel_id, cursor_seq, cutoff_at,
		    state, created_at, updated_at)
		SELECT $1, $2, $3,
		       COALESCE((SELECT d.cursor_seq FROM messaging.message_retention_jobs d
		                 WHERE d.channel_id = $3 AND d.state = 'DONE'
		                 ORDER BY d.cursor_seq DESC LIMIT 1), 0),
		       $4, 'PENDING', $5, $5
		WHERE NOT EXISTS (SELECT 1 FROM messaging.channel_sequences
		                  WHERE channel_id = $3 AND community_id <> $2)
		ON CONFLICT (channel_id) WHERE state IN ('PENDING', 'RUNNING') DO UPDATE
		   SET cutoff_at = EXCLUDED.cutoff_at,
		       updated_at = EXCLUDED.updated_at, version = messaging.message_retention_jobs.version + 1
		 WHERE messaging.message_retention_jobs.community_id = EXCLUDED.community_id
		RETURNING id, community_id, channel_id, cursor_seq, cutoff_at, state, processed_count, created_at`

	// ClaimRetentionSQL: PENDING, or RUNNING with an expired lease (crashed
	// worker), oldest first on idx_message_retention_jobs_open_created.
	ClaimRetentionSQL = `
		UPDATE messaging.message_retention_jobs
		   SET state = 'RUNNING', lease_owner = $1, lease_until = $3::timestamptz + make_interval(secs => $2::float8),
		       started_at = COALESCE(started_at, $3::timestamptz), attempts = attempts + 1,
		       updated_at = $3::timestamptz, version = version + 1
		 WHERE id = (SELECT id FROM messaging.message_retention_jobs
		             WHERE state IN ('PENDING', 'RUNNING')
		               AND (state = 'PENDING' OR lease_until < $3::timestamptz)
		             ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, community_id, channel_id, cursor_seq, cutoff_at, attempts`

	// RetentionBatchSQL: one window of the channel timeline on
	// uq_messages_channel_seq (seq > cursor, ascending, LIMIT $3), locked in seq
	// order. The first message at or after the cutoff stops the job: seq order
	// follows commit order, so everything after it is newer. If clocks between
	// API instances skew, the job stops early and keeps more — it never deletes
	// a newer message. Lowering or raising the cutoff mid-run is safe: the cursor
	// only passes rows that are deleted or older than the cutoff in force.
	RetentionBatchSQL = `
		WITH j AS (
		    SELECT id, community_id, channel_id, cursor_seq, cutoff_at
		    FROM messaging.message_retention_jobs
		    WHERE id = $1 AND state = 'RUNNING' AND lease_owner = $2
		    FOR UPDATE
		), win AS (
		    SELECT m.id, m.channel_seq, m.created_at, m.status, m.pinned_at
		    FROM messaging.messages m, j
		    WHERE m.channel_id = j.channel_id AND m.channel_seq > j.cursor_seq AND m.community_id = j.community_id
		    ORDER BY m.channel_seq
		    LIMIT $3
		    FOR NO KEY UPDATE OF m
		), stop AS (
		    SELECT min(win.channel_seq) AS seq FROM win, j WHERE win.created_at >= j.cutoff_at
		), upd AS (
		    UPDATE messaging.messages m
		       SET status = 'DELETED', body_text = NULL, deleted_at = $5, delete_reason = 'RETENTION',
		           pinned_at = NULL, version = m.version + 1, updated_at = $5
		      FROM win, stop, j
		     WHERE m.id = win.id AND m.channel_id = j.channel_id AND m.status <> 'DELETED'
		       AND (stop.seq IS NULL OR win.channel_seq < stop.seq)
		    RETURNING m.id, m.channel_id, m.community_id, m.version, win.channel_seq, win.pinned_at, m.delete_reason
		)` + tombstoneSideEffectsCTE + `, nxt AS (
		    SELECT COALESCE((SELECT seq - 1 FROM stop WHERE seq IS NOT NULL),
		                    (SELECT max(channel_seq) FROM win),
		                    (SELECT cursor_seq FROM j)) AS cursor_seq,
		           (SELECT seq IS NOT NULL FROM stop) OR (SELECT count(*) FROM win) < $3 AS done
		), jupd AS (
		    UPDATE messaging.message_retention_jobs r
		       SET cursor_seq = nxt.cursor_seq,
		           processed_count = r.processed_count + (SELECT count(*) FROM upd),
		           state = CASE WHEN nxt.done THEN 'DONE' ELSE 'RUNNING' END,
		           completed_at = CASE WHEN nxt.done THEN $5 END,
		           lease_until = CASE WHEN nxt.done THEN NULL ELSE $5::timestamptz + make_interval(secs => $4::float8) END,
		           lease_owner = CASE WHEN nxt.done THEN NULL ELSE r.lease_owner END,
		           last_error_code = NULL, updated_at = $5, version = r.version + 1
		      FROM nxt, j
		     WHERE r.id = j.id
		    RETURNING r.cursor_seq, r.state, r.processed_count
		)
		SELECT EXISTS (SELECT 1 FROM j), (SELECT count(*) FROM upd),
		       COALESCE((SELECT cursor_seq FROM jupd), 0), COALESCE((SELECT state = 'DONE' FROM jupd), false),
		       COALESCE((SELECT processed_count FROM jupd), 0),
		       COALESCE((SELECT array_agg(id) FROM upd), '{}'::uuid[]), (SELECT count(*) FROM n)`

	// FailRetentionSQL releases the lease after an error. maxAttempts reached → FAILED.
	FailRetentionSQL = `
		UPDATE messaging.message_retention_jobs
		   SET state = CASE WHEN attempts >= $3 THEN 'FAILED' ELSE 'PENDING' END,
		       lease_owner = NULL, lease_until = NULL, last_error_code = $4,
		       updated_at = now(), version = version + 1
		 WHERE id = $1 AND lease_owner = $2 AND state = 'RUNNING'`

	// LeasePurgeSQL: assets whose message was tombstoned and whose purge_after is
	// due, oldest first on idx_uploaded_assets_purge_pending. The claim pushes
	// purge_after forward by the lease, so the object delete runs after COMMIT
	// (no TX across S3) and a crashed janitor's rows come back after the lease.
	LeasePurgeSQL = `
		UPDATE messaging.uploaded_assets
		   SET purge_after = now() + make_interval(secs => $2::float8)
		 WHERE id = ANY (ARRAY(
		        SELECT id FROM messaging.uploaded_assets
		        WHERE upload_state = 'PURGE_PENDING' AND purge_after <= now()
		        ORDER BY purge_after
		        LIMIT $1
		        FOR UPDATE SKIP LOCKED))
		RETURNING id, object_key`

	// MarkPurgedSQL finishes the purge (no-op if another janitor already did).
	MarkPurgedSQL = `
		UPDATE messaging.uploaded_assets
		   SET upload_state = 'PURGED', purge_after = NULL, version = version + 1, updated_at = now()
		 WHERE id = ANY($1) AND upload_state = 'PURGE_PENDING'`
)

// MaxTombstoneBatch caps one content-deletion or retention statement; each
// tombstone needs one pre-generated event id.
const MaxTombstoneBatch = 500

// maxSerializationRetries bounds retries of a tombstone batch on deadlock or
// serialization failure (both are transient by definition).
const maxSerializationRetries = 3

// InternalRepo serves Messaging's service-to-service reads/writes (M3).
type InternalRepo struct {
	pool *pgxpool.Pool
}

// NewInternalRepo constructs an InternalRepo.
func NewInternalRepo(pool *pgxpool.Pool) *InternalRepo { return &InternalRepo{pool: pool} }

// LastSeqs implements #26.
func (r *InternalRepo) LastSeqs(ctx context.Context, channelIDs []uuid.UUID) ([]ports.ChannelActivity, error) {
	if len(channelIDs) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, LastSeqsSQL, channelIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.ChannelActivity
	for rows.Next() {
		var a ports.ChannelActivity
		if err := rows.Scan(&a.ChannelID, &a.LastSeq, &a.LastActivityAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// BatchGet implements #27 (raw rows; enrichment is the caller's).
func (r *InternalRepo) BatchGet(ctx context.Context, ids []uuid.UUID) ([]message.Message, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, BatchGetSQL, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectMessages(rows)
}

// Range implements messagerange.Reader.
func (r *InternalRepo) Range(ctx context.Context, channelID uuid.UUID, afterSeq int64, beforeSeq *int64, limit int) ([]message.Message, error) {
	rows, err := r.pool.Query(ctx, RangeSQL, channelID, afterSeq, beforeSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectMessages(rows)
}

// ReactionTotals implements messagerange.Reader (message_reaction_counts by
// its message_id prefix).
func (r *InternalRepo) ReactionTotals(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT message_id, sum(count)::bigint FROM messaging.message_reaction_counts
		WHERE message_id = ANY($1) AND count > 0 GROUP BY message_id`, messageIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]int64{}
	for rows.Next() {
		var id uuid.UUID
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func isRetryable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001")
}

// inTx runs fn in one transaction, retrying the whole transaction on deadlock
// or serialization failure.
func (r *InternalRepo) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	var err error
	for attempt := 0; attempt < maxSerializationRetries; attempt++ {
		err = pgx.BeginFunc(ctx, r.pool, fn)
		if !isRetryable(err) {
			return err
		}
	}
	return err
}

// DeleteAuthorContent implements one #28 batch (tombstone + cleanup, one TX).
func (r *InternalRepo) DeleteAuthorContent(ctx context.Context, in ports.ContentDeletionInput) (ports.ContentDeletionResult, error) {
	if in.Limit <= 0 || in.Limit > MaxTombstoneBatch || len(in.EventIDs) < in.Limit {
		return ports.ContentDeletionResult{}, errors.New("postgres: content deletion batch misconfigured")
	}
	q, afterAt, afterID := ContentDeletionFirstSQL, (*time.Time)(nil), uuid.Nil
	if in.After != nil {
		q, afterAt, afterID = ContentDeletionAfterSQL, &in.After.CreatedAt, in.After.ID
	}
	var res ports.ContentDeletionResult
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var scanned, tombstoned, notified, cursors int64
		var lastAt *time.Time
		var lastID *uuid.UUID
		var ids []uuid.UUID
		if err := tx.QueryRow(ctx, q, in.UserID, afterAt, afterID, in.Limit, in.Now, in.EventIDs).
			Scan(&scanned, &tombstoned, &lastAt, &lastID, &ids, &notified, &cursors); err != nil {
			return err
		}
		if len(ids) > 0 {
			if _, err := tx.Exec(ctx, TombstoneCleanupSQL, ids); err != nil {
				return err
			}
		}
		res = ports.ContentDeletionResult{Tombstoned: int(tombstoned), Done: scanned < int64(in.Limit)}
		if !res.Done && lastAt != nil && lastID != nil {
			res.Next = &ports.AuthorCursor{CreatedAt: *lastAt, ID: *lastID}
		}
		return nil
	})
	if err != nil {
		return ports.ContentDeletionResult{}, err
	}
	return res, nil
}

// ClearReaction implements #12.
func (r *InternalRepo) ClearReaction(ctx context.Context, in ports.ClearReactionInput) (found bool, cleared int64, err error) {
	var notified int64
	err = r.pool.QueryRow(ctx, ClearReactionSQL,
		in.MessageID, in.ChannelID, in.Key, in.ActorID, in.Now, in.OutboxEventID, traceOf(ctx),
	).Scan(&found, &cleared, &notified)
	return found, cleared, err
}

// EnqueueRetention creates (or replaces the cutoff of) the channel's open retention job.
func (r *InternalRepo) EnqueueRetention(ctx context.Context, in ports.EnqueueRetentionInput) (ports.RetentionJob, error) {
	var j ports.RetentionJob
	err := r.pool.QueryRow(ctx, EnqueueRetentionSQL, in.JobID, in.CommunityID, in.ChannelID, in.CutoffAt, in.Now).
		Scan(&j.ID, &j.CommunityID, &j.ChannelID, &j.CursorSeq, &j.CutoffAt, &j.State, &j.ProcessedCount, &j.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.RetentionJob{}, ports.ErrNotFound // channel or open job belongs to another community
	}
	return j, err
}

// ClaimRetention leases the oldest runnable job; ok=false when none is due.
func (r *InternalRepo) ClaimRetention(ctx context.Context, owner string, lease time.Duration, now time.Time) (ports.RetentionJob, bool, error) {
	var j ports.RetentionJob
	err := r.pool.QueryRow(ctx, ClaimRetentionSQL, owner, lease.Seconds(), now).
		Scan(&j.ID, &j.CommunityID, &j.ChannelID, &j.CursorSeq, &j.CutoffAt, &j.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.RetentionJob{}, false, nil
	}
	if err != nil {
		return ports.RetentionJob{}, false, err
	}
	j.State = "RUNNING"
	return j, true, nil
}

// RetentionBatch applies one window of a leased job (tombstone + cleanup, one TX).
func (r *InternalRepo) RetentionBatch(ctx context.Context, in ports.RetentionBatchInput) (ports.RetentionBatchResult, error) {
	if in.Window <= 0 || in.Window > MaxTombstoneBatch || len(in.EventIDs) < in.Window {
		return ports.RetentionBatchResult{}, errors.New("postgres: retention batch misconfigured")
	}
	var res ports.RetentionBatchResult
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var leased bool
		var tombstoned, notified int64
		var ids []uuid.UUID
		if err := tx.QueryRow(ctx, RetentionBatchSQL,
			in.JobID, in.Owner, in.Window, in.Lease.Seconds(), in.Now, in.EventIDs,
		).Scan(&leased, &tombstoned, &res.CursorSeq, &res.Done, &res.ProcessedCount, &ids, &notified); err != nil {
			return err
		}
		if !leased {
			return ports.ErrLeaseLost
		}
		res.Tombstoned = int(tombstoned)
		if len(ids) > 0 {
			if _, err := tx.Exec(ctx, TombstoneCleanupSQL, ids); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ports.RetentionBatchResult{}, err
	}
	return res, nil
}

// FailRetention releases a job after an error.
func (r *InternalRepo) FailRetention(ctx context.Context, jobID uuid.UUID, owner string, maxAttempts int, code string) error {
	_, err := r.pool.Exec(ctx, FailRetentionSQL, jobID, owner, maxAttempts, code)
	return err
}

// LeasePurge claims due assets awaiting object deletion for lease.
func (r *InternalRepo) LeasePurge(ctx context.Context, limit int, lease time.Duration) ([]ports.PurgeJob, error) {
	rows, err := r.pool.Query(ctx, LeasePurgeSQL, limit, lease.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.PurgeJob
	for rows.Next() {
		var j ports.PurgeJob
		if err := rows.Scan(&j.AssetID, &j.ObjectKey); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// MarkPurged records deleted objects.
func (r *InternalRepo) MarkPurged(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := r.pool.Exec(ctx, MarkPurgedSQL, ids)
	return err
}
