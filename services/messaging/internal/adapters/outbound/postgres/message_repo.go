package postgres

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a row is missing.
var ErrNotFound = errors.New("postgres: not found")

// ErrVersionConflict is returned on optimistic concurrency failure.
var ErrVersionConflict = errors.New("postgres: version conflict")

// MessageRepo implements ports.MessageRepository with pgx.
type MessageRepo struct {
	pool *pgxpool.Pool
}

// NewMessageRepo constructs a MessageRepo.
func NewMessageRepo(pool *pgxpool.Pool) *MessageRepo {
	return &MessageRepo{pool: pool}
}

const messageSelectCols = `
	id, community_id, channel_id, channel_seq, author_user_id, client_message_id,
	body_text, body_format, reply_to_message_id, thread_root_message_id, kind, status,
	content_revision, edited_at, deleted_at, delete_reason, pinned_at, attachments_count,
	expires_at, moderation_state, created_at, updated_at, version`

func scanMessage(row pgx.Row) (message.Message, error) {
	var m message.Message
	var bodyFormat, kind, status, modState string
	var deleteReason *string
	err := row.Scan(
		&m.ID, &m.CommunityID, &m.ChannelID, &m.ChannelSeq, &m.AuthorUserID, &m.ClientMessageID,
		&m.BodyText, &bodyFormat, &m.ReplyToMessageID, &m.ThreadRootMessageID, &kind, &status,
		&m.ContentRevision, &m.EditedAt, &m.DeletedAt, &deleteReason, &m.PinnedAt, &m.AttachmentsCount,
		&m.ExpiresAt, &modState, &m.CreatedAt, &m.UpdatedAt, &m.Version,
	)
	if err != nil {
		return message.Message{}, err
	}
	m.BodyFormat = message.BodyFormat(bodyFormat)
	m.Kind = message.Kind(kind)
	m.Status = message.Status(status)
	m.ModerationState = message.ModerationState(modState)
	if deleteReason != nil {
		dr := message.DeleteReason(*deleteReason)
		m.DeleteReason = &dr
	}
	return m, nil
}

// FindByClientDedup looks up uq_messages_client_dedup.
func (r *MessageRepo) FindByClientDedup(ctx context.Context, channelID, authorID, clientMessageID uuid.UUID) (message.Message, error) {
	m, err := scanMessage(r.pool.QueryRow(ctx, `
		SELECT `+messageSelectCols+`
		FROM messaging.messages
		WHERE channel_id=$1 AND author_user_id=$2 AND client_message_id=$3`,
		channelID, authorID, clientMessageID))
	if errors.Is(err, pgx.ErrNoRows) {
		return message.Message{}, ErrNotFound
	}
	return m, err
}

// GetByIDInChannel loads by PK + channel_id (IDOR guard).
func (r *MessageRepo) GetByIDInChannel(ctx context.Context, channelID, messageID uuid.UUID) (message.Message, error) {
	m, err := scanMessage(r.pool.QueryRow(ctx, `
		SELECT `+messageSelectCols+`
		FROM messaging.messages
		WHERE id=$1 AND channel_id=$2`, messageID, channelID))
	if errors.Is(err, pgx.ErrNoRows) {
		return message.Message{}, ErrNotFound
	}
	return m, err
}

// LastSeq reads channel_sequences.last_seq (0 if missing).
func (r *MessageRepo) LastSeq(ctx context.Context, channelID uuid.UUID) (int64, error) {
	var seq int64
	err := r.pool.QueryRow(ctx, `
		SELECT last_seq FROM messaging.channel_sequences WHERE channel_id=$1`, channelID).Scan(&seq)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return seq, err
}

// ListBefore loads timeline history (thread roots only) via uq_messages_channel_seq DESC.
func (r *MessageRepo) ListBefore(ctx context.Context, channelID uuid.UUID, beforeSeq int64, limit int) ([]message.Message, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+messageSelectCols+`
		FROM messaging.messages
		WHERE channel_id=$1 AND channel_seq < $2 AND thread_root_message_id IS NULL
		ORDER BY channel_seq DESC
		LIMIT $3`, channelID, beforeSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectMessages(rows)
}

// ListAfter loads backfill (all seq including thread replies) ASC.
func (r *MessageRepo) ListAfter(ctx context.Context, channelID uuid.UUID, afterSeq int64, limit int) ([]message.Message, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+messageSelectCols+`
		FROM messaging.messages
		WHERE channel_id=$1 AND channel_seq > $2
		ORDER BY channel_seq ASC
		LIMIT $3`, channelID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectMessages(rows)
}

func collectMessages(rows pgx.Rows) ([]message.Message, error) {
	var out []message.Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Send allocates seq + inserts message + mentions + outbox in one TX (plan §5.1).
func (r *MessageRepo) Send(ctx context.Context, in ports.SendInput) (message.Message, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return message.Message{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	seqRowID := uuid.Must(uuid.NewV7())

	batch := &pgx.Batch{}
	batch.Queue(`
		INSERT INTO messaging.channel_sequences (id, channel_id, community_id, last_seq, updated_at_source, created_at, updated_at)
		VALUES ($1, $2, $3, 1, $4, $4, $4)
		ON CONFLICT (channel_id) DO UPDATE
		   SET last_seq = messaging.channel_sequences.last_seq + 1,
		       updated_at_source = EXCLUDED.updated_at_source,
		       updated_at = EXCLUDED.updated_at,
		       version = messaging.channel_sequences.version + 1
		RETURNING last_seq`, seqRowID, in.ChannelID, in.CommunityID, now)
	br := tx.SendBatch(ctx, batch)
	var seq int64
	if err := br.QueryRow().Scan(&seq); err != nil {
		_ = br.Close()
		return message.Message{}, err
	}
	if err := br.Close(); err != nil {
		return message.Message{}, err
	}

	body := in.BodyText
	_, err = tx.Exec(ctx, `
		INSERT INTO messaging.messages (
			id, community_id, channel_id, channel_seq, author_user_id, client_message_id,
			body_text, body_format, reply_to_message_id, kind, status, attachments_count, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'USER','ACTIVE',$11,$10,$10)`,
		in.MessageID, in.CommunityID, in.ChannelID, seq, in.AuthorUserID, in.ClientMessageID,
		body, string(in.BodyFormat), in.ReplyToID, now, int16(len(in.AttachmentIDs)),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return message.Message{}, errDedupConflict
		}
		return message.Message{}, err
	}

	for _, ment := range in.Mentions {
		mid := uuid.Must(uuid.NewV7())
		_, err = tx.Exec(ctx, `
			INSERT INTO messaging.message_mentions (
				id, message_id, mentioned_user_id, mention_type, mentioned_role_id, created_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$6)
			ON CONFLICT DO NOTHING`,
			mid, in.MessageID, ment.UserID, string(ment.Type), ment.RoleID, now,
		)
		if err != nil {
			return message.Message{}, err
		}
	}

	in.Now = now
	// After the message row (FK) and before COMMIT: a bad id rolls back the seq too (M3).
	if err := finalizeAttachments(ctx, tx, in); err != nil {
		return message.Message{}, err
	}

	if err := insertOutbox(ctx, tx, outboxEvent{
		ID: in.OutboxEventID, AggregateType: "message", AggregateID: in.MessageID,
		AggregateVersion: int64Ptr(1), EventType: "message.created", At: now,
		Payload: map[string]any{
			"id": in.MessageID.String(), "channel_id": in.ChannelID.String(),
			"community_id": in.CommunityID.String(), "seq": seq,
			"author_id": in.AuthorUserID.String(), "body": body, "format": string(in.BodyFormat),
			"attachment_ids": in.AttachmentIDs,
		},
	}); err != nil {
		return message.Message{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return message.Message{}, err
	}

	author := in.AuthorUserID
	client := in.ClientMessageID
	return message.Message{
		ID: in.MessageID, CommunityID: in.CommunityID, ChannelID: in.ChannelID, ChannelSeq: seq,
		AuthorUserID: &author, ClientMessageID: &client, BodyText: &body, BodyFormat: in.BodyFormat,
		ReplyToMessageID: in.ReplyToID, Kind: message.KindUser, Status: message.StatusActive,
		AttachmentsCount: int16(len(in.AttachmentIDs)),
		ContentRevision:  1, ModerationState: message.ModerationVisible,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}, nil
}

var errDedupConflict = errors.New("postgres: client dedup conflict")

// IsDedupConflict reports a unique violation on client_message_id.
func IsDedupConflict(err error) bool {
	return errors.Is(err, errDedupConflict) || isUniqueViolation(err)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// Enrich builds MessageDTOs with optional RTT2 batch (reactions / reply preview / threads).
func (r *MessageRepo) Enrich(ctx context.Context, viewerID uuid.UUID, msgs []message.Message) ([]ports.MessageDTO, error) {
	if len(msgs) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(msgs))
	replyIDs := make([]uuid.UUID, 0)
	var withAttachments []uuid.UUID
	for _, m := range msgs {
		ids = append(ids, m.ID)
		if m.ReplyToMessageID != nil {
			replyIDs = append(replyIDs, *m.ReplyToMessageID)
		}
		if m.AttachmentsCount > 0 && m.Status != message.StatusDeleted {
			withAttachments = append(withAttachments, m.ID)
		}
	}

	batch := &pgx.Batch{}
	batch.Queue(`
		SELECT message_id, emoji_key, count, created_at FROM messaging.message_reaction_counts
		WHERE message_id = ANY($1) AND count > 0`, ids)
	batch.Queue(`
		SELECT message_id, emoji_key FROM messaging.message_reactions
		WHERE message_id = ANY($1) AND user_id = $2 AND active`, ids, viewerID)
	if len(replyIDs) > 0 {
		batch.Queue(`
			SELECT id, channel_seq, author_user_id, left(COALESCE(body_text,''), 120)
			FROM messaging.messages WHERE id = ANY($1)`, replyIDs)
	}
	batch.Queue(`
		SELECT root_message_id, id, reply_count, last_reply_seq, state
		FROM messaging.threads WHERE root_message_id = ANY($1)`, ids)
	if len(withAttachments) > 0 {
		// Only messages whose attachments_count > 0 (plan §5.2): prefix of
		// uq_message_attachments_message_asset, assets by PK. Ordered in Go.
		batch.Queue(EnrichAttachmentsSQL, withAttachments)
	}

	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	type reactKey struct {
		MID   uuid.UUID
		Emoji string
	}
	type tally struct {
		emoji string
		count int64
		first time.Time
	}
	// Grouped per message during the scan: O(rows), ≤ maxDistinctReactions per message.
	tallies := map[uuid.UUID][]tally{}
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var mid uuid.UUID
		var t tally
		if err := rows.Scan(&mid, &t.emoji, &t.count, &t.first); err != nil {
			rows.Close()
			return nil, err
		}
		tallies[mid] = append(tallies[mid], t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	mine := map[reactKey]bool{}
	rows, err = br.Query()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var mid uuid.UUID
		var emoji string
		if err := rows.Scan(&mid, &emoji); err != nil {
			rows.Close()
			return nil, err
		}
		mine[reactKey{mid, emoji}] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	replies := map[uuid.UUID]ports.ReplyPreview{}
	if len(replyIDs) > 0 {
		rows, err = br.Query()
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var p ports.ReplyPreview
			if err := rows.Scan(&p.ID, &p.Seq, &p.AuthorID, &p.Snippet); err != nil {
				rows.Close()
				return nil, err
			}
			replies[p.ID] = p
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	threads := map[uuid.UUID]ports.ThreadSummary{}
	rows, err = br.Query()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var root, tid uuid.UUID
		var replyCount int64
		var lastSeq *int64
		var state string
		if err := rows.Scan(&root, &tid, &replyCount, &lastSeq, &state); err != nil {
			rows.Close()
			return nil, err
		}
		threads[root] = ports.ThreadSummary{ID: tid, ReplyCount: replyCount, LastReplySeq: lastSeq}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	attachments := map[uuid.UUID][]ports.AttachmentDTO{}
	if len(withAttachments) > 0 {
		if attachments, err = scanEnrichAttachments(br); err != nil {
			return nil, err
		}
	}

	out := make([]ports.MessageDTO, 0, len(msgs))
	for _, m := range msgs {
		dto := toDTO(m)
		if m.ReplyToMessageID != nil {
			if p, ok := replies[*m.ReplyToMessageID]; ok {
				dto.ReplyTo = &p
			}
		}
		if th, ok := threads[m.ID]; ok {
			dto.Thread = &th
		}
		if ts := tallies[m.ID]; len(ts) > 0 {
			// Stable order: emoji that appeared first stays first (sorted in Go: ≤20 items, no SQL Sort).
			sort.Slice(ts, func(i, j int) bool {
				if !ts[i].first.Equal(ts[j].first) {
					return ts[i].first.Before(ts[j].first)
				}
				return ts[i].emoji < ts[j].emoji
			})
			reacts := make([]ports.ReactionSummary, len(ts))
			for i, t := range ts {
				reacts[i] = ports.ReactionSummary{Emoji: t.emoji, Count: t.count, Me: mine[reactKey{m.ID, t.emoji}]}
			}
			dto.Reactions = reacts
		}
		if as := attachments[m.ID]; len(as) > 0 {
			dto.Attachments = as
		}
		out = append(out, dto)
	}
	return out, nil
}

func toDTO(m message.Message) ports.MessageDTO {
	deleted := m.Status == message.StatusDeleted
	var body *string
	if !deleted {
		body = m.BodyText
	}
	return ports.MessageDTO{
		ID: m.ID, ChannelID: m.ChannelID, Seq: m.ChannelSeq, AuthorID: m.AuthorUserID,
		Kind: string(m.Kind), Body: body, Format: string(m.BodyFormat),
		EditedAt: m.EditedAt, Deleted: deleted, Pinned: m.PinnedAt != nil,
		CreatedAt: m.CreatedAt, Version: m.Version, Attachments: []ports.AttachmentDTO{}, Reactions: []ports.ReactionSummary{},
	}
}

// Edit updates body with If-Match version and writes a revision + outbox.
func (r *MessageRepo) Edit(ctx context.Context, channelID, messageID, authorID uuid.UUID, newBody string, expectedVersion int64, revisionID, outboxID uuid.UUID, now time.Time) (message.Message, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return message.Message{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cur, err := scanMessage(tx.QueryRow(ctx, `
		SELECT `+messageSelectCols+`
		FROM messaging.messages
		WHERE id=$1 AND channel_id=$2 FOR UPDATE`, messageID, channelID))
	if errors.Is(err, pgx.ErrNoRows) {
		return message.Message{}, ErrNotFound
	}
	if err != nil {
		return message.Message{}, err
	}
	if cur.AuthorUserID == nil || *cur.AuthorUserID != authorID || cur.Status != message.StatusActive {
		return message.Message{}, ErrNotFound
	}
	if cur.Version != expectedVersion {
		return message.Message{}, ErrVersionConflict
	}
	prev := ""
	if cur.BodyText != nil {
		prev = *cur.BodyText
	}
	tag, err := tx.Exec(ctx, `
		UPDATE messaging.messages
		   SET body_text=$1, content_revision=content_revision+1, edited_at=$2,
		       version=version+1, updated_at=$2
		 WHERE id=$3 AND channel_id=$4 AND version=$5`,
		newBody, now, messageID, channelID, expectedVersion)
	if err != nil {
		return message.Message{}, err
	}
	if tag.RowsAffected() == 0 {
		return message.Message{}, ErrVersionConflict
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO messaging.message_revisions (
			id, message_id, revision, editor_user_id, previous_body, new_body, edited_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$7)`,
		revisionID, messageID, cur.ContentRevision, authorID, prev, newBody, now,
	)
	if err != nil {
		return message.Message{}, err
	}
	if err := insertOutbox(ctx, tx, outboxEvent{
		ID: outboxID, AggregateType: "message", AggregateID: messageID,
		AggregateVersion: int64Ptr(int64(cur.ContentRevision) + 1), EventType: "message.edited", At: now,
		Payload: map[string]any{
			"id": messageID.String(), "channel_id": channelID.String(),
			"content_revision": cur.ContentRevision + 1, "body": newBody,
		},
	}); err != nil {
		return message.Message{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return message.Message{}, err
	}
	cur.BodyText = &newBody
	cur.ContentRevision++
	cur.Version++
	cur.EditedAt = &now
	cur.UpdatedAt = now
	return cur, nil
}

// Delete tombstones a message (author or moderator).
func (r *MessageRepo) Delete(ctx context.Context, channelID, messageID, actorID uuid.UUID, asModerator bool, outboxID uuid.UUID, now time.Time) (message.Message, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return message.Message{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cur, err := scanMessage(tx.QueryRow(ctx, `
		SELECT `+messageSelectCols+`
		FROM messaging.messages
		WHERE id=$1 AND channel_id=$2 FOR UPDATE`, messageID, channelID))
	if errors.Is(err, pgx.ErrNoRows) {
		return message.Message{}, ErrNotFound
	}
	if err != nil {
		return message.Message{}, err
	}
	if cur.Status == message.StatusDeleted {
		return cur, nil
	}
	isAuthor := cur.AuthorUserID != nil && *cur.AuthorUserID == actorID
	if !isAuthor && !asModerator {
		return message.Message{}, ErrNotFound
	}
	reason := message.DeleteReasonUser
	if asModerator && !isAuthor {
		reason = message.DeleteReasonModerator
	}
	_, err = tx.Exec(ctx, `
		UPDATE messaging.messages
		   SET status='DELETED', body_text=NULL, deleted_at=$1, delete_reason=$2,
		       pinned_at=NULL, version=version+1, updated_at=$1
		 WHERE id=$3 AND channel_id=$4`,
		now, string(reason), messageID, channelID)
	if err != nil {
		return message.Message{}, err
	}
	_, _ = tx.Exec(ctx, `
		UPDATE messaging.message_revisions
		   SET previous_body=NULL, new_body=NULL
		 WHERE message_id=$1`, messageID)
	_, _ = tx.Exec(ctx, `
		DELETE FROM messaging.message_pins WHERE channel_id=$1 AND message_id=$2`, channelID, messageID)

	if err := insertOutbox(ctx, tx, outboxEvent{
		ID: outboxID, AggregateType: "message", AggregateID: messageID,
		AggregateVersion: int64Ptr(cur.Version + 1), EventType: "message.deleted", At: now,
		Payload: map[string]any{
			"id": messageID.String(), "channel_id": channelID.String(),
			"seq": cur.ChannelSeq, "deleted": true,
		},
	}); err != nil {
		return message.Message{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return message.Message{}, err
	}
	cur.Status = message.StatusDeleted
	cur.BodyText = nil
	cur.DeletedAt = &now
	cur.DeleteReason = &reason
	cur.PinnedAt = nil
	cur.Version++
	cur.UpdatedAt = now
	return cur, nil
}

// Ensure MessageRepo satisfies the port (compile-time).
var _ ports.MessageRepository = (*MessageRepo)(nil)
