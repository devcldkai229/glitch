package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Send pipeline (plan §5.1, M2): every statement is queued in ONE pgx.Batch sent
// without BEGIN. PostgreSQL runs a pipeline up to its Sync as one implicit
// transaction, so the whole send is 1 RTT and atomic: any failing statement
// (dedup unique violation, messaging.assert_true) rolls back the allocated seq,
// the message, mentions, attachments, thread counters and outbox together (M3).
// The row lock on channel_sequences is held only for the server-side execution
// of the batch, never across a client round trip.
const (
	// SendMessageSQL allocates the seq (upsert on uq channel_id) and inserts the
	// message with it. r enforces that reply_to targets a message of the same
	// channel (PK probe), so a reply preview can never leak another channel.
	SendMessageSQL = `
		WITH s AS (
		    INSERT INTO messaging.channel_sequences (id, channel_id, community_id, last_seq, updated_at_source, created_at, updated_at)
		    VALUES ($1, $3, $2, 1, $11, $11, $11)
		    ON CONFLICT (channel_id) DO UPDATE
		       SET last_seq = messaging.channel_sequences.last_seq + 1,
		           updated_at_source = EXCLUDED.updated_at_source,
		           updated_at = EXCLUDED.updated_at,
		           version = messaging.channel_sequences.version + 1
		    RETURNING last_seq
		), r AS (
		    SELECT messaging.assert_true($9::uuid IS NULL OR EXISTS (
		        SELECT 1 FROM messaging.messages WHERE id = $9 AND channel_id = $3), 'REPLY_INVALID') AS ok,
		           -- A sticker must exist and be ACTIVE in an ACTIVE pack (PK probe + pack PK probe).
		           messaging.assert_true($13::uuid IS NULL OR EXISTS (
		        SELECT 1 FROM messaging.stickers st JOIN messaging.sticker_packs p ON p.id = st.pack_id
		         WHERE st.id = $13 AND st.state = 'ACTIVE' AND p.state = 'ACTIVE'), 'STICKER_INVALID') AS sticker_ok
		)
		INSERT INTO messaging.messages (
		    id, community_id, channel_id, channel_seq, author_user_id, client_message_id,
		    body_text, body_format, reply_to_message_id, thread_root_message_id, kind, status,
		    attachments_count, created_at, updated_at, sticker_id, direct_conversation_id)
		SELECT $4, $2, $3, s.last_seq, $5, $6, $7, $8, $9, $10, $15, 'ACTIVE', $12, $11, $11, $13, $14
		FROM s, r
		RETURNING channel_seq`

	// SendMentionsSQL inserts all mentions in one statement (was N round trips).
	SendMentionsSQL = `
		INSERT INTO messaging.message_mentions (
		    id, message_id, mentioned_user_id, mention_type, mentioned_role_id, created_at, updated_at)
		SELECT u.id, $1, u.user_id, u.mtype, u.role_id, $2, $2
		FROM unnest($3::uuid[], $4::text[], $5::uuid[], $6::uuid[]) AS u(id, mtype, user_id, role_id)
		ON CONFLICT DO NOTHING`

	// SendThreadReplySQL bumps the thread counters (PK) and emits thread.updated.
	// A reply to an ARCHIVED thread reopens it (state OPEN, archived_at cleared,
	// reopened=true in the event); a LOCKED thread matches no row and aborts the
	// whole send. prev reads the pre-update state from the statement snapshot.
	SendThreadReplySQL = `
		WITH prev AS (
		    SELECT state FROM messaging.threads WHERE id = $1
		), u AS (
		    UPDATE messaging.threads
		       SET reply_count = reply_count + 1,
		           last_reply_seq = (SELECT channel_seq FROM messaging.messages WHERE id = $2),
		           state = 'OPEN', archived_at = NULL,
		           updated_at = $4, version = version + 1
		     WHERE id = $1 AND channel_id = $3 AND state IN ('OPEN', 'ARCHIVED')
		    RETURNING id, community_id, channel_id, root_message_id, reply_count, last_reply_seq, state, version
		), ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $5, 'thread', u.id, u.version, 'thread.updated', 1, $4, $4,
		           jsonb_build_object('thread_id', u.id, 'channel_id', u.channel_id, 'community_id', u.community_id,
		               'root_message_id', u.root_message_id, 'reply_count', u.reply_count,
		               'last_reply_seq', u.last_reply_seq, 'state', u.state, 'version', u.version,
		               'reopened', COALESCE((SELECT state FROM prev) = 'ARCHIVED', false)),
		           $4, $6::text
		    FROM u
		    RETURNING 1
		)
		SELECT messaging.assert_true(EXISTS (SELECT 1 FROM ob), 'THREAD_CLOSED')`

	// SendOutboxSQL writes message.created with the allocated seq merged into
	// the payload server-side (PK probe), plus the authors Notification needs for
	// REPLY fan-out (reply target and thread root, PK probes; null when absent),
	// then wakes the relay.
	SendOutboxSQL = `
		WITH ob AS (
		    INSERT INTO messaging.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $1, 'message', m.id, 1, 'message.created', 1, $3, $3,
		           $4::jsonb || jsonb_build_object('seq', m.channel_seq,
		               'sticker_id', m.sticker_id,
		               'sticker_name', (SELECT st.name_en FROM messaging.stickers st WHERE st.id = m.sticker_id),
		               'reply_to_author_id', (SELECT r.author_user_id FROM messaging.messages r WHERE r.id = m.reply_to_message_id),
		               'thread_root_author_id', (SELECT t.author_user_id FROM messaging.messages t WHERE t.id = m.thread_root_message_id)), $3, $5::text
		    FROM messaging.messages m WHERE m.id = $2
		    RETURNING 1
		)
		SELECT pg_notify('messaging_outbox', '') FROM ob`
)

// SendDirectTouchSQL moves the conversation's activity to this message (PK
// update; the guard keeps the newest message when two sends race) and
// advances the sender's own read cursor to it, so a DM the sender wrote is
// never unread for them. Both run inside the send pipeline (same implicit TX).
const SendDirectTouchSQL = `
	WITH m AS (
	    SELECT id, channel_seq FROM messaging.messages WHERE id = $2
	), c AS (
	    UPDATE messaging.direct_conversations
	       SET last_message_id = $2, last_message_at = $3, updated_at = $3, version = version + 1
	     WHERE id = $1 AND (last_message_at IS NULL OR last_message_at <= $3)
	    RETURNING 1
	)
	INSERT INTO messaging.read_cursors (id, user_id, channel_id, last_read_seq, read_at, created_at, updated_at)
	SELECT $4, $5, $1, m.channel_seq, $3, $3, $3 FROM m
	ON CONFLICT (user_id, channel_id) DO UPDATE
	   SET last_read_seq = GREATEST(messaging.read_cursors.last_read_seq, EXCLUDED.last_read_seq),
	       read_at = EXCLUDED.read_at, updated_at = EXCLUDED.updated_at,
	       version = messaging.read_cursors.version + 1`

// Invariant codes raised by messaging.assert_true (SQLSTATE GL001).
const (
	assertSQLState        = "GL001"
	assertAttachmentCode  = "ATTACHMENT_INVALID"
	assertThreadCode      = "THREAD_CLOSED"
	assertReplyTargetCode = "REPLY_INVALID"
	assertStickerCode     = "STICKER_INVALID"
)

// SendStickerRecentSQL records the sticker as recently used and keeps the
// caller's last 30 (PK upsert; the trim reads idx_sticker_recents_user_used).
const SendStickerRecentSQL = `
	WITH up AS (
	    INSERT INTO messaging.sticker_recents (user_id, sticker_id, used_at) VALUES ($1, $2, $3)
	    ON CONFLICT (user_id, sticker_id) DO UPDATE SET used_at = EXCLUDED.used_at
	    RETURNING 1
	)
	DELETE FROM messaging.sticker_recents
	 WHERE user_id = $1 AND sticker_id IN (
	       SELECT sticker_id FROM messaging.sticker_recents WHERE user_id = $1
	        ORDER BY used_at DESC OFFSET 30)`

// Send allocates seq and commits message, mentions, attachments, thread
// counters and outbox in one round trip (see the pipeline comment above).
func (r *MessageRepo) Send(ctx context.Context, in ports.SendInput) (message.Message, error) {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	body := in.BodyText
	kind := in.Kind
	if kind == "" {
		kind = message.KindUser
	}
	payload := map[string]any{
		"kind": string(kind),
		"id":   in.MessageID.String(), "channel_id": in.ChannelID.String(),
		"author_id": in.AuthorUserID.String(), "body": body, "format": string(in.BodyFormat),
		"attachment_ids": in.AttachmentIDs,
	}
	var directID *uuid.UUID
	if in.Direct != nil {
		// DM (GL-ADR-031): no community, no mentions. direct_user_ids lets
		// Notification address the recipient and Search skip the event.
		id := in.Direct.ID
		directID = &id
		in.Mentions = nil
		payload["direct_conversation_id"] = id.String()
		payload["direct_user_ids"] = []string{in.Direct.UserLowID.String(), in.Direct.UserHighID.String()}
	} else {
		payload["community_id"] = in.CommunityID.String()
	}
	if in.ReplyToID != nil {
		payload["reply_to_id"] = in.ReplyToID.String()
	}
	if in.ThreadID != nil {
		payload["thread_id"] = in.ThreadID.String()
		payload["thread_root_id"] = in.ThreadRootID.String()
	}
	// Notification fan-out input (notification-api-plan §3): who was mentioned.
	mentionUsers, mentionRoles, everyone := []string{}, []string{}, false
	for _, m := range in.Mentions {
		switch {
		case m.Type == message.MentionTypeUser && m.UserID != nil:
			mentionUsers = append(mentionUsers, m.UserID.String())
		case m.Type == message.MentionTypeRole && m.RoleID != nil:
			mentionRoles = append(mentionRoles, m.RoleID.String())
		case m.Type == message.MentionTypeEveryone:
			everyone = true
		}
	}
	payload["mentions"] = map[string]any{"user_ids": mentionUsers, "role_ids": mentionRoles, "everyone": everyone}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return message.Message{}, err
	}

	batch := &pgx.Batch{}
	batch.Queue(SendMessageSQL,
		uuid.Must(uuid.NewV7()), communityPtr(in.CommunityID), in.ChannelID, in.MessageID, in.AuthorUserID, in.ClientMessageID,
		body, string(in.BodyFormat), in.ReplyToID, in.ThreadRootID, now, int16(len(in.AttachmentIDs)), in.StickerID, directID, string(kind))
	if len(in.Mentions) > 0 {
		ids := make([]uuid.UUID, len(in.Mentions))
		types := make([]string, len(in.Mentions))
		users := make([]*uuid.UUID, len(in.Mentions))
		roles := make([]*uuid.UUID, len(in.Mentions))
		for i, m := range in.Mentions {
			ids[i], types[i], users[i], roles[i] = uuid.Must(uuid.NewV7()), string(m.Type), m.UserID, m.RoleID
		}
		batch.Queue(SendMentionsSQL, in.MessageID, now, ids, types, users, roles)
	}
	if n := len(in.AttachmentIDs); n > 0 {
		attIDs := make([]uuid.UUID, n)
		for i := range attIDs {
			attIDs[i] = uuid.Must(uuid.NewV7())
		}
		batch.Queue(FinalizeAttachmentsSQL,
			in.AttachmentIDs, in.AuthorUserID, communityPtr(in.CommunityID), in.MessageID, now, attIDs, n, directID)
	}
	if in.StickerID != nil {
		batch.Queue(SendStickerRecentSQL, in.AuthorUserID, *in.StickerID, now)
	}
	if in.ThreadID != nil {
		batch.Queue(SendThreadReplySQL, *in.ThreadID, in.MessageID, in.ChannelID, now, uuid.Must(uuid.NewV7()), traceOf(ctx))
	}
	if in.Direct != nil {
		batch.Queue(SendDirectTouchSQL, in.Direct.ID, in.MessageID, now, uuid.Must(uuid.NewV7()), in.AuthorUserID)
	}
	batch.Queue(SendOutboxSQL, in.OutboxEventID, in.MessageID, now, payloadJSON, traceOf(ctx))

	br := r.pool.SendBatch(ctx, batch)
	var seq int64
	err = br.QueryRow().Scan(&seq)
	for i := 1; err == nil && i < batch.Len(); i++ {
		_, err = br.Exec()
	}
	if cerr := br.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return message.Message{}, mapSendErr(err)
	}

	author, client := in.AuthorUserID, in.ClientMessageID
	return message.Message{
		ID: in.MessageID, CommunityID: in.CommunityID, ChannelID: in.ChannelID, ChannelSeq: seq,
		AuthorUserID: &author, ClientMessageID: &client, BodyText: &body, BodyFormat: in.BodyFormat,
		ReplyToMessageID: in.ReplyToID, ThreadRootMessageID: in.ThreadRootID,
		Kind: kind, Status: message.StatusActive,
		AttachmentsCount: int16(len(in.AttachmentIDs)), StickerID: in.StickerID,
		ContentRevision: 1, ModerationState: message.ModerationVisible,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}, nil
}

// mapSendErr turns batch failures into domain errors. Any of them means the
// implicit transaction rolled back as a whole.
func mapSendErr(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch {
	case pgErr.Code == "23505" && pgErr.ConstraintName == "uq_messages_client_dedup":
		return errDedupConflict
	case pgErr.Code == assertSQLState && pgErr.Message == assertAttachmentCode:
		return ports.ErrAttachmentInvalid
	case pgErr.Code == assertSQLState && pgErr.Message == assertThreadCode:
		return ports.ErrThreadClosed
	case pgErr.Code == assertSQLState && pgErr.Message == assertReplyTargetCode:
		return ports.ErrReplyInvalid
	case pgErr.Code == assertSQLState && pgErr.Message == assertStickerCode:
		return ports.ErrStickerInvalid
	default:
		return err
	}
}
