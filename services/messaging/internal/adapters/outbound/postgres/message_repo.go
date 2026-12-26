package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a row is missing. It wraps ports.ErrNotFound so
// use cases written after DRIFT-11 test the port sentinel, not this package.
var ErrNotFound = fmt.Errorf("postgres: %w", ports.ErrNotFound)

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
	expires_at, moderation_state, created_at, updated_at, version, sticker_id`

// scanMessage scans messageSelectCols; prefix receives columns selected before them.
func scanMessage(row pgx.Row, prefix ...any) (message.Message, error) {
	var m message.Message
	var bodyFormat, kind, status, modState string
	var deleteReason *string
	err := row.Scan(append(prefix,
		&m.ID, &m.CommunityID, &m.ChannelID, &m.ChannelSeq, &m.AuthorUserID, &m.ClientMessageID,
		&m.BodyText, &bodyFormat, &m.ReplyToMessageID, &m.ThreadRootMessageID, &kind, &status,
		&m.ContentRevision, &m.EditedAt, &m.DeletedAt, &deleteReason, &m.PinnedAt, &m.AttachmentsCount,
		&m.ExpiresAt, &modState, &m.CreatedAt, &m.UpdatedAt, &m.Version, &m.StickerID,
	)...)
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

var errDedupConflict = fmt.Errorf("postgres: %w", ports.ErrDedupConflict)

// IsDedupConflict reports a unique violation on client_message_id.
func IsDedupConflict(err error) bool {
	return errors.Is(err, errDedupConflict) || isUniqueViolation(err)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

const myReactionsSQL = `
		SELECT message_id, emoji_key FROM messaging.message_reactions
		WHERE message_id = ANY($1) AND user_id = $2 AND active`

// MyReactions reads the viewer's own reactions on a page.
func (r *MessageRepo) MyReactions(ctx context.Context, viewerID uuid.UUID, messageIDs []uuid.UUID) (map[uuid.UUID][]string, error) {
	rows, err := r.pool.Query(ctx, myReactionsSQL, messageIDs, viewerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]string{}
	for rows.Next() {
		var mid uuid.UUID
		var emoji string
		if err := rows.Scan(&mid, &emoji); err != nil {
			return nil, err
		}
		out[mid] = append(out[mid], emoji)
	}
	return out, rows.Err()
}

// Enrich builds MessageDTOs with optional RTT2 batch (reactions / reply preview / threads).
func (r *MessageRepo) Enrich(ctx context.Context, viewerID uuid.UUID, msgs []message.Message) ([]ports.MessageDTO, error) {
	if len(msgs) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(msgs))
	replyIDs := make([]uuid.UUID, 0)
	var withAttachments, stickerIDs []uuid.UUID
	for _, m := range msgs {
		if m.StickerID != nil && m.Status != message.StatusDeleted {
			stickerIDs = append(stickerIDs, *m.StickerID)
		}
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
	if viewerID != uuid.Nil {
		batch.Queue(myReactionsSQL, ids, viewerID)
	}
	if len(replyIDs) > 0 {
		batch.Queue(`
			SELECT m.id, m.channel_id, m.channel_seq, m.author_user_id,
			       CASE WHEN m.status = 'ACTIVE' AND m.moderation_state = 'VISIBLE'
			            THEN COALESCE(NULLIF(left(COALESCE(m.body_text,''), 120), ''),
			                          (SELECT '[sticker] ' || st.name_en FROM messaging.stickers st WHERE st.id = m.sticker_id),
			                          '')
			            ELSE '' END
			FROM messaging.messages m WHERE m.id = ANY($1)`, replyIDs)
	}
	batch.Queue(`
		SELECT root_message_id, id, reply_count, last_reply_seq, state
		FROM messaging.threads WHERE root_message_id = ANY($1)`, ids)
	if len(withAttachments) > 0 {
		// Only messages whose attachments_count > 0 (plan §5.2): prefix of
		// uq_message_attachments_message_asset, assets by PK. Ordered in Go.
		batch.Queue(EnrichAttachmentsSQL, withAttachments)
	}
	if len(stickerIDs) > 0 {
		// Sticker + pack by PK (≤ page size rows).
		batch.Queue(`
			SELECT st.id, st.pack_id, p.name_en, st.name_en, st.name_vi, st.emoji, st.animated, st.width, st.height
			FROM messaging.stickers st JOIN messaging.sticker_packs p ON p.id = st.pack_id
			WHERE st.id = ANY($1)`, stickerIDs)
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
	if viewerID != uuid.Nil {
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
	}

	type preview struct {
		ports.ReplyPreview
		channelID uuid.UUID
	}
	replies := map[uuid.UUID]preview{}
	if len(replyIDs) > 0 {
		rows, err = br.Query()
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var p preview
			if err := rows.Scan(&p.ID, &p.channelID, &p.Seq, &p.AuthorID, &p.Snippet); err != nil {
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
	stickers := map[uuid.UUID]ports.StickerRef{}
	if len(stickerIDs) > 0 {
		rows, err = br.Query()
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var s ports.StickerRef
			if err := rows.Scan(&s.ID, &s.PackID, &s.PackName, &s.Name, &s.NameVi, &s.Emoji, &s.Animated, &s.Width, &s.Height); err != nil {
				rows.Close()
				return nil, err
			}
			stickers[s.ID] = s
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	out := make([]ports.MessageDTO, 0, len(msgs))
	for _, m := range msgs {
		dto := toDTO(m)
		if m.ReplyToMessageID != nil {
			// Defense in depth (send already enforces it): never preview another channel.
			if p, ok := replies[*m.ReplyToMessageID]; ok && p.channelID == m.ChannelID {
				rp := p.ReplyPreview
				dto.ReplyTo = &rp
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
		if m.StickerID != nil && m.Status != message.StatusDeleted {
			if s, ok := stickers[*m.StickerID]; ok {
				dto.Sticker = &s
			}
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
		EditedAt: m.EditedAt, Deleted: deleted, Pinned: m.PinnedAt != nil, ModerationState: string(m.ModerationState),
		CreatedAt: m.CreatedAt, Version: m.Version, Attachments: []ports.AttachmentDTO{}, Reactions: []ports.ReactionSummary{},
	}
}

// Ensure MessageRepo satisfies the port (compile-time).
var _ ports.MessageRepository = (*MessageRepo)(nil)
