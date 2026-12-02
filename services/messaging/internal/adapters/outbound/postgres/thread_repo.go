package postgres

import (
	"context"
	"errors"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const threadCols = `id, community_id, channel_id, root_message_id, created_by_user_id, name, state,
	reply_count, last_reply_seq, archived_at, locked_at, created_at, updated_at, version`

// Exported so integration tests EXPLAIN the exact statements.
const (
	// CreateThreadSQL (#13): root by PK + channel (IDOR), insert guarded by
	// uq_threads_root_message_id (ON CONFLICT DO NOTHING → idempotent), outbox
	// thread.created. Returns root diagnostics; the thread row is read by the next
	// batch statement, which also sees a row a concurrent request committed (the
	// conflicting insert waits for it, READ COMMITTED takes a fresh snapshot).
	CreateThreadSQL = `
		WITH root AS (
		    SELECT id, status, thread_root_message_id, community_id, direct_conversation_id
		    FROM messaging.messages WHERE id = $4 AND channel_id = $3
		), ins AS (
		    INSERT INTO messaging.threads (id, community_id, channel_id, root_message_id, created_by_user_id,
		        name, state, reply_count, created_at, updated_at, direct_conversation_id)
		    SELECT $1, $2, $3, root.id, $5, $6, 'OPEN', 0, $7, $7, root.direct_conversation_id
		    FROM root
		    -- $2 is NULL for a DM thread: the root's scope must match either way.
		    WHERE root.status = 'ACTIVE' AND root.thread_root_message_id IS NULL
		      AND root.community_id IS NOT DISTINCT FROM $2::uuid
		    ON CONFLICT (root_message_id) DO NOTHING
		    RETURNING id, community_id, channel_id, root_message_id, created_by_user_id, name, state, version
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $8, 'thread', ins.id, ins.version, 'thread.created', 1, $7, $7,
		           jsonb_build_object('thread_id', ins.id, 'channel_id', ins.channel_id, 'community_id', ins.community_id,
		               'root_message_id', ins.root_message_id, 'created_by', ins.created_by_user_id,
		               'name', ins.name, 'state', ins.state, 'reply_count', 0), $7, $9::text
		    FROM ins
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob
		)
		SELECT root.status, root.thread_root_message_id IS NOT NULL, (SELECT count(*) FROM ins), (SELECT count(*) FROM n)
		FROM root`

	threadByRootSQL = `SELECT ` + threadCols + ` FROM messaging.threads WHERE root_message_id = $1`
	threadByIDSQL   = `SELECT ` + threadCols + ` FROM messaging.threads WHERE id = $1`

	// ListThreadsFirstSQL / ListThreadsAfterSQL (#14): keyset on MX-5
	// idx_threads_channel_state_updated (channel_id, state, updated_at DESC, id DESC);
	// the row comparison is an index condition, ORDER BY matches the index → no Sort.
	ListThreadsFirstSQL = `
		SELECT ` + threadCols + ` FROM messaging.threads
		WHERE channel_id = $1 AND state = $2
		ORDER BY updated_at DESC, id DESC
		LIMIT $3`
	ListThreadsAfterSQL = `
		SELECT ` + threadCols + ` FROM messaging.threads
		WHERE channel_id = $1 AND state = $2 AND (updated_at, id) < ($4, $5)
		ORDER BY updated_at DESC, id DESC
		LIMIT $3`

	// ListThreadRepliesSQL (#15): the root comes from the thread PK, then MX-6
	// idx_messages_thread_replies (thread_root_message_id, channel_seq) in order.
	ListThreadRepliesSQL = `
		SELECT ` + messageSelectCols + ` FROM messaging.messages
		WHERE thread_root_message_id = (SELECT root_message_id FROM messaging.threads WHERE id = $1)
		  AND channel_seq > $2
		ORDER BY channel_seq ASC
		LIMIT $3`

	// UpdateThreadSQL (#17): PK + version guard, lock/archive timestamps follow
	// the state, outbox thread.updated.
	UpdateThreadSQL = `
		WITH upd AS (
		    UPDATE messaging.threads
		       SET name = CASE WHEN $4 THEN NULL ELSE COALESCE($3, name) END,
		           state = COALESCE($5, state),
		           locked_at = CASE WHEN $5::text IS NULL THEN locked_at WHEN $5 = 'LOCKED' THEN $6 ELSE NULL END,
		           archived_at = CASE WHEN $5::text IS NULL THEN archived_at WHEN $5 = 'ARCHIVED' THEN $6 ELSE NULL END,
		           version = version + 1, updated_at = $6
		     WHERE id = $1 AND version = $2
		    RETURNING ` + threadCols + `
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $7, 'thread', upd.id, upd.version, 'thread.updated', 1, $6, $6,
		           jsonb_build_object('thread_id', upd.id, 'channel_id', upd.channel_id, 'community_id', upd.community_id,
		               'root_message_id', upd.root_message_id, 'name', upd.name, 'state', upd.state,
		               'reply_count', upd.reply_count, 'last_reply_seq', upd.last_reply_seq, 'version', upd.version), $6, $8::text
		    FROM upd
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob
		)
		SELECT ` + threadCols + ` FROM upd CROSS JOIN (SELECT count(*) FROM n) AS notified`
)

// ThreadRepo implements ports.ThreadRepository.
type ThreadRepo struct{ pool *pgxpool.Pool }

// NewThreadRepo constructs a ThreadRepo.
func NewThreadRepo(pool *pgxpool.Pool) *ThreadRepo { return &ThreadRepo{pool: pool} }

var _ ports.ThreadRepository = (*ThreadRepo)(nil)

func scanThread(row pgx.Row) (ports.Thread, error) {
	var t ports.Thread
	err := row.Scan(&t.ID, &t.CommunityID, &t.ChannelID, &t.RootMessageID, &t.CreatedBy, &t.Name, &t.State,
		&t.ReplyCount, &t.LastReplySeq, &t.ArchivedAt, &t.LockedAt, &t.CreatedAt, &t.UpdatedAt, &t.Version)
	return t, err
}

// CreateThread implements ports.ThreadRepository (1 RTT batch).
func (r *ThreadRepo) CreateThread(ctx context.Context, in ports.CreateThreadInput) (ports.Thread, bool, error) {
	batch := &pgx.Batch{}
	batch.Queue(CreateThreadSQL, in.ThreadID, communityPtr(in.CommunityID), in.ChannelID, in.RootMessageID, in.UserID,
		in.Name, in.Now, in.OutboxEventID, traceOf(ctx))
	batch.Queue(threadByRootSQL, in.RootMessageID)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	var status string
	var isReply bool
	var inserted, notified int64
	err := br.QueryRow().Scan(&status, &isReply, &inserted, &notified)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.Thread{}, false, ports.ErrNotFound
	}
	if err != nil {
		return ports.Thread{}, false, err
	}
	t, err := scanThread(br.QueryRow())
	switch {
	case err == nil:
		// An existing thread wins even if the root was deleted since (idempotent replay).
		if t.ChannelID != in.ChannelID {
			return ports.Thread{}, false, ports.ErrNotFound
		}
		return t, inserted == 1, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return ports.Thread{}, false, err
	case isReply:
		return ports.Thread{}, false, ports.ErrNotThreadable
	default:
		// Root deleted, or it belongs to another community than the caller's authz said.
		return ports.Thread{}, false, ports.ErrNotFound
	}
}

// GetThread implements ports.ThreadRepository (PK).
func (r *ThreadRepo) GetThread(ctx context.Context, threadID uuid.UUID) (ports.Thread, error) {
	t, err := scanThread(r.pool.QueryRow(ctx, threadByIDSQL, threadID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.Thread{}, ports.ErrNotFound
	}
	return t, err
}

// ListThreads implements ports.ThreadRepository.
func (r *ThreadRepo) ListThreads(ctx context.Context, channelID uuid.UUID, state string, after *ports.ThreadCursor, limit int) ([]ports.Thread, error) {
	var rows pgx.Rows
	var err error
	if after == nil {
		rows, err = r.pool.Query(ctx, ListThreadsFirstSQL, channelID, state, limit)
	} else {
		rows, err = r.pool.Query(ctx, ListThreadsAfterSQL, channelID, state, limit, after.UpdatedAt, after.ID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Thread{}
	for rows.Next() {
		t, err := scanThread(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListReplies implements ports.ThreadRepository (thread PK + replies, 1 RTT).
func (r *ThreadRepo) ListReplies(ctx context.Context, threadID uuid.UUID, afterSeq int64, limit int) (ports.Thread, []message.Message, error) {
	batch := &pgx.Batch{}
	batch.Queue(threadByIDSQL, threadID)
	batch.Queue(ListThreadRepliesSQL, threadID, afterSeq, limit)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	t, err := scanThread(br.QueryRow())
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.Thread{}, nil, ports.ErrNotFound
	}
	if err != nil {
		return ports.Thread{}, nil, err
	}
	rows, err := br.Query()
	if err != nil {
		return ports.Thread{}, nil, err
	}
	defer rows.Close()
	msgs, err := collectMessages(rows)
	return t, msgs, err
}

// UpdateThread implements ports.ThreadRepository (1 RTT batch: update, then existence probe).
func (r *ThreadRepo) UpdateThread(ctx context.Context, in ports.UpdateThreadInput) (ports.Thread, error) {
	batch := &pgx.Batch{}
	batch.Queue(UpdateThreadSQL, in.ThreadID, in.ExpectedVersion, in.Name, in.ClearName, in.State, in.Now, in.OutboxEventID, traceOf(ctx))
	batch.Queue(`SELECT EXISTS (SELECT 1 FROM messaging.threads WHERE id = $1)`, in.ThreadID)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()
	t, err := scanThread(br.QueryRow())
	if err == nil {
		return t, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ports.Thread{}, err
	}
	var exists bool
	if err := br.QueryRow().Scan(&exists); err != nil {
		return ports.Thread{}, err
	}
	if !exists {
		return ports.Thread{}, ports.ErrNotFound
	}
	return ports.Thread{}, ports.ErrConflict
}
