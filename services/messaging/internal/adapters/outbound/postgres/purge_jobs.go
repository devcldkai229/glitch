package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Account erasure purge jobs (migration 00012). Each batch is one short
// transaction: lock ≤ MaxTombstoneBatch rows in (channel_id, channel_seq)
// order — the order retention and #28 use, so they cannot deadlock —,
// tombstone them, move their attachments to PURGE_PENDING and write ONE
// message.author_purged event per channel touched (not one per message: a
// user with 100k messages produces a few hundred events, not 100k).
const (
	EnqueuePurgeSQL = `
		INSERT INTO messaging.user_content_purge_jobs (id, user_id, request_id, state, created_at, updated_at)
		VALUES ($1, $2, $3, 'PENDING', $4, $4)
		ON CONFLICT (request_id) DO UPDATE
		   SET state = 'PENDING', lease_owner = NULL, lease_until = NULL, attempts = 0,
		       last_error_code = NULL, updated_at = EXCLUDED.updated_at,
		       version = messaging.user_content_purge_jobs.version + 1
		 WHERE messaging.user_content_purge_jobs.state = 'FAILED'
		RETURNING id, state`

	PurgeJobStateSQL = `SELECT id, state, user_id, tombstoned FROM messaging.user_content_purge_jobs WHERE request_id = $1`

	// ClaimPurgeSQL: PENDING, or RUNNING/SWEEP with an expired lease (crashed
	// worker), oldest first on idx_user_content_purge_jobs_open.
	ClaimPurgeSQL = `
		UPDATE messaging.user_content_purge_jobs
		   SET state = CASE WHEN state = 'PENDING' THEN 'RUNNING' ELSE state END,
		       lease_owner = $1, lease_until = $3::timestamptz + make_interval(secs => $2::float8),
		       started_at = COALESCE(started_at, $3::timestamptz), attempts = attempts + 1,
		       updated_at = $3::timestamptz, version = version + 1
		 WHERE id = (SELECT id FROM messaging.user_content_purge_jobs
		             WHERE state IN ('PENDING', 'RUNNING', 'SWEEP')
		               AND (state = 'PENDING' OR lease_until < $3::timestamptz)
		             ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, user_id, request_id, state, attempts`

	// PurgeBatchSQL: $1 job, $2 owner, $3 limit, $4 lease secs, $5 now, $6 event ids.
	// The keyset bound comes from the locked job row (1-row outer side of a
	// nested loop), so it is an index condition on idx_messages_author_created.
	PurgeBatchSQL = `
		WITH j AS (
		    SELECT id, user_id, state,
		           COALESCE(cursor_created_at, '-infinity'::timestamptz) AS cat,
		           COALESCE(cursor_id, '00000000-0000-0000-0000-000000000000'::uuid) AS cid
		    FROM messaging.user_content_purge_jobs
		    WHERE id = $1 AND lease_owner = $2 AND state IN ('RUNNING', 'SWEEP')
		    FOR UPDATE
		), pick AS (
		    SELECT m.id, m.created_at, m.status
		    FROM j, messaging.messages m
		    WHERE m.author_user_id = j.user_id AND (m.created_at, m.id) > (j.cat, j.cid)
		    ORDER BY m.created_at, m.id
		    LIMIT $3
		), v AS (
		    SELECT id, channel_id, community_id, channel_seq, pinned_at
		    FROM messaging.messages
		    WHERE id IN (SELECT id FROM pick WHERE status <> 'DELETED')
		    ORDER BY channel_id, channel_seq
		    FOR NO KEY UPDATE
		), upd AS (
		    UPDATE messaging.messages m
		       SET status = 'DELETED', body_text = NULL, deleted_at = $5, delete_reason = 'ACCOUNT_DELETION',
		           pinned_at = NULL, version = m.version + 1, updated_at = $5
		      FROM v
		     WHERE m.id = v.id AND m.status <> 'DELETED'
		    RETURNING m.id, m.channel_id, m.community_id
		), purge AS (
		    UPDATE messaging.uploaded_assets ua
		       SET upload_state = 'PURGE_PENDING', purge_after = now(), version = ua.version + 1, updated_at = $5
		      FROM messaging.message_attachments a
		     WHERE a.message_id IN (SELECT id FROM upd) AND ua.id = a.asset_id
		       AND ua.upload_state NOT IN ('PURGE_PENDING', 'PURGED')
		    RETURNING 1
		), chans AS (
		    SELECT channel_id, community_id, count(*) AS n FROM upd GROUP BY channel_id, community_id
		), numbered AS (
		    SELECT chans.*, row_number() OVER (ORDER BY channel_id) AS rn FROM chans
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, event_type,
		        schema_version, occurred_at, created_at, payload, next_attempt_at)
		    SELECT e.event_id, 'channel', c.channel_id, 'message.author_purged', 1, $5, $5,
		           jsonb_build_object('channel_id', c.channel_id, 'community_id', c.community_id,
		               'author_id', (SELECT user_id FROM j), 'count', c.n), $5
		    FROM numbered c
		    JOIN unnest($6::uuid[]) WITH ORDINALITY AS e(event_id, ord) ON e.ord = c.rn
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob LIMIT 1
		), last AS (
		    SELECT created_at, id FROM pick ORDER BY created_at DESC, id DESC LIMIT 1
		), jupd AS (
		    UPDATE messaging.user_content_purge_jobs r
		       SET cursor_created_at = COALESCE((SELECT created_at FROM last), r.cursor_created_at),
		           cursor_id = COALESCE((SELECT id FROM last), r.cursor_id),
		           tombstoned = r.tombstoned + (SELECT count(*) FROM upd),
		           lease_until = $5::timestamptz + make_interval(secs => $4::float8),
		           updated_at = $5, version = r.version + 1
		      FROM j
		     WHERE r.id = j.id
		    RETURNING r.tombstoned
		)
		SELECT EXISTS (SELECT 1 FROM j), COALESCE((SELECT state FROM j), ''),
		       (SELECT count(*) FROM pick), (SELECT count(*) FROM upd),
		       COALESCE((SELECT array_agg(id) FROM upd), '{}'::uuid[]),
		       (SELECT count(*) FROM ob), (SELECT count(*) FROM n), COALESCE((SELECT tombstoned FROM jupd), 0)`

	// StartSweepSQL: second pass for rows committed with a created_at the
	// first pass had already passed (clock skew, long send transactions).
	StartSweepSQL = `
		UPDATE messaging.user_content_purge_jobs
		   SET state = 'SWEEP', cursor_created_at = started_at - interval '5 minutes',
		       cursor_id = '00000000-0000-0000-0000-000000000000', updated_at = $3, version = version + 1
		 WHERE id = $1 AND lease_owner = $2 AND state = 'RUNNING'`

	// FinishPurgeSQL: DONE, read cursors and every upload the user still owns
	// (unattached ones too) purged, completion event for the Identity saga.
	FinishPurgeSQL = `
		WITH j AS (
		    UPDATE messaging.user_content_purge_jobs
		       SET state = 'DONE', completed_at = $3, lease_owner = NULL, lease_until = NULL,
		           updated_at = $3, version = version + 1
		     WHERE id = $1 AND lease_owner = $2 AND state = 'SWEEP'
		    RETURNING id, user_id, request_id, tombstoned
		), rc AS (
		    DELETE FROM messaging.read_cursors WHERE user_id = (SELECT user_id FROM j) RETURNING 1
		), orphan AS (
		    UPDATE messaging.uploaded_assets
		       SET upload_state = 'PURGE_PENDING', purge_after = now(), version = version + 1, updated_at = $3
		     WHERE owner_user_id = (SELECT user_id FROM j) AND upload_state NOT IN ('PURGE_PENDING', 'PURGED')
		    RETURNING 1
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, event_type,
		        schema_version, occurred_at, created_at, payload, next_attempt_at)
		    SELECT $4, 'user_content_purge_job', j.id, 'messaging.user_erasure_completed', 1, $3, $3,
		           jsonb_build_object('user_id', j.user_id, 'request_id', j.request_id,
		               'service', 'messaging', 'tombstoned', j.tombstoned), $3
		    FROM j
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob LIMIT 1
		)
		SELECT (SELECT count(*) FROM j), (SELECT count(*) FROM rc), (SELECT count(*) FROM orphan), (SELECT count(*) FROM n)`

	// ReemitCompletionSQL answers a re-emitted deletion_started for a job that
	// is already DONE (the first completion event may have been lost).
	ReemitCompletionSQL = `
		WITH ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, event_type,
		        schema_version, occurred_at, created_at, payload, next_attempt_at)
		    SELECT $2, 'user_content_purge_job', j.id, 'messaging.user_erasure_completed', 1, $3, $3,
		           jsonb_build_object('user_id', j.user_id, 'request_id', j.request_id,
		               'service', 'messaging', 'tombstoned', j.tombstoned), $3
		    FROM messaging.user_content_purge_jobs j
		    WHERE j.request_id = $1 AND j.state = 'DONE'
		    RETURNING 1
		)
		SELECT count(*), (SELECT count(*) FROM (SELECT pg_notify('messaging_outbox', '') FROM ob LIMIT 1) x) FROM ob`

	FailPurgeSQL = `
		UPDATE messaging.user_content_purge_jobs
		   SET state = CASE WHEN attempts >= $3 THEN 'FAILED' ELSE state END,
		       lease_owner = NULL, lease_until = NULL, last_error_code = $4,
		       updated_at = now(), version = version + 1
		 WHERE id = $1 AND lease_owner = $2 AND state IN ('RUNNING', 'SWEEP')`
)

// ErasureRepo stores account erasure purge jobs.
type ErasureRepo struct{ r *InternalRepo }

// NewErasureRepo constructs an ErasureRepo on the internal repo's pool.
func NewErasureRepo(r *InternalRepo) *ErasureRepo { return &ErasureRepo{r: r} }

var _ ports.ErasureRepository = (*ErasureRepo)(nil)

// EnqueuePurge creates the job for a deletion request (idempotent). A FAILED
// job is reset to PENDING; a DONE job re-emits its completion event.
func (p *ErasureRepo) EnqueuePurge(ctx context.Context, userID, requestID uuid.UUID, now time.Time) (string, error) {
	var id uuid.UUID
	var state string
	err := p.r.pool.QueryRow(ctx, EnqueuePurgeSQL, uuid.Must(uuid.NewV7()), userID, requestID, now).Scan(&id, &state)
	if err == nil {
		return state, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	// Conflict without update: the job exists and is not FAILED.
	var owner uuid.UUID
	var tomb int64
	if err := p.r.pool.QueryRow(ctx, PurgeJobStateSQL, requestID).Scan(&id, &state, &owner, &tomb); err != nil {
		return "", err
	}
	if owner != userID {
		return "", errors.New("postgres: purge job request belongs to another user")
	}
	if state == "DONE" {
		var n, notified int64
		if err := p.r.pool.QueryRow(ctx, ReemitCompletionSQL, requestID, uuid.Must(uuid.NewV7()), now).Scan(&n, &notified); err != nil {
			return "", err
		}
	}
	return state, nil
}

// ClaimPurge leases the oldest open job.
func (p *ErasureRepo) ClaimPurge(ctx context.Context, owner string, lease time.Duration, now time.Time) (ports.ErasureJob, bool, error) {
	var j ports.ErasureJob
	err := p.r.pool.QueryRow(ctx, ClaimPurgeSQL, owner, lease.Seconds(), now).
		Scan(&j.ID, &j.UserID, &j.RequestID, &j.State, &j.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErasureJob{}, false, nil
	}
	return j, err == nil, err
}

// PurgeBatch runs one batch and advances the job phase when a pass is done.
func (p *ErasureRepo) PurgeBatch(ctx context.Context, in ports.ErasureBatchInput) (ports.ErasureBatchResult, error) {
	if in.Limit <= 0 || in.Limit > MaxTombstoneBatch || len(in.EventIDs) < in.Limit {
		return ports.ErasureBatchResult{}, errors.New("postgres: purge batch misconfigured")
	}
	var res ports.ErasureBatchResult
	err := p.r.inTx(ctx, func(tx pgx.Tx) error {
		res = ports.ErasureBatchResult{}
		var found bool
		var state string
		var scanned, tombstoned, events, notified, total int64
		var ids []uuid.UUID
		if err := tx.QueryRow(ctx, PurgeBatchSQL, in.JobID, in.Owner, in.Limit, in.Lease.Seconds(), in.Now, in.EventIDs).
			Scan(&found, &state, &scanned, &tombstoned, &ids, &events, &notified, &total); err != nil {
			return err
		}
		if !found {
			return ports.ErrLeaseLost
		}
		if len(ids) > 0 {
			if _, err := tx.Exec(ctx, TombstoneCleanupSQL, ids); err != nil {
				return err
			}
		}
		res.Tombstoned, res.Events, res.Total = int(tombstoned), int(events), total
		if scanned >= int64(in.Limit) {
			return nil // more rows in this pass
		}
		if state == "RUNNING" {
			_, err := tx.Exec(ctx, StartSweepSQL, in.JobID, in.Owner, in.Now)
			return err
		}
		var done, rc, orphan, n int64
		if err := tx.QueryRow(ctx, FinishPurgeSQL, in.JobID, in.Owner, in.Now, in.CompletionEventID).
			Scan(&done, &rc, &orphan, &n); err != nil {
			return err
		}
		res.Done = done == 1
		return nil
	})
	return res, err
}

// FailPurge releases the lease after an error (FAILED after maxAttempts).
func (p *ErasureRepo) FailPurge(ctx context.Context, jobID uuid.UUID, owner string, maxAttempts int, code string) error {
	_, err := p.r.pool.Exec(ctx, FailPurgeSQL, jobID, owner, maxAttempts, code)
	return err
}
