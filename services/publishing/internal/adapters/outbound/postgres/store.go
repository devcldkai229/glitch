// Package postgres is Publishing's store (pgx, schema publishing). Writes
// that change a Glint's visible state commit an outbox row in the same
// transaction; list reads are keyset scans on the partial indexes of 00001.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/events"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store implements ports.Store.
type Store struct {
	Pool *pgxpool.Pool
}

var _ ports.Store = (*Store)(nil)

// Event types (outbox, routed by SNS event_type).
const (
	EventGlintPublished = "glint.published"
	EventGlintUpdated   = "glint.updated"
	EventGlintRemoved   = "glint.removed"
	EventPlacement      = "glint.placement_changed"
	EventAssetReady     = "glint.asset_ready"
	EventAssetFailed    = "glint.asset_failed"
)

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func outbox(ctx context.Context, tx pgx.Tx, aggType string, aggID uuid.UUID, version *int64, eventType string, payload any, now time.Time) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	// trace_parent: the relay continues this request's trace (GL-ADR-051).
	_, err = tx.Exec(ctx, `INSERT INTO publishing.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		event_type, occurred_at, created_at, payload, next_attempt_at, trace_parent) VALUES ($1, $2, $3, $4, $5, $6, $6, $7, now(), NULLIF($8, ''))`, // due on the DB clock
		uuid.Must(uuid.NewV7()), aggType, aggID, version, eventType, now, raw, events.TraceParent(ctx))
	return err
}

// glintEvent is the durable payload: ids and policy facts only, never the caption.
func glintEvent(g glint.Glint) map[string]any {
	return map[string]any{
		"glint_id": g.ID, "author_user_id": g.AuthorID, "origin_type": g.Origin, "community_id": g.CommunityID,
		"channel_id": g.ChannelID, "format": g.Format, "audience": g.Audience, "discoverable": g.Discoverable,
		"state": g.State, "topics": g.Topics, "published_at": g.PublishedAt, "version": g.Version,
		"parent_glint_id": g.ParentID, "root_glint_id": g.RootID, "relay_kind": g.RelayKind, "expires_at": g.ExpiresAt,
	}
}

const glintCols = `g.id, g.author_user_id, g.origin_type, g.community_id, g.channel_id, g.format, g.title, g.caption,
	g.audience, g.discoverable, g.allow_comments, g.state, g.moderation_state, g.published_at, g.expires_at,
	g.reaction_count, g.comment_count, g.created_at, g.updated_at, g.version,
	g.parent_glint_id, g.root_glint_id, g.relay_kind, g.relay_depth, g.allow_relay, g.allow_remix, g.cta_type, g.cta_target_id`

func scanGlint(row pgx.Row) (glint.Glint, error) {
	var g glint.Glint
	err := row.Scan(&g.ID, &g.AuthorID, &g.Origin, &g.CommunityID, &g.ChannelID, &g.Format, &g.Title, &g.Caption,
		&g.Audience, &g.Discoverable, &g.AllowComments, &g.State, &g.ModerationState, &g.PublishedAt, &g.ExpiresAt,
		&g.ReactionCount, &g.CommentCount, &g.CreatedAt, &g.UpdatedAt, &g.Version,
		&g.ParentID, &g.RootID, &g.RelayKind, &g.RelayDepth, &g.AllowRelay, &g.AllowRemix, &g.CTAType, &g.CTATarget)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, ports.ErrNotFound
	}
	return g, err
}

// CreateGlint inserts a DRAFT with its media, topics and poll options.
func (s *Store) CreateGlint(ctx context.Context, n ports.NewGlint) (glint.Glint, error) {
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO publishing.glints (id, author_user_id, origin_type, community_id, channel_id,
			format, title, caption, audience, discoverable, allow_comments, state, expires_at, created_at, updated_at,
			parent_glint_id, root_glint_id, relay_kind, relay_depth, allow_relay, allow_remix, cta_type, cta_target_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'DRAFT',$12,$13,$13,$14,$15,$16,$17,$18,$19,$20,$21)`,
			n.ID, n.AuthorID, n.Origin, n.CommunityID, n.ChannelID, n.Format, n.Title, n.Caption, n.Audience,
			n.Discoverable, n.AllowComments, n.ExpiresAt, n.Now,
			n.ParentID, n.RootID, n.RelayKind, n.RelayDepth, n.AllowRelay, n.AllowRemix, n.CTAType, n.CTATarget); err != nil {
			return fmt.Errorf("insert glint: %w", err)
		}
		for i, m := range n.Media {
			tag, err := tx.Exec(ctx, `INSERT INTO publishing.glint_media (glint_id, position, asset_id, asset_revision, alt_text)
				SELECT $1, $2, a.id, a.source_revision, $4 FROM publishing.media_assets a
				 WHERE a.id = $3 AND a.owner_user_id = $5`, n.ID, i, m.AssetID, m.AltText, n.AuthorID)
			if err != nil {
				return fmt.Errorf("insert media: %w", err)
			}
			if tag.RowsAffected() != 1 {
				return ports.ErrNotFound
			}
		}
		for _, t := range n.Topics {
			if _, err := tx.Exec(ctx, `INSERT INTO publishing.glint_topics (glint_id, topic_key) VALUES ($1, $2)`, n.ID, t); err != nil {
				return fmt.Errorf("insert topic: %w", err)
			}
		}
		for i, l := range n.Poll {
			if _, err := tx.Exec(ctx, `INSERT INTO publishing.glint_poll_options (glint_id, position, label) VALUES ($1, $2, $3)`, n.ID, i, l); err != nil {
				return fmt.Errorf("insert poll option: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return glint.Glint{}, err
	}
	return s.GetGlint(ctx, n.ID)
}

// GetGlint loads one Glint with its media, renditions, topics and poll.
func (s *Store) GetGlint(ctx context.Context, id uuid.UUID) (glint.Glint, error) {
	gs, err := s.GetGlints(ctx, []uuid.UUID{id})
	if err != nil {
		return glint.Glint{}, err
	}
	if len(gs) == 0 {
		return glint.Glint{}, ports.ErrNotFound
	}
	return gs[0], nil
}

// GetGlints loads many Glints in one round trip (rows, media+renditions,
// topics and poll in one batch), never one per Glint.
func (s *Store) GetGlints(ctx context.Context, ids []uuid.UUID) ([]glint.Glint, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	byID := make(map[uuid.UUID]*glint.Glint, len(ids))
	b := &pgx.Batch{}
	b.Queue(`SELECT `+glintCols+` FROM publishing.glints g WHERE g.id = ANY($1)`, ids).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			g, err := scanGlint(rows)
			if err != nil {
				return err
			}
			byID[g.ID] = &g
		}
		return rows.Err()
	})
	b.Queue(`
		SELECT m.glint_id, m.position, m.asset_id, a.kind, a.state, m.alt_text, a.width, a.height, a.duration_ms, a.poster_key,
		       COALESCE(json_agg(json_build_object('p', r.profile_key, 'k', r.object_key, 'c', r.content_type, 'w', r.width, 'h', r.height))
		                FILTER (WHERE r.id IS NOT NULL), '[]')
		  FROM publishing.glint_media m
		  JOIN publishing.media_assets a ON a.id = m.asset_id
		  LEFT JOIN publishing.media_renditions r ON r.asset_id = a.id AND r.source_revision = m.asset_revision AND r.state = 'READY'
		 WHERE m.glint_id = ANY($1)
		 GROUP BY m.glint_id, m.position, m.asset_id, a.kind, a.state, m.alt_text, a.width, a.height, a.duration_ms, a.poster_key
		 ORDER BY m.glint_id, m.position`, ids).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var gid uuid.UUID
			var m glint.Media
			var rraw []byte
			if err := rows.Scan(&gid, &m.Position, &m.AssetID, &m.Kind, &m.State, &m.AltText, &m.Width, &m.Height, &m.DurationMS, &m.PosterKey, &rraw); err != nil {
				return err
			}
			var rs []struct {
				P string `json:"p"`
				K string `json:"k"`
				C string `json:"c"`
				W *int   `json:"w"`
				H *int   `json:"h"`
			}
			if err := json.Unmarshal(rraw, &rs); err != nil {
				return err
			}
			for _, r := range rs {
				m.Renditions = append(m.Renditions, glint.Rendition{Profile: r.P, ObjectKey: r.K, ContentType: r.C, Width: r.W, Height: r.H})
			}
			if g := byID[gid]; g != nil {
				g.Media = append(g.Media, m)
			}
		}
		return rows.Err()
	})
	b.Queue(`SELECT glint_id, topic_key FROM publishing.glint_topics WHERE glint_id = ANY($1) ORDER BY glint_id, topic_key`, ids).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var gid uuid.UUID
			var t string
			if err := rows.Scan(&gid, &t); err != nil {
				return err
			}
			if g := byID[gid]; g != nil {
				g.Topics = append(g.Topics, t)
			}
		}
		return rows.Err()
	})
	b.Queue(`SELECT glint_id, position, label, vote_count FROM publishing.glint_poll_options WHERE glint_id = ANY($1) ORDER BY glint_id, position`, ids).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var gid uuid.UUID
			var o glint.PollOption
			if err := rows.Scan(&gid, &o.Position, &o.Label, &o.Votes); err != nil {
				return err
			}
			if g := byID[gid]; g != nil {
				g.Poll = append(g.Poll, o)
			}
		}
		return rows.Err()
	})
	if err := s.Pool.SendBatch(ctx, b).Close(); err != nil {
		return nil, err
	}
	out := make([]glint.Glint, 0, len(byID))
	for _, id := range ids {
		if g := byID[id]; g != nil {
			if g.Topics == nil {
				g.Topics = []string{}
			}
			out = append(out, *g)
		}
	}
	return out, nil
}

// PatchGlint applies an edit when version matches.
func (s *Store) PatchGlint(ctx context.Context, id uuid.UUID, version int64, p ports.GlintPatch, now time.Time) (glint.Glint, error) {
	err := s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE publishing.glints SET
			title = CASE WHEN $3::boolean THEN NULL WHEN $4::text IS NOT NULL THEN $4::text ELSE title END,
			caption = COALESCE($5::text, caption),
			discoverable = COALESCE($6::boolean, discoverable),
			allow_comments = COALESCE($7::boolean, allow_comments),
			allow_relay = COALESCE($9::boolean, allow_relay),
			allow_remix = COALESCE($10::boolean, allow_remix),
			updated_at = $8, version = version + 1
			WHERE id = $1 AND version = $2`, id, version, p.ClearTitle, p.Title, p.Caption, p.Discoverable, p.AllowComments, now,
			p.AllowRelay, p.AllowRemix)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ports.ErrConflict
		}
		if p.Topics != nil {
			if _, err := tx.Exec(ctx, `DELETE FROM publishing.glint_topics WHERE glint_id = $1`, id); err != nil {
				return err
			}
			for _, t := range p.Topics {
				if _, err := tx.Exec(ctx, `INSERT INTO publishing.glint_topics (glint_id, topic_key) VALUES ($1, $2)`, id, t); err != nil {
					return err
				}
			}
		}
		g, err := scanGlint(tx.QueryRow(ctx, `SELECT `+glintCols+` FROM publishing.glints g WHERE g.id = $1`, id))
		if err != nil {
			return err
		}
		if g.State == glint.StatePublished {
			return outbox(ctx, tx, "glints", id, &g.Version, EventGlintUpdated, glintEvent(g), now)
		}
		return nil
	})
	if err != nil {
		return glint.Glint{}, err
	}
	return s.GetGlint(ctx, id)
}

// RequestPublish publishes now when every asset is READY, else waits in PROCESSING.
func (s *Store) RequestPublish(ctx context.Context, id uuid.UUID, version int64, now time.Time) (glint.Glint, error) {
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var pending int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM publishing.glint_media m JOIN publishing.media_assets a ON a.id = m.asset_id
			WHERE m.glint_id = $1 AND a.state <> 'READY'`, id).Scan(&pending); err != nil {
			return err
		}
		state := glint.StatePublished
		if pending > 0 {
			state = glint.StateProcessing
		}
		tag, err := tx.Exec(ctx, `UPDATE publishing.glints SET state = $3::text,
			published_at = CASE WHEN $3::text = 'PUBLISHED' THEN $4::timestamptz ELSE NULL END,
			updated_at = $4::timestamptz, version = version + 1
			WHERE id = $1 AND version = $2 AND state IN ('DRAFT', 'FAILED_PROCESSING')`, id, version, state, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ports.ErrConflict
		}
		if state == glint.StatePublished {
			return publishedOutbox(ctx, tx, id, now)
		}
		return nil
	})
	if err != nil {
		return glint.Glint{}, err
	}
	return s.GetGlint(ctx, id)
}

func publishedOutbox(ctx context.Context, tx pgx.Tx, id uuid.UUID, now time.Time) error {
	g, err := scanGlint(tx.QueryRow(ctx, `SELECT `+glintCols+` FROM publishing.glints g WHERE g.id = $1`, id))
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT topic_key FROM publishing.glint_topics WHERE glint_id = $1`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var t string
		_ = rows.Scan(&t)
		g.Topics = append(g.Topics, t)
	}
	rows.Close()
	return outbox(ctx, tx, "glints", id, &g.Version, EventGlintPublished, glintEvent(g), now)
}

// SetGone deletes (author) or removes (moderator); placements are invalidated.
func (s *Store) SetGone(ctx context.Context, id uuid.UUID, state string, actor uuid.UUID, now time.Time) (glint.Glint, error) {
	var g glint.Glint
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		g, err = scanGlint(tx.QueryRow(ctx, `UPDATE publishing.glints g SET state = $2, removed_at = $3, updated_at = $3, version = version + 1
			WHERE g.id = $1 AND g.state NOT IN ('DELETED', 'REMOVED') RETURNING `+glintCols, id, state, now))
		if err != nil {
			return err
		}
		if err := invalidatePlacements(ctx, tx, id, actor, now); err != nil {
			return err
		}
		if err := opskit.AuditTx(ctx, tx, map[string]any{"author_user_id": g.AuthorID, "community_id": g.CommunityID}); err != nil {
			return err
		}
		return outbox(ctx, tx, "glints", id, &g.Version, EventGlintRemoved, map[string]any{
			"glint_id": id, "state": state, "community_id": g.CommunityID, "channel_id": g.ChannelID, "version": g.Version,
		}, now)
	})
	return g, err
}

func invalidatePlacements(ctx context.Context, tx pgx.Tx, glintID, actor uuid.UUID, now time.Time) error {
	rows, err := tx.Query(ctx, `UPDATE publishing.glint_placements SET state = 'INVALIDATED', removed_at = $2, removed_by = $3,
		updated_at = $2, version = version + 1 WHERE glint_id = $1 AND state = 'ACTIVE' RETURNING surface_type, surface_id`, glintID, now, actor)
	if err != nil {
		return err
	}
	type sfc struct {
		t  string
		id uuid.UUID
	}
	var list []sfc
	for rows.Next() {
		var x sfc
		if err := rows.Scan(&x.t, &x.id); err != nil {
			rows.Close()
			return err
		}
		list = append(list, x)
	}
	rows.Close()
	for _, x := range list {
		if _, err := tx.Exec(ctx, `UPDATE publishing.placement_surfaces SET active_count = active_count - 1, version = version + 1
			WHERE surface_type = $1 AND surface_id = $2 AND active_count > 0`, x.t, x.id); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Lists (ids only; the service loads and filters)

func keyset(q ports.ListQuery, args []any, col string) (string, []any) {
	if q.Before == nil {
		return "", args
	}
	n := len(args)
	return fmt.Sprintf(" AND (%s, g.id) < ($%d, $%d)", col, n+1, n+2), append(args, q.Before.At, q.Before.ID)
}

func (s *Store) ids(ctx context.Context, sql string, args ...any) ([]uuid.UUID, error) {
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListPersonal: idx_glints_personal_published.
func (s *Store) ListPersonal(ctx context.Context, author uuid.UUID, audiences []string, q ports.ListQuery) ([]uuid.UUID, error) {
	ks, args := keyset(q, []any{author, audiences, q.Limit}, "g.published_at")
	return s.ids(ctx, `SELECT g.id FROM publishing.glints g
		WHERE g.state = 'PUBLISHED' AND g.origin_type = 'PERSONAL' AND g.author_user_id = $1 AND g.audience = ANY($2)`+ks+`
		ORDER BY g.published_at DESC, g.id DESC LIMIT $3`, args...)
}

// ListCommunity: idx_glints_community_published.
func (s *Store) ListCommunity(ctx context.Context, community uuid.UUID, audiences []string, q ports.ListQuery) ([]uuid.UUID, error) {
	ks, args := keyset(q, []any{community, audiences, q.Limit}, "g.published_at")
	return s.ids(ctx, `SELECT g.id FROM publishing.glints g
		WHERE g.state = 'PUBLISHED' AND g.origin_type = 'COMMUNITY' AND g.community_id = $1 AND g.audience = ANY($2)`+ks+`
		ORDER BY g.published_at DESC, g.id DESC LIMIT $3`, args...)
}

// ListChannels merges one keyset range of idx_glints_channel_published per
// channel (LATERAL ... LIMIT n), so a category with many channels reads at
// most channels × limit index entries and never sorts the whole set.
func (s *Store) ListChannels(ctx context.Context, channels []uuid.UUID, q ports.ListQuery) ([]uuid.UUID, error) {
	args := []any{channels, q.Limit}
	ks := ""
	if q.Before != nil {
		ks = " AND (g.published_at, g.id) < ($3, $4)"
		args = append(args, q.Before.At, q.Before.ID)
	}
	return s.ids(ctx, `SELECT x.id FROM unnest($1::uuid[]) c(id)
		CROSS JOIN LATERAL (
			SELECT g.id, g.published_at FROM publishing.glints g
			 WHERE g.state = 'PUBLISHED' AND g.origin_type = 'CHANNEL' AND g.channel_id = c.id`+ks+`
			 ORDER BY g.published_at DESC, g.id DESC LIMIT $2) x
		ORDER BY x.published_at DESC, x.id DESC LIMIT $2`, args...)
}

// ListDiscoverable: idx_glints_discoverable.
func (s *Store) ListDiscoverable(ctx context.Context, q ports.ListQuery) ([]uuid.UUID, error) {
	ks, args := keyset(q, []any{q.Limit}, "g.published_at")
	return s.ids(ctx, `SELECT g.id FROM publishing.glints g
		WHERE g.state = 'PUBLISHED' AND g.discoverable`+ks+`
		ORDER BY g.published_at DESC, g.id DESC LIMIT $1`, args...)
}

// ListRelays: idx_glints_parent_published.
func (s *Store) ListRelays(ctx context.Context, parent uuid.UUID, q ports.ListQuery) ([]uuid.UUID, error) {
	ks, args := keyset(q, []any{parent, q.Limit}, "g.published_at")
	return s.ids(ctx, `SELECT g.id FROM publishing.glints g
		WHERE g.parent_glint_id = $1 AND g.state = 'PUBLISHED'`+ks+`
		ORDER BY g.published_at DESC, g.id DESC LIMIT $2`, args...)
}

// ListByAuthors: idx_glints_personal_published, one range per author merged by the planner.
func (s *Store) ListByAuthors(ctx context.Context, authors []uuid.UUID, q ports.ListQuery) ([]uuid.UUID, error) {
	if len(authors) == 0 {
		return nil, nil
	}
	ks, args := keyset(q, []any{authors, q.Limit}, "g.published_at")
	return s.ids(ctx, `SELECT g.id FROM publishing.glints g
		WHERE g.author_user_id = ANY($1) AND g.origin_type = 'PERSONAL' AND g.state = 'PUBLISHED'`+ks+`
		ORDER BY g.published_at DESC, g.id DESC LIMIT $2`, args...)
}

// ExpireSignals: idx_glints_expiring. Each expired Signal loses its
// placements and announces glint.updated (Discovery drops it).
func (s *Store) ExpireSignals(ctx context.Context, now time.Time, limit int) (int, error) {
	n := 0
	err := s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE publishing.glints g SET state = 'EXPIRED', updated_at = $1, version = version + 1
			WHERE g.id IN (SELECT id FROM publishing.glints WHERE state = 'PUBLISHED' AND expires_at IS NOT NULL
			               AND expires_at <= $1 ORDER BY expires_at, id LIMIT $2 FOR UPDATE SKIP LOCKED)
			RETURNING `+glintCols, now, limit)
		if err != nil {
			return err
		}
		var gone []glint.Glint
		for rows.Next() {
			g, err := scanGlint(rows)
			if err != nil {
				rows.Close()
				return err
			}
			gone = append(gone, g)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, g := range gone {
			if err := invalidatePlacements(ctx, tx, g.ID, g.AuthorID, now); err != nil {
				return err
			}
			if err := outbox(ctx, tx, "glints", g.ID, &g.Version, EventGlintUpdated, glintEvent(g), now); err != nil {
				return err
			}
		}
		n = len(gone)
		return nil
	})
	return n, err
}

// ListAuthorStudio: idx_glints_author_updated.
func (s *Store) ListAuthorStudio(ctx context.Context, author uuid.UUID, states []string, q ports.ListQuery) ([]uuid.UUID, error) {
	if len(states) == 0 {
		states = []string{glint.StateDraft, glint.StateProcessing, glint.StateFailedProcessing, glint.StatePublished, glint.StateArchived}
	}
	ks, args := keyset(q, []any{author, states, q.Limit}, "g.updated_at")
	return s.ids(ctx, `SELECT g.id FROM publishing.glints g
		WHERE g.author_user_id = $1 AND g.state = ANY($2)`+ks+`
		ORDER BY g.updated_at DESC, g.id DESC LIMIT $3`, args...)
}

// ---------------------------------------------------------------------------
// Assets and jobs

const assetCols = `id, owner_user_id, kind, state, content_type, size_bytes, quarantine_key, source_revision,
	width, height, duration_ms, poster_key, failure_code, created_at`

func scanAsset(row pgx.Row) (ports.Asset, error) {
	var a ports.Asset
	err := row.Scan(&a.ID, &a.OwnerID, &a.Kind, &a.State, &a.ContentType, &a.SizeBytes, &a.QuarantineKey, &a.Revision,
		&a.Width, &a.Height, &a.DurationMS, &a.PosterKey, &a.FailureCode, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ports.ErrNotFound
	}
	return a, err
}

// CreateAsset registers a PENDING_UPLOAD asset.
func (s *Store) CreateAsset(ctx context.Context, a ports.Asset) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO publishing.media_assets (id, owner_user_id, kind, state, content_type, size_bytes, quarantine_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, a.ID, a.OwnerID, a.Kind, a.State, a.ContentType, a.SizeBytes, a.QuarantineKey)
	return err
}

// GetAsset loads one asset.
func (s *Store) GetAsset(ctx context.Context, id uuid.UUID) (ports.Asset, error) {
	return scanAsset(s.Pool.QueryRow(ctx, `SELECT `+assetCols+` FROM publishing.media_assets WHERE id = $1`, id))
}

// CompleteUpload: PENDING_UPLOAD → UPLOADED + a SCAN job (idempotent on the job unique).
func (s *Store) CompleteUpload(ctx context.Context, id, owner uuid.UUID, size int64, now time.Time) (ports.Asset, error) {
	var a ports.Asset
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		a, err = scanAsset(tx.QueryRow(ctx, `UPDATE publishing.media_assets SET state = 'UPLOADED', size_bytes = $3, updated_at = $4, version = version + 1
			WHERE id = $1 AND owner_user_id = $2 AND state = 'PENDING_UPLOAD' RETURNING `+assetCols, id, owner, size, now))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO publishing.media_processing_jobs (id, asset_id, source_revision, job_type, state, next_attempt_at)
			VALUES ($1, $2, $3, 'SCAN', 'QUEUED', $4) ON CONFLICT (asset_id, source_revision, job_type) DO NOTHING`,
			uuid.Must(uuid.NewV7()), id, a.Revision, now)
		if err == nil {
			_, err = tx.Exec(ctx, `SELECT pg_notify('publishing_jobs', '')`)
		}
		return err
	})
	return a, err
}

// ClaimJob leases the oldest due job (a RUNNING job whose lease expired is
// due again) and bumps its fence.
func (s *Store) ClaimJob(ctx context.Context, worker string, lease time.Duration, now time.Time) (ports.Job, bool, error) {
	var j ports.Job
	err := s.Pool.QueryRow(ctx, `
		UPDATE publishing.media_processing_jobs SET state = 'RUNNING', attempts = attempts + 1, lease_owner = $1,
		       lease_until = $2, fence = fence + 1, updated_at = $3
		 WHERE id = (SELECT id FROM publishing.media_processing_jobs
		              WHERE state IN ('QUEUED', 'RUNNING') AND next_attempt_at <= $3
		                AND (state = 'QUEUED' OR lease_until < $3)
		              ORDER BY next_attempt_at, id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id, asset_id, source_revision, job_type, attempts, fence`, worker, now.Add(lease), now).
		Scan(&j.ID, &j.AssetID, &j.Revision, &j.Type, &j.Attempts, &j.Fence)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.Job{}, false, nil
	}
	if err != nil {
		return ports.Job{}, false, err
	}
	return j, true, nil
}

// finishJob marks a job DONE only if this worker still holds the fence.
func finishJob(ctx context.Context, tx pgx.Tx, j ports.Job, now time.Time) error {
	tag, err := tx.Exec(ctx, `UPDATE publishing.media_processing_jobs SET state = 'DONE', lease_owner = NULL, lease_until = NULL, updated_at = $3
		WHERE id = $1 AND fence = $2 AND state = 'RUNNING'`, j.ID, j.Fence, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ports.ErrConflict // fenced off: a newer lease owns the job
	}
	return nil
}

// ScanDone stores the probe and queues TRANSCODE.
func (s *Store) ScanDone(ctx context.Context, j ports.Job, p ports.ProbeResult, now time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := finishJob(ctx, tx, j, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE publishing.media_assets SET state = 'PROCESSING', content_type = $2, width = $3, height = $4,
			duration_ms = $5, updated_at = $6, version = version + 1 WHERE id = $1`, j.AssetID, p.ContentType, p.Width, p.Height, p.DurationMS, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO publishing.media_processing_jobs (id, asset_id, source_revision, job_type, state, next_attempt_at)
			VALUES ($1, $2, $3, 'TRANSCODE', 'QUEUED', $4) ON CONFLICT (asset_id, source_revision, job_type) DO NOTHING`,
			uuid.Must(uuid.NewV7()), j.AssetID, j.Revision, now)
		return err
	})
}

// TranscodeDone records renditions, marks the asset READY and publishes
// every waiting Glint whose media are now all READY.
func (s *Store) TranscodeDone(ctx context.Context, j ports.Job, outs []ports.RenditionOut, posterKey *string, now time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := finishJob(ctx, tx, j, now); err != nil {
			return err
		}
		for _, o := range outs {
			if _, err := tx.Exec(ctx, `INSERT INTO publishing.media_renditions (id, asset_id, source_revision, profile_key, codec, width, height,
				duration_ms, bitrate, object_key, content_type, size_bytes, checksum_sha256, state)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'READY')
				ON CONFLICT (asset_id, source_revision, profile_key) DO UPDATE SET object_key = EXCLUDED.object_key,
				  size_bytes = EXCLUDED.size_bytes, checksum_sha256 = EXCLUDED.checksum_sha256, state = 'READY'`,
				uuid.Must(uuid.NewV7()), j.AssetID, j.Revision, o.Profile, o.Codec, o.Width, o.Height, o.DurationMS, o.Bitrate,
				o.ObjectKey, o.ContentType, o.SizeBytes, o.SHA256); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE publishing.media_assets SET state = 'READY', poster_key = COALESCE($2, poster_key),
			updated_at = $3, version = version + 1 WHERE id = $1`, j.AssetID, posterKey, now); err != nil {
			return err
		}
		if err := outbox(ctx, tx, "media_assets", j.AssetID, nil, EventAssetReady, map[string]any{"asset_id": j.AssetID}, now); err != nil {
			return err
		}
		// Waiting Glints that use this asset and have nothing else pending.
		rows, err := tx.Query(ctx, `UPDATE publishing.glints g SET state = 'PUBLISHED', published_at = $2, updated_at = $2, version = version + 1
			WHERE g.state = 'PROCESSING'
			  AND g.id IN (SELECT glint_id FROM publishing.glint_media WHERE asset_id = $1)
			  AND NOT EXISTS (SELECT 1 FROM publishing.glint_media m JOIN publishing.media_assets a ON a.id = m.asset_id
			                   WHERE m.glint_id = g.id AND a.state <> 'READY')
			RETURNING g.id`, j.AssetID, now)
		if err != nil {
			return err
		}
		var ids []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			_ = rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			if err := publishedOutbox(ctx, tx, id, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// JobFailed backs off (30 s × attempts², max 5 attempts) or fails the asset;
// a waiting Glint then goes FAILED_PROCESSING (the draft stays, retry is possible).
func (s *Store) JobFailed(ctx context.Context, j ports.Job, code string, retry bool, now time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if retry && j.Attempts < 5 {
			delay := time.Duration(30*j.Attempts*j.Attempts) * time.Second
			_, err := tx.Exec(ctx, `UPDATE publishing.media_processing_jobs SET state = 'QUEUED', next_attempt_at = $3, failure_code = $4,
				lease_owner = NULL, lease_until = NULL, updated_at = $5 WHERE id = $1 AND fence = $2`, j.ID, j.Fence, now.Add(delay), code, now)
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE publishing.media_processing_jobs SET state = 'DEAD', failure_code = $3, lease_owner = NULL,
			lease_until = NULL, updated_at = $4 WHERE id = $1 AND fence = $2`, j.ID, j.Fence, code, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ports.ErrConflict
		}
		state := "FAILED"
		if code == "rejected_content" {
			state = "REJECTED"
		}
		if _, err := tx.Exec(ctx, `UPDATE publishing.media_assets SET state = $2, failure_code = $3, updated_at = $4, version = version + 1
			WHERE id = $1`, j.AssetID, state, code, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE publishing.glints SET state = 'FAILED_PROCESSING', updated_at = $2, version = version + 1
			WHERE state = 'PROCESSING' AND id IN (SELECT glint_id FROM publishing.glint_media WHERE asset_id = $1)`, j.AssetID, now); err != nil {
			return err
		}
		return outbox(ctx, tx, "media_assets", j.AssetID, nil, EventAssetFailed, map[string]any{"asset_id": j.AssetID, "code": code}, now)
	})
}

// ---------------------------------------------------------------------------
// Interactions

// SetReaction adds or removes one reaction and moves the card counter in the
// same transaction (one row per Glint; rollups hold the history).
func (s *Store) SetReaction(ctx context.Context, glintID, user uuid.UUID, key string, on bool) (int64, error) {
	var n int64
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var tag pgconn.CommandTag
		var err error
		if on {
			tag, err = tx.Exec(ctx, `INSERT INTO publishing.glint_reactions (glint_id, user_id, reaction_key) VALUES ($1, $2, $3)
				ON CONFLICT DO NOTHING`, glintID, user, key)
		} else {
			tag, err = tx.Exec(ctx, `DELETE FROM publishing.glint_reactions WHERE glint_id = $1 AND user_id = $2 AND reaction_key = $3`, glintID, user, key)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			// A repeated click changes nothing: read the count, do not queue
			// on the Glint's row lock (every reader of a viral Glint would).
			return tx.QueryRow(ctx, `SELECT reaction_count FROM publishing.glints WHERE id = $1`, glintID).Scan(&n)
		}
		delta := int64(1)
		if !on {
			delta = -1
		}
		// Everybody reacting to one Glint queues on its row. Not waiting for the
		// disk while holding the lock raises that ceiling about five times
		// (docs/observability/performance.md). A PostgreSQL crash may lose the
		// last fraction of a second of reactions, whole: row and count together.
		if _, err := tx.Exec(ctx, `SET LOCAL synchronous_commit = off`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `UPDATE publishing.glints SET reaction_count = GREATEST(reaction_count + $2, 0) WHERE id = $1
			RETURNING reaction_count`, glintID, delta).Scan(&n)
	})
	return n, err
}

// Mine reads the viewer's reactions, bookmarks and votes on a page in one
// round trip (primary-key prefix probes).
func (s *Store) Mine(ctx context.Context, user uuid.UUID, ids []uuid.UUID) (ports.Mine, error) {
	out := ports.Mine{Reactions: map[uuid.UUID][]string{}, Bookmarks: map[uuid.UUID]bool{}, Votes: map[uuid.UUID]int{}}
	b := &pgx.Batch{}
	b.Queue(`SELECT glint_id, reaction_key FROM publishing.glint_reactions
		WHERE glint_id = ANY($1) AND user_id = $2`, ids, user).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var id uuid.UUID
			var k string
			if err := rows.Scan(&id, &k); err != nil {
				return err
			}
			out.Reactions[id] = append(out.Reactions[id], k)
		}
		return rows.Err()
	})
	b.Queue(`SELECT glint_id FROM publishing.glint_bookmarks WHERE user_id = $1 AND glint_id = ANY($2)`, user, ids).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out.Bookmarks[id] = true
		}
		return rows.Err()
	})
	b.Queue(`SELECT glint_id, position FROM publishing.glint_poll_votes WHERE user_id = $1 AND glint_id = ANY($2)`, user, ids).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var id uuid.UUID
			var p int
			if err := rows.Scan(&id, &p); err != nil {
				return err
			}
			out.Votes[id] = p
		}
		return rows.Err()
	})
	return out, s.Pool.SendBatch(ctx, b).Close()
}

// SetBookmark adds or removes a private bookmark.
func (s *Store) SetBookmark(ctx context.Context, glintID, user uuid.UUID, on bool) error {
	var err error
	if on {
		_, err = s.Pool.Exec(ctx, `INSERT INTO publishing.glint_bookmarks (user_id, glint_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, user, glintID)
	} else {
		_, err = s.Pool.Exec(ctx, `DELETE FROM publishing.glint_bookmarks WHERE user_id = $1 AND glint_id = $2`, user, glintID)
	}
	return err
}

// ListBookmarks: idx_glint_bookmarks_user.
func (s *Store) ListBookmarks(ctx context.Context, user uuid.UUID, q ports.ListQuery) ([]uuid.UUID, error) {
	args := []any{user, q.Limit}
	ks := ""
	if q.Before != nil {
		ks = " AND (created_at, glint_id) < ($3, $4)"
		args = append(args, q.Before.At, q.Before.ID)
	}
	return s.ids(ctx, `SELECT glint_id FROM publishing.glint_bookmarks WHERE user_id = $1`+ks+`
		ORDER BY created_at DESC, glint_id DESC LIMIT $2`, args...)
}

// Vote records one vote per user per poll (a second vote is a no-op).
func (s *Store) Vote(ctx context.Context, glintID, user uuid.UUID, position int) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO publishing.glint_poll_votes (glint_id, user_id, position) VALUES ($1, $2, $3)
			ON CONFLICT (glint_id, user_id) DO NOTHING`, glintID, user, position)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			_, err = tx.Exec(ctx, `UPDATE publishing.glint_poll_options SET vote_count = vote_count + 1 WHERE glint_id = $1 AND position = $2`, glintID, position)
		}
		return err
	})
}

// ---------------------------------------------------------------------------
// Comments

const commentCols = `id, glint_id, author_user_id, parent_id, body, state, reply_count, created_at, updated_at, version`

func scanComment(row pgx.Row) (glint.Comment, error) {
	var c glint.Comment
	err := row.Scan(&c.ID, &c.GlintID, &c.AuthorID, &c.ParentID, &c.Body, &c.State, &c.ReplyCount, &c.CreatedAt, &c.UpdatedAt, &c.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ports.ErrNotFound
	}
	return c, err
}

// AddComment inserts and moves the Glint / parent counters.
func (s *Store) AddComment(ctx context.Context, c glint.Comment) (glint.Comment, error) {
	var out glint.Comment
	err := s.tx(ctx, func(tx pgx.Tx) error {
		depth := 0
		if c.ParentID != nil {
			depth = 1
		}
		var err error
		out, err = scanComment(tx.QueryRow(ctx, `INSERT INTO publishing.glint_comments (id, glint_id, author_user_id, parent_id, depth, body, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7) RETURNING `+commentCols, c.ID, c.GlintID, c.AuthorID, c.ParentID, depth, c.Body, c.CreatedAt))
		if err != nil {
			return err
		}
		if c.ParentID != nil {
			if _, err := tx.Exec(ctx, `UPDATE publishing.glint_comments SET reply_count = reply_count + 1 WHERE id = $1`, *c.ParentID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE publishing.glints SET comment_count = comment_count + 1 WHERE id = $1`, c.GlintID)
		return err
	})
	return out, err
}

// GetComment loads one comment.
func (s *Store) GetComment(ctx context.Context, id uuid.UUID) (glint.Comment, error) {
	return scanComment(s.Pool.QueryRow(ctx, `SELECT `+commentCols+` FROM publishing.glint_comments WHERE id = $1`, id))
}

// ListComments: idx_glint_comments_top / _replies, oldest first.
func (s *Store) ListComments(ctx context.Context, glintID uuid.UUID, parent *uuid.UUID, q ports.ListQuery) ([]glint.Comment, error) {
	args := []any{glintID, q.Limit}
	where := "glint_id = $1 AND parent_id IS NULL"
	if parent != nil {
		where = "glint_id = $1 AND parent_id = $3"
		args = append(args, *parent)
	}
	if q.Before != nil {
		n := len(args)
		where += fmt.Sprintf(" AND (created_at, id) > ($%d, $%d)", n+1, n+2)
		args = append(args, q.Before.At, q.Before.ID)
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+commentCols+` FROM publishing.glint_comments WHERE `+where+`
		ORDER BY created_at, id LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []glint.Comment{}
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteComment tombstones a comment (replies stay; the body is cleared).
func (s *Store) DeleteComment(ctx context.Context, id uuid.UUID, state string, now time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var glintID uuid.UUID
		err := tx.QueryRow(ctx, `UPDATE publishing.glint_comments SET state = $2, body = '-', updated_at = $3, version = version + 1
			WHERE id = $1 AND state = 'VISIBLE' RETURNING glint_id`, id, state, now).Scan(&glintID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE publishing.glints SET comment_count = GREATEST(comment_count - 1, 0) WHERE id = $1`, glintID)
		return err
	})
}

// ---------------------------------------------------------------------------
// Placements

// Place adds an active placement; the per-surface row is locked first so the
// cap of 10 holds under concurrency. Returns created=false when it was already placed.
func (s *Store) Place(ctx context.Context, p ports.Placement, now time.Time) (ports.Placement, bool, error) {
	created := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO publishing.placement_surfaces (surface_type, surface_id) VALUES ($1, $2)
			ON CONFLICT DO NOTHING`, p.SurfaceType, p.SurfaceID); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT active_count FROM publishing.placement_surfaces WHERE surface_type = $1 AND surface_id = $2 FOR UPDATE`,
			p.SurfaceType, p.SurfaceID).Scan(&count); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT id, placed_by, rank, placed_at FROM publishing.glint_placements
			WHERE surface_type = $1 AND surface_id = $2 AND glint_id = $3 AND state = 'ACTIVE'`, p.SurfaceType, p.SurfaceID, p.GlintID).
			Scan(&p.ID, &p.PlacedBy, &p.Rank, &p.PlacedAt)
		if err == nil {
			return nil // idempotent
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if count >= glint.MaxPlacements {
			return ports.ErrLimit
		}
		p.PlacedAt = now
		if _, err := tx.Exec(ctx, `INSERT INTO publishing.glint_placements (id, glint_id, surface_type, surface_id, placed_by, rank, state, placed_at)
			VALUES ($1, $2, $3, $4, $5, $6, 'ACTIVE', $7)`, p.ID, p.GlintID, p.SurfaceType, p.SurfaceID, p.PlacedBy, p.Rank, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE publishing.placement_surfaces SET active_count = active_count + 1, version = version + 1
			WHERE surface_type = $1 AND surface_id = $2`, p.SurfaceType, p.SurfaceID); err != nil {
			return err
		}
		created = true
		return outbox(ctx, tx, "glint_placements", p.ID, nil, EventPlacement, map[string]any{
			"glint_id": p.GlintID, "surface_type": p.SurfaceType, "surface_id": p.SurfaceID, "state": "ACTIVE", "actor_user_id": p.PlacedBy,
		}, now)
	})
	return p, created, err
}

// Unplace removes an active placement (audited by removed_by / removed_at).
func (s *Store) Unplace(ctx context.Context, surfaceType string, surfaceID, glintID, actor uuid.UUID, now time.Time) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		var id uuid.UUID
		if _, err := tx.Exec(ctx, `SELECT 1 FROM publishing.placement_surfaces WHERE surface_type = $1 AND surface_id = $2 FOR UPDATE`, surfaceType, surfaceID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `UPDATE publishing.glint_placements SET state = 'REMOVED', removed_at = $4, removed_by = $5, updated_at = $4, version = version + 1
			WHERE surface_type = $1 AND surface_id = $2 AND glint_id = $3 AND state = 'ACTIVE' RETURNING id`, surfaceType, surfaceID, glintID, now, actor).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE publishing.placement_surfaces SET active_count = active_count - 1, version = version + 1
			WHERE surface_type = $1 AND surface_id = $2 AND active_count > 0`, surfaceType, surfaceID); err != nil {
			return err
		}
		return outbox(ctx, tx, "glint_placements", id, nil, EventPlacement, map[string]any{
			"glint_id": glintID, "surface_type": surfaceType, "surface_id": surfaceID, "state": "REMOVED", "actor_user_id": actor,
		}, now)
	})
}

// Placements lists a surface's active placements by rank (idx_glint_placements_surface).
func (s *Store) Placements(ctx context.Context, surfaceType string, surfaceID uuid.UUID) ([]ports.Placement, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, glint_id, placed_by, rank, placed_at FROM publishing.glint_placements
		WHERE surface_type = $1 AND surface_id = $2 AND state = 'ACTIVE' AND (expires_at IS NULL OR expires_at > now())
		ORDER BY rank, id LIMIT 10`, surfaceType, surfaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Placement
	for rows.Next() {
		p := ports.Placement{SurfaceType: surfaceType, SurfaceID: surfaceID}
		if err := rows.Scan(&p.ID, &p.GlintID, &p.PlacedBy, &p.Rank, &p.PlacedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Not interested

// Hide records a viewer hide (idempotent).
func (s *Store) Hide(ctx context.Context, user uuid.UUID, targetType string, target uuid.UUID) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO publishing.viewer_hides (user_id, target_type, target_id) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, user, targetType, target)
	return err
}

// Hidden reads a viewer's hides (bounded: newest 2000).
func (s *Store) Hidden(ctx context.Context, user uuid.UUID) (map[uuid.UUID]bool, map[uuid.UUID]bool, error) {
	rows, err := s.Pool.Query(ctx, `SELECT target_type, target_id FROM publishing.viewer_hides WHERE user_id = $1
		ORDER BY created_at DESC LIMIT 2000`, user)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	g, a := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for rows.Next() {
		var t string
		var id uuid.UUID
		if err := rows.Scan(&t, &id); err != nil {
			return nil, nil, err
		}
		if t == "GLINT" {
			g[id] = true
		} else {
			a[id] = true
		}
	}
	return g, a, rows.Err()
}
