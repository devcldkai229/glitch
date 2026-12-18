package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store implements ports.Store and ports.PreferenceStore with pgx: keyset
// paging, batch upserts and outbox-in-transaction are SQL features (database
// rule "GORM or SQL").
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps a pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ ports.Store = (*Store)(nil)
var _ ports.PreferenceStore = (*Store)(nil)

const itemCols = `id, notification_type, community_id, channel_id, actor_user_id, object_type, object_id,
	object_seq, thread_id, title, body_preview, read_at, created_at`

func scanItem(row pgx.Row) (ports.Item, error) {
	var it ports.Item
	var typ string
	err := row.Scan(&it.ID, &typ, &it.CommunityID, &it.ChannelID, &it.ActorID, &it.ObjectType, &it.ObjectID,
		&it.ObjectSeq, &it.ThreadID, &it.Title, &it.BodyPreview, &it.ReadAt, &it.CreatedAt)
	it.Type = notification.Type(typ)
	return it, err
}

func collectItems(rows pgx.Rows) ([]ports.Item, error) {
	defer rows.Close()
	var out []ports.Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func uuidText(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func strText(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// InsertSQL fans one event out in one statement: rows arrive as parallel
// text arrays ("" = NULL), the natural unique key drops redeliveries (N1),
// and only inserted rows get a notification.created outbox event (keyed by
// the notification id, so a replay cannot push twice) and, when the recipient
// has a phone registered, a MOBILE_PUSH delivery.
const InsertSQL = `
	WITH input AS (
	    SELECT * FROM unnest($1::uuid[], $2::uuid[], $3::uuid[], $4::text[], $5::text[], $6::text[], $7::text[],
	                         $8::text[], $9::text[], $10::text[], $11::text[], $12::text[], $13::text[], $14::text[],
	                         $17::uuid[])
	        AS t(id, recipient, source_event_id, notification_type, community_id, channel_id, actor_user_id,
	             object_type, object_id, object_seq, thread_id, title, body_preview, expires_at, push_delivery_id)
	), ins AS (
	    INSERT INTO notification.notifications (id, recipient_user_id, source_event_id, notification_type,
	        community_id, channel_id, actor_user_id, object_type, object_id, object_seq, thread_id,
	        title, body_preview, expires_at, state, created_at, updated_at)
	    SELECT i.id, i.recipient, i.source_event_id, i.notification_type,
	           NULLIF(i.community_id, '')::uuid, NULLIF(i.channel_id, '')::uuid, NULLIF(i.actor_user_id, '')::uuid,
	           NULLIF(i.object_type, ''), NULLIF(i.object_id, '')::uuid, NULLIF(i.object_seq, '')::bigint,
	           NULLIF(i.thread_id, '')::uuid, NULLIF(i.title, ''),
	           CASE WHEN ms.message_id IS NOT NULL THEN ms.preview ELSE NULLIF(i.body_preview, '') END,
	           NULLIF(i.expires_at, '')::timestamptz, 'PENDING', $15, $15
	      FROM input i
	      -- Out of order: a later edit's preview wins; a deleted message creates nothing.
	      LEFT JOIN notification.message_states ms
	             ON i.object_type = 'message' AND ms.message_id = NULLIF(i.object_id, '')::uuid
	     WHERE ms.deleted IS NOT TRUE
	    ON CONFLICT ON CONSTRAINT uq_notifications_idempotency DO NOTHING
	    RETURNING ` + itemCols + `, recipient_user_id
	), ob AS (
	    INSERT INTO notification.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
	        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
	    SELECT ins.id, 'notification', ins.id, 1, 'notification.created', 1, $15, $15,
	           jsonb_build_object('user_id', ins.recipient_user_id, 'notification', jsonb_build_object(
	               'id', ins.id, 'type', ins.notification_type, 'community_id', ins.community_id,
	               'channel_id', ins.channel_id, 'actor_user_id', ins.actor_user_id,
	               'object_type', ins.object_type, 'object_id', ins.object_id, 'object_seq', ins.object_seq,
	               'thread_id', ins.thread_id, 'title', ins.title, 'body_preview', ins.body_preview,
	               'created_at', ins.created_at)), $15, $16
	      FROM ins
	    RETURNING 1
	), push AS (
	    -- Mobile push (GL-ADR-069): one MOBILE_PUSH delivery per inserted row
	    -- whose recipient has a registered device (idx_push_devices_user).
	    -- The dispatcher sends generic text only, never body_preview.
	    INSERT INTO notification.notification_deliveries (id, notification_id, transport, state,
	        next_attempt_at, created_at, updated_at)
	    SELECT i.push_delivery_id, ins.id, 'MOBILE_PUSH', 'PENDING', $15, $15, $15
	      FROM ins JOIN input i ON i.id = ins.id
	     WHERE EXISTS (SELECT 1 FROM notification.push_devices d
	                    WHERE d.user_id = ins.recipient_user_id)
	    ON CONFLICT ON CONSTRAINT uq_notification_deliveries_transport DO NOTHING
	    RETURNING 1
	), wake AS (
	    SELECT pg_notify('notification_outbox', '') WHERE EXISTS (SELECT 1 FROM ob)
	)
	SELECT ` + itemCols + ` FROM ins, (SELECT count(*) FROM wake) w`

// Insert implements ports.Store.
func (s *Store) Insert(ctx context.Context, rows []ports.NewNotification, now time.Time) ([]ports.Item, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	n := len(rows)
	ids, recips, srcs, pushIDs := make([]uuid.UUID, n), make([]uuid.UUID, n), make([]uuid.UUID, n), make([]uuid.UUID, n)
	cols := make([][]string, 11)
	for i := range cols {
		cols[i] = make([]string, n)
	}
	for i, r := range rows {
		ids[i], recips[i], srcs[i] = r.ID, r.RecipientID, r.SourceEventID
		// UUIDv7 made in Go; used only when the recipient has a device.
		pushIDs[i] = uuid.Must(uuid.NewV7())
		cols[0][i] = string(r.Type)
		cols[1][i] = uuidText(r.CommunityID)
		cols[2][i] = uuidText(r.ChannelID)
		cols[3][i] = uuidText(r.ActorID)
		cols[4][i] = strText(r.ObjectType)
		cols[5][i] = uuidText(r.ObjectID)
		if r.ObjectSeq != nil {
			cols[6][i] = strconv.FormatInt(*r.ObjectSeq, 10)
		}
		cols[7][i] = uuidText(r.ThreadID)
		cols[8][i] = strText(r.Title)
		cols[9][i] = strText(r.BodyPreview)
		if r.ExpiresAt != nil {
			cols[10][i] = r.ExpiresAt.UTC().Format(time.RFC3339Nano)
		}
	}
	res, err := s.pool.Query(ctx, InsertSQL, ids, recips, srcs, cols[0], cols[1], cols[2], cols[3], cols[4],
		cols[5], cols[6], cols[7], cols[8], cols[9], cols[10], now, traceOf(ctx), pushIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: insert notifications: %w", err)
	}
	return collectItems(res)
}

// MessageChangedSQL records the message's latest state (an edit applies only
// with a higher revision; a delete is final), then applies it to the
// message's live notifications and strips the old preview from their
// notification.created outbox payloads (published rows linger 24h).
const MessageChangedSQL = `
	WITH st AS (
	    INSERT INTO notification.message_states AS s (message_id, revision, preview, deleted, updated_at)
	    VALUES ($1, $2, CASE WHEN $4 THEN NULL ELSE $3 END, $4, $5)
	    ON CONFLICT (message_id) DO UPDATE
	       SET revision = GREATEST(s.revision, EXCLUDED.revision), preview = EXCLUDED.preview,
	           deleted = EXCLUDED.deleted, updated_at = EXCLUDED.updated_at
	     WHERE NOT s.deleted AND (EXCLUDED.deleted OR EXCLUDED.revision > s.revision)
	    RETURNING deleted, preview
	), upd AS (
	    UPDATE notification.notifications n
	       SET body_preview = st.preview, state = CASE WHEN st.deleted THEN 'CANCELLED' ELSE n.state END,
	           version = n.version + 1, updated_at = $5
	      FROM st
	     WHERE n.object_type = 'message' AND n.object_id = $1 AND n.state <> 'CANCELLED'
	    RETURNING n.id
	), scrub AS (
	    UPDATE notification.outbox_events o SET payload = o.payload #- '{notification,body_preview}'
	      FROM upd
	     WHERE o.event_id = upd.id AND o.event_type = 'notification.created'
	    RETURNING 1
	)
	SELECT (SELECT count(*) FROM upd), (SELECT count(*) FROM scrub)`

// OnMessageChanged implements ports.Store (idx_notifications_object).
func (s *Store) OnMessageChanged(ctx context.Context, messageID uuid.UUID, revision int64, preview *string, deleted bool, now time.Time) (int64, error) {
	var n, scrubbed int64
	if err := s.pool.QueryRow(ctx, MessageChangedSQL, messageID, revision, preview, deleted, now).Scan(&n, &scrubbed); err != nil {
		return 0, fmt.Errorf("postgres: message changed: %w", err)
	}
	return n, nil
}

// CancelMemberMessagesSQL hides a removed member's message notifications of
// one community (previews of channels they can no longer read), NX-1 prefix.
const CancelMemberMessagesSQL = `
	WITH upd AS (
	    UPDATE notification.notifications
	       SET body_preview = NULL, state = 'CANCELLED', version = version + 1, updated_at = $3
	     WHERE recipient_user_id = $1 AND community_id = $2 AND object_type = 'message' AND state <> 'CANCELLED'
	    RETURNING id
	), scrub AS (
	    UPDATE notification.outbox_events o SET payload = o.payload #- '{notification,body_preview}'
	      FROM upd
	     WHERE o.event_id = upd.id AND o.event_type = 'notification.created'
	    RETURNING 1
	)
	SELECT (SELECT count(*) FROM upd), (SELECT count(*) FROM scrub)`

// CancelMemberMessages implements ports.Store.
func (s *Store) CancelMemberMessages(ctx context.Context, userID, communityID uuid.UUID, now time.Time) (int64, error) {
	var n, scrubbed int64
	if err := s.pool.QueryRow(ctx, CancelMemberMessagesSQL, userID, communityID, now).Scan(&n, &scrubbed); err != nil {
		return 0, fmt.Errorf("postgres: cancel member messages: %w", err)
	}
	return n, nil
}

// Inbox list variants (NX-1 all, NX-2 unread). Separate statements so each
// plans against its own index with no "$x IS NULL OR" generic plan.
const (
	listAllSQL = `SELECT ` + itemCols + ` FROM notification.notifications
		WHERE recipient_user_id = $1 AND state <> 'CANCELLED'
		ORDER BY created_at DESC, id DESC LIMIT $2`
	listAllAfterSQL = `SELECT ` + itemCols + ` FROM notification.notifications
		WHERE recipient_user_id = $1 AND state <> 'CANCELLED' AND (created_at, id) < ($3, $4)
		ORDER BY created_at DESC, id DESC LIMIT $2`
	listUnreadSQL = `SELECT ` + itemCols + ` FROM notification.notifications
		WHERE recipient_user_id = $1 AND read_at IS NULL AND state <> 'CANCELLED'
		ORDER BY created_at DESC, id DESC LIMIT $2`
	listUnreadAfterSQL = `SELECT ` + itemCols + ` FROM notification.notifications
		WHERE recipient_user_id = $1 AND read_at IS NULL AND state <> 'CANCELLED' AND (created_at, id) < ($3, $4)
		ORDER BY created_at DESC, id DESC LIMIT $2`

	// UnreadCountSQL never counts past the cap (#2, "99+").
	UnreadCountSQL = `SELECT count(*) FROM (
		SELECT 1 FROM notification.notifications
		 WHERE recipient_user_id = $1 AND read_at IS NULL AND state <> 'CANCELLED'
		 LIMIT $2) t`

	// BadgesSQL is §4.3: index-only on NX-2 (INCLUDE community/channel/type).
	BadgesSQL = `SELECT community_id, channel_id, count(*) FROM notification.notifications
		WHERE recipient_user_id = $1 AND read_at IS NULL AND state <> 'CANCELLED'
		  AND notification_type IN ('MENTION', 'REPLY')
		GROUP BY community_id, channel_id`
	BadgesInSQL = `SELECT community_id, channel_id, count(*) FROM notification.notifications
		WHERE recipient_user_id = $1 AND read_at IS NULL AND state <> 'CANCELLED'
		  AND notification_type IN ('MENTION', 'REPLY') AND community_id = ANY($2)
		GROUP BY community_id, channel_id`
)

// List implements ports.Store.
func (s *Store) List(ctx context.Context, userID uuid.UUID, unreadOnly bool, after *ports.Cursor, limit int) ([]ports.Item, error) {
	var rows pgx.Rows
	var err error
	switch {
	case unreadOnly && after != nil:
		rows, err = s.pool.Query(ctx, listUnreadAfterSQL, userID, limit, after.CreatedAt, after.ID)
	case unreadOnly:
		rows, err = s.pool.Query(ctx, listUnreadSQL, userID, limit)
	case after != nil:
		rows, err = s.pool.Query(ctx, listAllAfterSQL, userID, limit, after.CreatedAt, after.ID)
	default:
		rows, err = s.pool.Query(ctx, listAllSQL, userID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: list: %w", err)
	}
	return collectItems(rows)
}

// UnreadCount implements ports.Store.
func (s *Store) UnreadCount(ctx context.Context, userID uuid.UUID, capAt int) (int, error) {
	var n int
	if err := s.pool.QueryRow(ctx, UnreadCountSQL, userID, capAt).Scan(&n); err != nil {
		return 0, fmt.Errorf("postgres: unread count: %w", err)
	}
	return n, nil
}

// Badges implements ports.Store.
func (s *Store) Badges(ctx context.Context, userID uuid.UUID, communityIDs []uuid.UUID) ([]ports.Badge, error) {
	var rows pgx.Rows
	var err error
	if len(communityIDs) > 0 {
		rows, err = s.pool.Query(ctx, BadgesInSQL, userID, communityIDs)
	} else {
		rows, err = s.pool.Query(ctx, BadgesSQL, userID)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: badges: %w", err)
	}
	defer rows.Close()
	var out []ports.Badge
	for rows.Next() {
		var b ports.Badge
		if err := rows.Scan(&b.CommunityID, &b.ChannelID, &b.Count); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Get implements ports.Store; another user's row is ErrNotFound.
func (s *Store) Get(ctx context.Context, userID, id uuid.UUID) (ports.Item, error) {
	it, err := scanItem(s.pool.QueryRow(ctx, `SELECT `+itemCols+` FROM notification.notifications
		WHERE id = $1 AND recipient_user_id = $2 AND state <> 'CANCELLED'`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.Item{}, ports.ErrNotFound
	}
	return it, err
}

// readOutboxSQL tells the user's other devices what was read (§4.4).
const readOutboxSQL = `
	WITH ob AS (
	    INSERT INTO notification.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
	        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
	    VALUES ($1, 'notification_inbox', $2, NULL, 'notification.read', 1, $3, $3, $4::jsonb, $3, $5)
	    RETURNING 1
	)
	SELECT pg_notify('notification_outbox', '') FROM ob`

func readPayload(userID uuid.UUID, id *uuid.UUID, f ports.ReadFilter) map[string]any {
	p := map[string]any{"user_id": userID.String()}
	if id != nil {
		p["ids"] = []string{id.String()}
	}
	if f.CommunityID != nil {
		p["community_id"] = f.CommunityID.String()
	}
	if f.ChannelID != nil {
		p["channel_id"] = f.ChannelID.String()
	}
	if f.Before != nil {
		p["before"] = f.Before.UTC().Format(time.RFC3339Nano)
	}
	return p
}

// MarkRead implements ports.Store.
func (s *Store) MarkRead(ctx context.Context, userID, id uuid.UUID, now time.Time) (ports.Item, bool, error) {
	var out ports.Item
	changed := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		it, err := scanItem(tx.QueryRow(ctx, `
			UPDATE notification.notifications
			   SET read_at = $3, state = 'READ', version = version + 1, updated_at = $3
			 WHERE id = $1 AND recipient_user_id = $2 AND read_at IS NULL AND state <> 'CANCELLED'
			RETURNING `+itemCols, id, userID, now))
		if errors.Is(err, pgx.ErrNoRows) {
			it, err = scanItem(tx.QueryRow(ctx, `SELECT `+itemCols+` FROM notification.notifications
				WHERE id = $1 AND recipient_user_id = $2 AND state <> 'CANCELLED'`, id, userID))
			if errors.Is(err, pgx.ErrNoRows) {
				return ports.ErrNotFound
			}
			out = it
			return err
		}
		if err != nil {
			return err
		}
		out, changed = it, true
		_, err = tx.Exec(ctx, readOutboxSQL, uuid.Must(uuid.NewV7()), userID, now, readPayload(userID, &id, ports.ReadFilter{}), traceOf(ctx))
		return err
	})
	return out, changed, err
}

// MarkReadManySQL is §4.4 on NX-2; rows leave the partial index as they are read.
const MarkReadManySQL = `
	WITH upd AS (
	    UPDATE notification.notifications
	       SET read_at = $5, state = 'READ', version = version + 1, updated_at = $5
	     WHERE recipient_user_id = $1 AND read_at IS NULL AND state <> 'CANCELLED'
	       AND ($2::uuid IS NULL OR community_id = $2)
	       AND ($3::uuid IS NULL OR channel_id = $3)
	       AND ($4::timestamptz IS NULL OR created_at <= $4)
	    RETURNING 1
	)
	SELECT count(*) FROM upd`

// MarkReadMany implements ports.Store.
func (s *Store) MarkReadMany(ctx context.Context, userID uuid.UUID, f ports.ReadFilter, now time.Time) (int64, error) {
	var n int64
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, MarkReadManySQL, userID, f.CommunityID, f.ChannelID, f.Before, now).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return nil
			}
			_, err := tx.Exec(ctx, readOutboxSQL, uuid.Must(uuid.NewV7()), userID, now, readPayload(userID, nil, f), traceOf(ctx))
			return err
		})
		// Two devices marking overlapping sets can deadlock (40P01): retry once.
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "40P01" {
			break
		}
	}
	if err != nil {
		return 0, fmt.Errorf("postgres: mark read: %w", err)
	}
	return n, nil
}

// Hide implements ports.Store (#6); hiding twice is fine, another user's row is 404.
func (s *Store) Hide(ctx context.Context, userID, id uuid.UUID, now time.Time) error {
	var found bool
	payload := readPayload(userID, &id, ports.ReadFilter{})
	err := s.pool.QueryRow(ctx, `
		WITH upd AS (
		    UPDATE notification.notifications n
		       SET state = 'CANCELLED', version = n.version + 1, updated_at = $3
		      FROM (SELECT read_at AS was_read FROM notification.notifications WHERE id = $1) old
		     WHERE n.id = $1 AND n.recipient_user_id = $2 AND n.state <> 'CANCELLED'
		    RETURNING old.was_read
		), ob AS (
		    -- Other devices drop it from their badge (same event as a read).
		    INSERT INTO notification.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		        event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		    SELECT $4, 'notification_inbox', $2, NULL, 'notification.read', 1, $3, $3, $5::jsonb, $3, $6
		      FROM upd WHERE upd.was_read IS NULL
		    RETURNING 1
		), wake AS (
		    SELECT pg_notify('notification_outbox', '') WHERE EXISTS (SELECT 1 FROM ob)
		)
		SELECT EXISTS (SELECT 1 FROM upd) OR (SELECT count(*) FROM wake) < 0
		    OR EXISTS (SELECT 1 FROM notification.notifications WHERE id = $1 AND recipient_user_id = $2)`,
		id, userID, now, uuid.Must(uuid.NewV7()), payload, traceOf(ctx)).Scan(&found)
	if err != nil {
		return fmt.Errorf("postgres: hide: %w", err)
	}
	if !found {
		return ports.ErrNotFound
	}
	return nil
}

// V7Floor is the smallest UUIDv7 of instant t: every id generated before t
// sorts below it. Ids are UUIDv7 made at insert, so the primary key is time
// ordered and retention needs no created_at index.
func V7Floor(t time.Time) uuid.UUID {
	var u uuid.UUID
	ms := uint64(t.UnixMilli())
	for i := 0; i < 6; i++ {
		u[i] = byte(ms >> (40 - 8*uint(i)))
	}
	u[6] = 0x70 // version 7
	u[8] = 0x80 // RFC 4122 variant
	return u
}

// RetentionSQL deletes one batch in primary-key (time) order; created_at
// stays as a safety filter. SKIP LOCKED lets several janitors run.
const RetentionSQL = `
	DELETE FROM notification.notifications
	 WHERE id IN (SELECT id FROM notification.notifications
	               WHERE id < $1 AND created_at < $2
	               ORDER BY id LIMIT $3 FOR UPDATE SKIP LOCKED)`

// DeleteOlderThan implements the 90-day retention, plus message states past
// their 30-day window.
func (s *Store) DeleteOlderThan(ctx context.Context, cutoff time.Time, batch int) (int64, error) {
	tag, err := s.pool.Exec(ctx, RetentionSQL, V7Floor(cutoff), cutoff, batch)
	if err != nil {
		return 0, fmt.Errorf("postgres: retention: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM notification.message_states
		WHERE message_id IN (SELECT message_id FROM notification.message_states
		                      WHERE updated_at < $1 ORDER BY updated_at LIMIT $2)`,
		time.Now().Add(-MessageStateTTL), batch); err != nil {
		return 0, fmt.Errorf("postgres: message states retention: %w", err)
	}
	return tag.RowsAffected(), nil
}

// MessageStateTTL outlives SQS retention + DLQ redrive (14 days).
const MessageStateTTL = 30 * 24 * time.Hour

// AutoReadSQL walks idx_notifications_unread_id (unread only, time order).
const AutoReadSQL = `
	UPDATE notification.notifications
	   SET read_at = $3, state = 'READ', version = version + 1, updated_at = $3
	 WHERE id IN (SELECT id FROM notification.notifications
	               WHERE id < $1 AND read_at IS NULL AND state <> 'CANCELLED'
	               ORDER BY id LIMIT $2 FOR UPDATE SKIP LOCKED)`

// AutoReadOlderThan marks stale unread rows read (D-N3); no outbox: no device
// is waiting on a month-old badge.
func (s *Store) AutoReadOlderThan(ctx context.Context, cutoff time.Time, batch int, now time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, AutoReadSQL, V7Floor(cutoff), batch, now)
	if err != nil {
		return 0, fmt.Errorf("postgres: auto-read: %w", err)
	}
	return tag.RowsAffected(), nil
}
