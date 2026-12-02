package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Edit and delete (plan §5.4) are each one batch sent without BEGIN (implicit
// transaction, 1 RTT): the mutation CTE, then a PK read of the resulting row
// (delete also runs TombstoneCleanupSQL in between, see m3.go). The CTE locks
// the row (old … FOR NO KEY UPDATE), so a concurrent edit re-reads the
// committed version and fails its If-Match check (F-017), while FK checks of
// replies/reactions/pins (KEY SHARE) are not blocked.
const (
	// EditMessageSQL: guarded update + revision row + message.edited outbox.
	// Returns the pre-image diagnostics so the caller can tell 404 from 409.
	EditMessageSQL = `
		WITH old AS (
		    SELECT id, author_user_id, status, version, body_text, content_revision, moderation_state
		    FROM messaging.messages WHERE id = $1 AND channel_id = $2
		    FOR NO KEY UPDATE
		), upd AS (
		    UPDATE messaging.messages m
		       SET body_text = $3, content_revision = m.content_revision + 1, edited_at = $6,
		           version = m.version + 1, updated_at = $6
		      FROM old
		     WHERE m.id = old.id AND old.author_user_id = $4 AND old.status = 'ACTIVE' AND old.version = $5
		       AND m.sticker_id IS NULL
		    RETURNING m.id, m.channel_id, m.community_id, m.channel_seq, m.content_revision
		), rev AS (
		    INSERT INTO messaging.message_revisions (id, message_id, revision, editor_user_id,
		        previous_body, new_body, edited_at, created_at)
		    SELECT $7, upd.id, old.content_revision, $4, COALESCE(old.body_text, ''), $3, $6, $6
		    FROM upd, old
		    RETURNING 1
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $8, 'message', upd.id, upd.content_revision, 'message.edited', 1, $6, $6,
		           jsonb_build_object('id', upd.id, 'channel_id', upd.channel_id,
		               'community_id', upd.community_id, 'seq', upd.channel_seq,
		               'author_id', old.author_user_id,
		               'content_revision', upd.content_revision,
		               -- §5.2: a non-VISIBLE body never travels to realtime/SNS consumers.
		               'body', CASE WHEN old.moderation_state = 'VISIBLE' THEN $3::text END), $6, $9::text
		    FROM upd, old
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob
		)
		SELECT old.author_user_id, old.status, old.version,
		       (SELECT count(*) FROM upd), (SELECT count(*) FROM rev), (SELECT count(*) FROM n)
		FROM old`

	// DeleteMessageSQL: tombstone + assets queued for purge + message.deleted
	// outbox (same payload shape as #28/retention); revision bodies, pins and
	// unpublished event bodies are cleared by TombstoneCleanupSQL in the same
	// batch. Already-deleted rows are a no-op.
	DeleteMessageSQL = `
		WITH old AS (
		    SELECT id, author_user_id, status, channel_seq, pinned_at
		    FROM messaging.messages WHERE id = $1 AND channel_id = $2
		    FOR NO KEY UPDATE
		), upd AS (
		    UPDATE messaging.messages m
		       SET status = 'DELETED', body_text = NULL, deleted_at = $4,
		           delete_reason = CASE WHEN old.author_user_id = $3 THEN 'USER' ELSE 'MODERATOR' END,
		           pinned_at = NULL, version = m.version + 1, updated_at = $4
		      FROM old
		     WHERE m.id = old.id AND old.status <> 'DELETED' AND (old.author_user_id = $3 OR $5)
		    RETURNING m.id, m.channel_id, m.community_id, m.version, m.delete_reason
		), purge AS (
		    -- D-M5: the attachment objects of a tombstone are deleted by the janitor.
		    -- An asset is attached to at most one message, so a plain join needs no de-dup.
		    UPDATE messaging.uploaded_assets u
		       SET upload_state = 'PURGE_PENDING', purge_after = now(), version = u.version + 1, updated_at = $4
		      FROM messaging.message_attachments a
		     WHERE a.message_id IN (SELECT id FROM upd) AND u.id = a.asset_id
		       AND u.upload_state NOT IN ('PURGE_PENDING', 'PURGED')
		    RETURNING 1
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $6, 'message', upd.id, upd.version, 'message.deleted', 1, $4, $4,
		           jsonb_build_object('id', upd.id, 'channel_id', upd.channel_id, 'community_id', upd.community_id,
		               'seq', old.channel_seq, 'deleted', true, 'was_pinned', old.pinned_at IS NOT NULL,
		               'reason', upd.delete_reason), $4, $7::text
		    FROM upd, old
		    RETURNING 1
		), n AS (
		    SELECT pg_notify('messaging_outbox', '') FROM ob
		)
		SELECT old.author_user_id, old.status, (SELECT count(*) FROM upd), (SELECT count(*) FROM n)
		FROM old`

	selectMessageInChannelSQL = `SELECT ` + messageSelectCols + ` FROM messaging.messages WHERE id = $1 AND channel_id = $2`
)

// Edit updates the body with If-Match and records the revision (1 RTT).
func (r *MessageRepo) Edit(ctx context.Context, channelID, messageID, authorID uuid.UUID, newBody string, expectedVersion int64, revisionID, outboxID uuid.UUID, now time.Time) (message.Message, error) {
	batch := &pgx.Batch{}
	batch.Queue(EditMessageSQL, messageID, channelID, newBody, authorID, expectedVersion, now, revisionID, outboxID, traceOf(ctx))
	batch.Queue(selectMessageInChannelSQL, messageID, channelID)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	var author *uuid.UUID
	var status string
	var version, updated, revs, notified int64
	err := br.QueryRow().Scan(&author, &status, &version, &updated, &revs, &notified)
	if errors.Is(err, pgx.ErrNoRows) {
		return message.Message{}, ErrNotFound
	}
	if err != nil {
		return message.Message{}, err
	}
	if author == nil || *author != authorID || status != string(message.StatusActive) {
		return message.Message{}, ErrNotFound // not yours / tombstone: indistinguishable from missing
	}
	if updated == 0 || version != expectedVersion {
		return message.Message{}, ErrVersionConflict
	}
	return scanMessage(br.QueryRow())
}

// Delete tombstones a message as author or moderator (1 RTT, idempotent).
// TombstoneCleanupSQL runs as its own statement so its snapshot sees a revision
// or pin committed by a concurrent edit/pin while the delete waited for the lock.
func (r *MessageRepo) Delete(ctx context.Context, channelID, messageID, actorID uuid.UUID, asModerator bool, outboxID uuid.UUID, now time.Time) (message.Message, error) {
	batch := &pgx.Batch{}
	batch.Queue(DeleteMessageSQL, messageID, channelID, actorID, now, asModerator, outboxID, traceOf(ctx))
	batch.Queue(TombstoneCleanupSQL, []uuid.UUID{messageID})
	batch.Queue(selectMessageInChannelSQL, messageID, channelID)
	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	var author *uuid.UUID
	var status string
	var updated, notified int64
	err := br.QueryRow().Scan(&author, &status, &updated, &notified)
	if errors.Is(err, pgx.ErrNoRows) {
		return message.Message{}, ErrNotFound
	}
	if err != nil {
		return message.Message{}, err
	}
	if _, err := br.Exec(); err != nil {
		return message.Message{}, err
	}
	isAuthor := author != nil && *author == actorID
	if status != string(message.StatusDeleted) && !isAuthor && !asModerator {
		return message.Message{}, ErrNotFound
	}
	return scanMessage(br.QueryRow())
}
