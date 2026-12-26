package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FeedRepo reads Home feed slices (GL-ADR-033) for channels the caller was
// already allowed to read: latest root messages (announcements), latest
// images (highlights) and the busiest threads. Every query is a per-channel
// LATERAL on an index ending in the ORDER BY column.
type FeedRepo struct {
	pool *pgxpool.Pool
}

// NewFeedRepo shares the service pool.
func NewFeedRepo(pool *pgxpool.Pool) *FeedRepo { return &FeedRepo{pool: pool} }

// FeedMessage is one root message preview.
type FeedMessage struct {
	ID, ChannelID, AuthorID uuid.UUID
	Seq                     int64
	Body                    string
	Attachments             int
	CreatedAt               time.Time
	StickerID               *uuid.UUID
}

// FeedMedia is one image attachment (CLEAN, with known dimensions).
type FeedMedia struct {
	AssetID, MessageID, ChannelID, AuthorID uuid.UUID
	ContentType                             string
	Width, Height                           int
	CreatedAt                               time.Time
}

// FeedThread is one thread of a channel.
type FeedThread struct {
	ID, ChannelID, RootMessageID uuid.UUID
	CreatedBy                    uuid.UUID
	Name                         string
	ReplyCount                   int
	UpdatedAt                    time.Time
}

// Latest returns up to perChannel newest root messages per channel
// (uq_messages_channel_seq backwards; thread replies and tombstones skipped).
func (r *FeedRepo) Latest(ctx context.Context, channelIDs []uuid.UUID, perChannel int, since time.Time) ([]FeedMessage, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT m.id, m.channel_id, m.author_user_id, m.channel_seq, left(coalesce(m.body_text, ''), 280),
		       m.attachments_count, m.created_at, m.sticker_id
		FROM unnest($1::uuid[]) AS c(id)
		CROSS JOIN LATERAL (
		    SELECT id, channel_id, author_user_id, channel_seq, body_text, attachments_count, created_at, sticker_id
		    FROM messaging.messages
		    WHERE channel_id = c.id AND deleted_at IS NULL AND thread_root_message_id IS NULL AND created_at >= $3
		    ORDER BY channel_seq DESC
		    LIMIT $2) m
		ORDER BY m.created_at DESC`, channelIDs, perChannel, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FeedMessage, error) {
		var m FeedMessage
		err := row.Scan(&m.ID, &m.ChannelID, &m.AuthorID, &m.Seq, &m.Body, &m.Attachments, &m.CreatedAt, &m.StickerID)
		return m, err
	})
}

// Media returns up to perChannel newest image attachments per channel
// (idx_messages_channel_media, then the attachment rows of those messages).
func (r *FeedRepo) Media(ctx context.Context, channelIDs []uuid.UUID, perChannel int, since time.Time) ([]FeedMedia, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT a.id, m.id, m.channel_id, m.author_user_id, a.content_type, a.width_px, a.height_px, m.created_at
		FROM unnest($1::uuid[]) AS c(id)
		CROSS JOIN LATERAL (
		    SELECT id, channel_id, author_user_id, created_at
		    FROM messaging.messages
		    WHERE channel_id = c.id AND attachments_count > 0 AND deleted_at IS NULL AND created_at >= $3
		    ORDER BY channel_seq DESC
		    LIMIT $2 * 2) m
		JOIN messaging.message_attachments ma ON ma.message_id = m.id
		JOIN messaging.uploaded_assets a ON a.id = ma.asset_id
		WHERE a.scan_state = 'CLEAN' AND a.deleted_at IS NULL AND a.content_type LIKE 'image/%'
		  AND a.content_type <> 'image/svg+xml' AND a.width_px > 0 AND a.height_px > 0
		ORDER BY m.created_at DESC
		LIMIT 60`, channelIDs, perChannel, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FeedMedia, error) {
		var m FeedMedia
		err := row.Scan(&m.AssetID, &m.MessageID, &m.ChannelID, &m.AuthorID, &m.ContentType, &m.Width, &m.Height, &m.CreatedAt)
		return m, err
	})
}

// Threads returns the most recently active open threads per channel
// (idx_threads_channel_state_updated).
func (r *FeedRepo) Threads(ctx context.Context, channelIDs []uuid.UUID, perChannel int, since time.Time) ([]FeedThread, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.channel_id, t.root_message_id, t.created_by_user_id, coalesce(t.name, ''), t.reply_count, t.updated_at
		FROM unnest($1::uuid[]) AS c(id)
		CROSS JOIN LATERAL (
		    SELECT id, channel_id, root_message_id, created_by_user_id, name, reply_count, updated_at
		    FROM messaging.threads
		    WHERE channel_id = c.id AND state = 'OPEN' AND updated_at >= $3
		    ORDER BY updated_at DESC, id DESC
		    LIMIT $2) t
		ORDER BY t.reply_count DESC, t.updated_at DESC`, channelIDs, perChannel, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FeedThread, error) {
		var t FeedThread
		err := row.Scan(&t.ID, &t.ChannelID, &t.RootMessageID, &t.CreatedBy, &t.Name, &t.ReplyCount, &t.UpdatedAt)
		return t, err
	})
}
