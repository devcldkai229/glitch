package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DirectRepo persists messaging.direct_conversations (00014, GL-ADR-031).
type DirectRepo struct {
	pool *pgxpool.Pool
}

// NewDirectRepo constructs a DirectRepo.
func NewDirectRepo(pool *pgxpool.Pool) *DirectRepo { return &DirectRepo{pool: pool} }

const conversationCols = `id, user_low_id, user_high_id, created_by_user_id, last_message_id, last_message_at, created_at`

func orderPair(a, b uuid.UUID) (uuid.UUID, uuid.UUID) {
	if bytes.Compare(a[:], b[:]) < 0 {
		return a, b
	}
	return b, a
}

func scanConversation(row pgx.Row) (ports.Conversation, error) {
	var c ports.Conversation
	err := row.Scan(&c.ID, &c.UserLowID, &c.UserHighID, &c.CreatedBy, &c.LastMessageID, &c.LastMessageAt, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.Conversation{}, ports.ErrConversationNotFound
	}
	return c, err
}

// Open is one statement: insert the pair (uq_direct_conversations_pair) or,
// when it exists, clear actor's hidden_at; either way RETURNING the row.
// created reports whether this call inserted it.
func (r *DirectRepo) Open(ctx context.Context, actor, peer uuid.UUID, now time.Time) (ports.Conversation, bool, error) {
	low, high := orderPair(actor, peer)
	var c ports.Conversation
	var created bool
	err := r.pool.QueryRow(ctx, `
		INSERT INTO messaging.direct_conversations (id, user_low_id, user_high_id, created_by_user_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)
		ON CONFLICT (user_low_id, user_high_id) DO UPDATE
		   SET low_hidden_at  = CASE WHEN $4 = messaging.direct_conversations.user_low_id  THEN NULL ELSE messaging.direct_conversations.low_hidden_at END,
		       high_hidden_at = CASE WHEN $4 = messaging.direct_conversations.user_high_id THEN NULL ELSE messaging.direct_conversations.high_hidden_at END
		RETURNING `+conversationCols+`, (xmax = 0)`,
		uuid.Must(uuid.NewV7()), low, high, actor, now).
		Scan(&c.ID, &c.UserLowID, &c.UserHighID, &c.CreatedBy, &c.LastMessageID, &c.LastMessageAt, &c.CreatedAt, &created)
	if err != nil {
		return ports.Conversation{}, false, fmt.Errorf("postgres: open dm: %w", err)
	}
	return c, created, nil
}

// Get is a PK probe.
func (r *DirectRepo) Get(ctx context.Context, id uuid.UUID) (ports.Conversation, error) {
	c, err := scanConversation(r.pool.QueryRow(ctx,
		`SELECT `+conversationCols+` FROM messaging.direct_conversations WHERE id = $1`, id))
	if err != nil && !errors.Is(err, ports.ErrConversationNotFound) {
		return c, fmt.Errorf("postgres: get dm: %w", err)
	}
	return c, err
}

// FindPair probes uq_direct_conversations_pair.
func (r *DirectRepo) FindPair(ctx context.Context, a, b uuid.UUID) (ports.Conversation, error) {
	low, high := orderPair(a, b)
	c, err := scanConversation(r.pool.QueryRow(ctx,
		`SELECT `+conversationCols+` FROM messaging.direct_conversations WHERE user_low_id = $1 AND user_high_id = $2`, low, high))
	if err != nil && !errors.Is(err, ports.ErrConversationNotFound) {
		return c, fmt.Errorf("postgres: find dm pair: %w", err)
	}
	return c, err
}

// GetMany is one PK lookup with = ANY.
func (r *DirectRepo) GetMany(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ports.Conversation, error) {
	out := make(map[uuid.UUID]ports.Conversation, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT `+conversationCols+` FROM messaging.direct_conversations WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("postgres: get dms: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, err
		}
		out[c.ID] = c
	}
	return out, rows.Err()
}

// inboxSelect decorates a page of conversations (alias p, with peer,
// hidden_at, muted_until) with the badge and preview: channel_sequences by
// uq channel_id, read_cursors by uq (user_id, channel_id), the last message
// and its sticker by PK. Every join is one index probe per row.
const inboxSelect = `
	SELECT p.id, p.user_low_id, p.user_high_id, p.created_by_user_id, p.last_message_id, p.last_message_at, p.created_at,
	       p.peer, p.muted_until,
	       COALESCE(s.last_seq, 0), COALESCE(rc.last_read_seq, 0),
	       m.author_user_id,
	       CASE WHEN m.status = 'ACTIVE' AND m.moderation_state = 'VISIBLE' THEN left(m.body_text, 160) END,
	       st.name_en, COALESCE(m.attachments_count, 0) > 0, COALESCE(m.status <> 'ACTIVE', false)
	  FROM page p
	  LEFT JOIN messaging.channel_sequences s ON s.channel_id = p.id
	  LEFT JOIN messaging.read_cursors rc ON rc.user_id = $1 AND rc.channel_id = p.id
	  LEFT JOIN messaging.messages m ON m.id = p.last_message_id
	  LEFT JOIN messaging.stickers st ON st.id = m.sticker_id AND m.status = 'ACTIVE'
	 ORDER BY p.last_message_at DESC, p.id DESC`

func scanInbox(rows pgx.Rows) ([]ports.InboxItem, error) {
	defer rows.Close()
	var out []ports.InboxItem
	for rows.Next() {
		var it ports.InboxItem
		var body, sticker *string
		if err := rows.Scan(&it.ID, &it.UserLowID, &it.UserHighID, &it.CreatedBy, &it.LastMessageID, &it.LastMessageAt,
			&it.CreatedAt, &it.PeerUserID, &it.MutedUntil, &it.LastSeq, &it.LastReadSeq, &it.LastAuthorID,
			&body, &sticker, &it.LastHasFiles, &it.LastIsDeleted); err != nil {
			return nil, fmt.Errorf("postgres: scan inbox: %w", err)
		}
		if body != nil {
			it.LastBody = *body
		}
		if sticker != nil {
			it.LastSticker = *sticker
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Inbox pages the caller's conversations by activity. Each UNION ALL branch is
// an ordered range on idx_direct_conversations_{low,high}_activity with its own
// LIMIT; hidden rows (hidden_at >= last_message_at) are filtered in the range.
func (r *DirectRepo) Inbox(ctx context.Context, user uuid.UUID, cursor *ports.InboxCursor, limit int) ([]ports.InboxItem, error) {
	args := []any{user, limit}
	keyset := ""
	if cursor != nil {
		keyset = ` AND (last_message_at, id) < ($3, $4)`
		args = append(args, cursor.LastMessageAt, cursor.ID)
	}
	branch := func(side, other, hidden, muted string) string {
		return `(SELECT ` + conversationCols + `, ` + other + ` AS peer, ` + muted + ` AS muted_until
		           FROM messaging.direct_conversations
		          WHERE ` + side + ` = $1 AND last_message_at IS NOT NULL` + keyset + `
		            AND (` + hidden + ` IS NULL OR ` + hidden + ` < last_message_at)
		          ORDER BY last_message_at DESC, id DESC LIMIT $2)`
	}
	sql := `WITH page AS (` +
		branch("user_low_id", "user_high_id", "low_hidden_at", "low_muted_until") + ` UNION ALL ` +
		branch("user_high_id", "user_low_id", "high_hidden_at", "high_muted_until") +
		` ORDER BY last_message_at DESC, id DESC LIMIT $2)` + inboxSelect
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: dm inbox: %w", err)
	}
	return scanInbox(rows)
}

// InboxOne is the inbox row of one conversation the user is part of.
func (r *DirectRepo) InboxOne(ctx context.Context, user, id uuid.UUID) (ports.InboxItem, error) {
	rows, err := r.pool.Query(ctx, `WITH page AS (
		SELECT `+conversationCols+`,
		       CASE WHEN user_low_id = $1 THEN user_high_id ELSE user_low_id END AS peer,
		       CASE WHEN user_low_id = $1 THEN low_muted_until ELSE high_muted_until END AS muted_until
		  FROM messaging.direct_conversations WHERE id = $2 AND $1 IN (user_low_id, user_high_id))`+inboxSelect, user, id)
	if err != nil {
		return ports.InboxItem{}, fmt.Errorf("postgres: dm inbox one: %w", err)
	}
	items, err := scanInbox(rows)
	if err != nil {
		return ports.InboxItem{}, err
	}
	if len(items) == 0 {
		return ports.InboxItem{}, ports.ErrConversationNotFound
	}
	return items[0], nil
}

// Hide sets the caller's side of hidden_at (PK update).
func (r *DirectRepo) Hide(ctx context.Context, user, id uuid.UUID, now time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE messaging.direct_conversations
		   SET low_hidden_at  = CASE WHEN user_low_id  = $1 THEN $3 ELSE low_hidden_at END,
		       high_hidden_at = CASE WHEN user_high_id = $1 THEN $3 ELSE high_hidden_at END,
		       updated_at = $3, version = version + 1
		 WHERE id = $2 AND $1 IN (user_low_id, user_high_id)`, user, id, now)
	if err != nil {
		return fmt.Errorf("postgres: hide dm: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ports.ErrConversationNotFound
	}
	return nil
}

// UnreadTotal counts unread conversations among the caller's 200 most recent
// (both activity indexes, then one uq probe each into sequences and cursors).
func (r *DirectRepo) UnreadTotal(ctx context.Context, user uuid.UUID, max int) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `
		WITH page AS (
		  (SELECT id, last_message_at FROM messaging.direct_conversations
		    WHERE user_low_id = $1 AND last_message_at IS NOT NULL
		      AND (low_hidden_at IS NULL OR low_hidden_at < last_message_at)
		    ORDER BY last_message_at DESC, id DESC LIMIT 200)
		  UNION ALL
		  (SELECT id, last_message_at FROM messaging.direct_conversations
		    WHERE user_high_id = $1 AND last_message_at IS NOT NULL
		      AND (high_hidden_at IS NULL OR high_hidden_at < last_message_at)
		    ORDER BY last_message_at DESC, id DESC LIMIT 200))
		SELECT count(*) FROM (
		  SELECT 1 FROM page p
		    JOIN messaging.channel_sequences s ON s.channel_id = p.id
		    LEFT JOIN messaging.read_cursors rc ON rc.user_id = $1 AND rc.channel_id = p.id
		   WHERE s.last_seq > COALESCE(rc.last_read_seq, 0)
		   LIMIT $2) x`, user, max).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: dm unread total: %w", err)
	}
	return n, nil
}
