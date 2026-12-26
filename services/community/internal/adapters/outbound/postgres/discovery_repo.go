package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/discovery"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DiscoveryRepo is the discovery read model (GL-ADR-033): hourly activity,
// daily author sketches, scores, topic pulse and public threads. Writes come
// from the discovery consumer and scorer; reads serve /v1/discovery/*.
type DiscoveryRepo struct {
	pool *pgxpool.Pool
}

// NewDiscoveryRepo shares the service pool.
func NewDiscoveryRepo(db *DB) *DiscoveryRepo { return &DiscoveryRepo{pool: db.Pool} }

// ActivityConsumer is the consumer_inbox name of the discovery consumer.
const ActivityConsumer = "discovery"

// ActivityDelta is what one event adds to an hourly bucket.
type ActivityDelta struct {
	Messages, Replies, Threads, Attachments, Joins, Leaves int
}

// ApplyActivity records one event once (consumer_inbox), adds its delta to
// the community's hourly bucket and, for an author, folds them into the
// day's distinct-author sketch. Returns false for a duplicate event.
func (r *DiscoveryRepo) ApplyActivity(ctx context.Context, eventID, communityID uuid.UUID, at time.Time, d ActivityDelta, author uuid.UUID) (bool, error) {
	fresh := false
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO community.consumer_inbox (consumer_name, source_event_id, state, processed_at)
			VALUES ($1, $2, 'PROCESSED', now()) ON CONFLICT DO NOTHING`, ActivityConsumer, eventID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // already applied
		}
		fresh = true
		if _, err := tx.Exec(ctx, `
			INSERT INTO community.discovery_activity_hourly AS h
			       (community_id, bucket_hour, messages, thread_replies, threads_created, attachments, joins, leaves)
			VALUES ($1, date_trunc('hour', $2::timestamptz), $3, $4, $5, $6, $7, $8)
			ON CONFLICT (community_id, bucket_hour) DO UPDATE SET
			    messages = h.messages + EXCLUDED.messages, thread_replies = h.thread_replies + EXCLUDED.thread_replies,
			    threads_created = h.threads_created + EXCLUDED.threads_created, attachments = h.attachments + EXCLUDED.attachments,
			    joins = h.joins + EXCLUDED.joins, leaves = h.leaves + EXCLUDED.leaves`,
			communityID, at, d.Messages, d.Replies, d.Threads, d.Attachments, d.Joins, d.Leaves); err != nil {
			return err
		}
		if author == uuid.Nil {
			return nil
		}
		return foldAuthor(ctx, tx, communityID, at, author)
	})
	return fresh, err
}

func foldAuthor(ctx context.Context, tx pgx.Tx, communityID uuid.UUID, at time.Time, author uuid.UUID) error {
	day := at.UTC().Truncate(24 * time.Hour)
	if _, err := tx.Exec(ctx, `INSERT INTO community.discovery_authors_daily (community_id, day, hll)
		VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, communityID, day, discovery.NewHLL()); err != nil {
		return err
	}
	var hll []byte
	if err := tx.QueryRow(ctx, `SELECT hll FROM community.discovery_authors_daily
		WHERE community_id = $1 AND day = $2 FOR UPDATE`, communityID, day).Scan(&hll); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE community.discovery_authors_daily SET hll = $3 WHERE community_id = $1 AND day = $2`,
		communityID, day, discovery.HLLAdd(hll, author))
	return err
}

// ImportActivity adds backfilled counts (admin job): no inbox, the caller
// runs it once per window.
func (r *DiscoveryRepo) ImportActivity(ctx context.Context, communityID uuid.UUID, hour time.Time, d ActivityDelta) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO community.discovery_activity_hourly AS h
		       (community_id, bucket_hour, messages, thread_replies, threads_created, attachments)
		VALUES ($1, date_trunc('hour', $2::timestamptz), $3, $4, $5, $6)
		ON CONFLICT (community_id, bucket_hour) DO UPDATE SET
		    messages = GREATEST(h.messages, EXCLUDED.messages), thread_replies = GREATEST(h.thread_replies, EXCLUDED.thread_replies),
		    threads_created = GREATEST(h.threads_created, EXCLUDED.threads_created), attachments = GREATEST(h.attachments, EXCLUDED.attachments)`,
		communityID, hour, d.Messages, d.Replies, d.Threads, d.Attachments)
	return err
}

// ImportAuthors folds backfilled authors of one community and day (the ids
// are used for the sketch and dropped).
func (r *DiscoveryRepo) ImportAuthors(ctx context.Context, communityID uuid.UUID, day time.Time, authors []uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		for _, a := range authors {
			if err := foldAuthor(ctx, tx, communityID, day, a); err != nil {
				return err
			}
		}
		return nil
	})
}

// PublicThread is one guest-visible thread (title and counters only).
type PublicThread struct {
	ThreadID, CommunityID, ChannelID uuid.UUID
	RootMessageID, CreatedBy         *uuid.UUID
	Name                             string
	ReplyCount                       int
	CreatedAt, LastActivityAt        time.Time
}

// UpsertThread keeps the public thread row current (newest counters win).
func (r *DiscoveryRepo) UpsertThread(ctx context.Context, t PublicThread) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO community.discovery_threads AS d
		       (thread_id, community_id, channel_id, root_message_id, created_by_user_id, name, reply_count, created_at, last_activity_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		ON CONFLICT (thread_id) DO UPDATE SET
		    name = EXCLUDED.name,
		    reply_count = GREATEST(d.reply_count, EXCLUDED.reply_count),
		    last_activity_at = GREATEST(d.last_activity_at, EXCLUDED.last_activity_at),
		    root_message_id = COALESCE(d.root_message_id, EXCLUDED.root_message_id),
		    created_by_user_id = COALESCE(d.created_by_user_id, EXCLUDED.created_by_user_id)`,
		t.ThreadID, t.CommunityID, t.ChannelID, t.RootMessageID, t.CreatedBy, t.Name, t.ReplyCount, t.LastActivityAt)
	return err
}

// DeleteThread removes a public thread (closed/locked thread, deleted root).
func (r *DiscoveryRepo) DeleteThread(ctx context.Context, threadID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM community.discovery_threads WHERE thread_id = $1`, threadID)
	return err
}

// DeleteThreadsByRoot removes the thread whose root message was deleted.
func (r *DiscoveryRepo) DeleteThreadsByRoot(ctx context.Context, rootMessageID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM community.discovery_threads WHERE root_message_id = $1`, rootMessageID)
	return err
}

// DeleteThreadsByAuthor removes an erased author's threads.
func (r *DiscoveryRepo) DeleteThreadsByAuthor(ctx context.Context, userID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM community.discovery_threads WHERE created_by_user_id = $1`, userID)
	return err
}

// ScoreInput is one community's recent activity for the scorer.
type ScoreInput struct {
	CommunityID uuid.UUID
	Members     int
	Hours       []discovery.Hour
	Sketches    map[time.Time][]byte // day → HLL
}

// LoadScoreInputs reads the last 14 days of activity of public, active
// communities (communities with no activity are cleared by ClearIdle).
func (r *DiscoveryRepo) LoadScoreInputs(ctx context.Context, now time.Time) (map[uuid.UUID]*ScoreInput, error) {
	since := now.Add(-14 * 24 * time.Hour)
	out := map[uuid.UUID]*ScoreInput{}
	rows, err := r.pool.Query(ctx, `
		SELECT h.community_id, c.member_count, h.bucket_hour, h.messages, h.thread_replies, h.threads_created,
		       h.attachments, h.joins, h.leaves
		FROM community.discovery_activity_hourly h
		JOIN community.communities c ON c.id = h.community_id
		WHERE h.bucket_hour >= $1 AND c.visibility = 'PUBLIC' AND c.state = 'ACTIVE' AND c.deleted_at IS NULL`, since)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var members int
		var h discovery.Hour
		if err := rows.Scan(&id, &members, &h.At, &h.Messages, &h.Replies, &h.Threads, &h.Attachments, &h.Joins, &h.Leaves); err != nil {
			rows.Close()
			return nil, err
		}
		in := out[id]
		if in == nil {
			in = &ScoreInput{CommunityID: id, Members: members, Sketches: map[time.Time][]byte{}}
			out[id] = in
		}
		in.Hours = append(in.Hours, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	srows, err := r.pool.Query(ctx, `SELECT community_id, day, hll FROM community.discovery_authors_daily WHERE day >= $1`,
		now.Add(-8*24*time.Hour).Truncate(24*time.Hour))
	if err != nil {
		return nil, err
	}
	defer srows.Close()
	for srows.Next() {
		var id uuid.UUID
		var day time.Time
		var hll []byte
		if err := srows.Scan(&id, &day, &hll); err != nil {
			return nil, err
		}
		if in := out[id]; in != nil {
			in.Sketches[day.UTC()] = hll
		}
	}
	return out, srows.Err()
}

// ScoreRow is one computed row.
type ScoreRow struct {
	CommunityID uuid.UUID
	Authors7d   int
	discovery.Scores
}

// SaveScores upserts the computed rows and makes every other community
// ineligible (no activity in 14 days), in one transaction.
func (r *DiscoveryRepo) SaveScores(ctx context.Context, rows []ScoreRow, now time.Time) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		batch := &pgx.Batch{}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, s := range rows {
			ids = append(ids, s.CommunityID)
			batch.Queue(`
				INSERT INTO community.discovery_scores (community_id, activity_24h, activity_7d, activity_prev_7d, messages_7d,
				    authors_7d, joins_7d, trending_score, rising_score, gem_score, eligible, computed_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
				ON CONFLICT (community_id) DO UPDATE SET activity_24h = EXCLUDED.activity_24h, activity_7d = EXCLUDED.activity_7d,
				    activity_prev_7d = EXCLUDED.activity_prev_7d, messages_7d = EXCLUDED.messages_7d, authors_7d = EXCLUDED.authors_7d,
				    joins_7d = EXCLUDED.joins_7d, trending_score = EXCLUDED.trending_score, rising_score = EXCLUDED.rising_score,
				    gem_score = EXCLUDED.gem_score, eligible = EXCLUDED.eligible, computed_at = EXCLUDED.computed_at`,
				s.CommunityID, s.Activity24h, s.Activity7d, s.ActivityPrev7d, s.Messages7d, s.Authors7d, s.Joins7d,
				s.Trending, s.Rising, s.Gem, s.Eligible, now)
		}
		batch.Queue(`UPDATE community.discovery_scores SET eligible = false, trending_score = 0, rising_score = 0, gem_score = 0,
			activity_24h = 0, activity_7d = 0, computed_at = $2 WHERE NOT (community_id = ANY($1)) AND (eligible OR activity_7d > 0)`, ids, now)
		return tx.SendBatch(ctx, batch).Close()
	})
}

// RollupTopics recomputes the topic pulse for hours since `since`.
func (r *DiscoveryRepo) RollupTopics(ctx context.Context, since time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO community.discovery_topic_hourly AS t (topic_key, bucket_hour, activity, active_communities)
		SELECT k.key, h.bucket_hour,
		       sum(h.messages + 2 * h.thread_replies + 3 * h.threads_created + 1.5 * h.attachments),
		       count(DISTINCT h.community_id)
		FROM community.discovery_activity_hourly h
		JOIN community.communities c ON c.id = h.community_id
		CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(c.settings -> 'topic_keys', '[]'::jsonb)) AS k(key)
		WHERE h.bucket_hour >= $1 AND c.visibility = 'PUBLIC' AND c.state = 'ACTIVE' AND c.deleted_at IS NULL
		GROUP BY k.key, h.bucket_hour
		ON CONFLICT (topic_key, bucket_hour) DO UPDATE SET activity = EXCLUDED.activity, active_communities = EXCLUDED.active_communities`,
		since.Truncate(time.Hour))
	return err
}

// Purge drops data past retention.
func (r *DiscoveryRepo) Purge(ctx context.Context, now time.Time) error {
	b := &pgx.Batch{}
	b.Queue(`DELETE FROM community.discovery_activity_hourly WHERE bucket_hour < $1`, now.Add(-35*24*time.Hour))
	b.Queue(`DELETE FROM community.discovery_topic_hourly WHERE bucket_hour < $1`, now.Add(-35*24*time.Hour))
	b.Queue(`DELETE FROM community.discovery_authors_daily WHERE day < $1`, now.Add(-15*24*time.Hour))
	b.Queue(`DELETE FROM community.discovery_threads WHERE last_activity_at < $1`, now.Add(-30*24*time.Hour))
	b.Queue(`DELETE FROM community.discovery_glints WHERE published_at < $1`, now.Add(-30*24*time.Hour))
	b.Queue(`DELETE FROM community.consumer_inbox WHERE consumer_name = $1 AND first_received_at < $2`, ActivityConsumer, now.Add(-7*24*time.Hour))
	return r.pool.SendBatch(ctx, b).Close()
}

// TryLock takes a session advisory lock on a dedicated connection; release
// with the returned func. ok=false: another worker holds it.
func (r *DiscoveryRepo) TryLock(ctx context.Context, key int64) (func(), bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&ok); err != nil || !ok {
		conn.Release()
		return nil, false, err
	}
	return func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, key)
		conn.Release()
	}, true, nil
}

// ---- reads ----------------------------------------------------------------

// Card is a public community card with its discovery stats.
type Card struct {
	ID              uuid.UUID
	Slug, Name      string
	Description     *string
	IconObjectKey   *string
	BannerObjectKey *string
	TopicKeys       []string
	MemberCount     int
	CreatedAt       time.Time
	Language        *string
	JoinPolicy      string
	Activity7d      float64
	ActivityPrev7d  float64
	Messages7d      int
	Authors7d       int
	Trending        float64
}

// ListFilter selects a discovery listing.
type ListFilter struct {
	Sort     string // trending | rising | gems | members | new
	Topics   []string
	Language string
	Query    string
	IDs      []uuid.UUID // lookup mode (any sort ignored)
	// AnyVisibility (with IDs only): the caller is a member of these
	// communities (home index), so private ones are included too.
	AnyVisibility bool
	Limit         int
	Offset        int
}

const cardCols = `c.id, c.slug, c.name, c.description, c.icon_object_key, c.banner_object_key, c.settings -> 'topic_keys',
	c.member_count, c.created_at, c.primary_language, c.join_policy,
	COALESCE(s.activity_7d, 0), COALESCE(s.activity_prev_7d, 0), COALESCE(s.messages_7d, 0), COALESCE(s.authors_7d, 0),
	COALESCE(s.trending_score, 0)`

// ListCards is the discovery listing over PUBLIC ACTIVE communities.
func (r *DiscoveryRepo) ListCards(ctx context.Context, f ListFilter) ([]Card, error) {
	if f.Limit <= 0 || f.Limit > 48 {
		f.Limit = 24
	}
	if f.Offset < 0 || f.Offset > 1000 {
		f.Offset = 0
	}
	where := []string{`c.visibility = 'PUBLIC'`, `c.state = 'ACTIVE'`, `c.deleted_at IS NULL`}
	if f.AnyVisibility && len(f.IDs) > 0 {
		where = []string{`c.state IN ('ACTIVE', 'ARCHIVED')`, `c.deleted_at IS NULL`}
	}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if len(f.IDs) > 0 {
		where = append(where, "c.id = ANY("+arg(f.IDs)+")")
	}
	if len(f.Topics) > 0 {
		where = append(where, "c.settings -> 'topic_keys' ?| "+arg(f.Topics)+"::text[]")
	}
	if f.Language != "" {
		where = append(where, "c.primary_language = "+arg(f.Language))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
		p := arg(like)
		where = append(where, "(c.name ILIKE "+p+" OR c.slug ILIKE "+p+" OR c.description ILIKE "+p+")")
	}
	order := "c.created_at DESC, c.id DESC"
	switch f.Sort {
	case "trending":
		where = append(where, "s.eligible")
		order = "s.trending_score DESC, c.id"
	case "rising":
		where = append(where, "s.eligible AND s.rising_score > 0")
		order = "s.rising_score DESC, c.id"
	case "gems":
		where = append(where, "s.eligible AND s.gem_score > 0")
		order = "s.gem_score DESC, c.id"
	case "members":
		order = "c.member_count DESC, c.id"
	}
	sql := `SELECT ` + cardCols + ` FROM community.communities c
		LEFT JOIN community.discovery_scores s ON s.community_id = c.id
		WHERE ` + strings.Join(where, " AND ") + ` ORDER BY ` + order +
		` LIMIT ` + arg(f.Limit) + ` OFFSET ` + arg(f.Offset)
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: discovery list: %w", err)
	}
	defer rows.Close()
	out := make([]Card, 0, f.Limit)
	for rows.Next() {
		var c Card
		var topics []byte
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.Description, &c.IconObjectKey, &c.BannerObjectKey, &topics,
			&c.MemberCount, &c.CreatedAt, &c.Language, &c.JoinPolicy, &c.Activity7d, &c.ActivityPrev7d, &c.Messages7d, &c.Authors7d, &c.Trending); err != nil {
			return nil, err
		}
		if len(topics) > 0 {
			_ = json.Unmarshal(topics, &c.TopicKeys)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// TopicPulse is one topic's activity.
type TopicPulse struct {
	TopicKey          string
	Communities       int
	ActiveCommunities int
	Activity24h       float64
	Activity7d        float64
	Spark             []float64 // 24 hourly values, oldest first
	Top               []uuid.UUID
}

// Pulse returns activity per topic (only topics with public communities).
func (r *DiscoveryRepo) Pulse(ctx context.Context, now time.Time) ([]TopicPulse, error) {
	byKey := map[string]*TopicPulse{}
	get := func(k string) *TopicPulse {
		p := byKey[k]
		if p == nil {
			p = &TopicPulse{TopicKey: k, Spark: make([]float64, 24)}
			byKey[k] = p
		}
		return p
	}
	b := &pgx.Batch{}
	b.Queue(`SELECT k.key, count(*) FROM community.communities c
		CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(c.settings -> 'topic_keys', '[]'::jsonb)) AS k(key)
		WHERE c.visibility = 'PUBLIC' AND c.state = 'ACTIVE' AND c.deleted_at IS NULL GROUP BY k.key`)
	hourNow := now.Truncate(time.Hour)
	b.Queue(`SELECT topic_key, bucket_hour, activity, active_communities FROM community.discovery_topic_hourly
		WHERE bucket_hour >= $1`, hourNow.Add(-7*24*time.Hour))
	b.Queue(`SELECT key, community_id FROM (
		    SELECT k.key, c.id AS community_id,
		           row_number() OVER (PARTITION BY k.key ORDER BY s.trending_score DESC, c.member_count DESC) AS rn
		    FROM community.communities c
		    JOIN community.discovery_scores s ON s.community_id = c.id AND s.eligible
		    CROSS JOIN LATERAL jsonb_array_elements_text(COALESCE(c.settings -> 'topic_keys', '[]'::jsonb)) AS k(key)
		    WHERE c.visibility = 'PUBLIC' AND c.state = 'ACTIVE' AND c.deleted_at IS NULL) x
		WHERE rn <= 3`)
	br := r.pool.SendBatch(ctx, b)
	defer br.Close()
	rows, err := br.Query()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			rows.Close()
			return nil, err
		}
		get(k).Communities = n
	}
	rows.Close()
	rows, err = br.Query()
	if err != nil {
		return nil, err
	}
	active24 := map[string]int{}
	for rows.Next() {
		var k string
		var at time.Time
		var a float64
		var n int
		if err := rows.Scan(&k, &at, &a, &n); err != nil {
			rows.Close()
			return nil, err
		}
		p := get(k)
		p.Activity7d += a
		age := int(hourNow.Sub(at.UTC()).Hours())
		if age < 24 {
			p.Activity24h += a
			p.Spark[23-age] += a
			if n > active24[k] {
				active24[k] = n
			}
		}
	}
	rows.Close()
	rows, err = br.Query()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		var id uuid.UUID
		if err := rows.Scan(&k, &id); err != nil {
			rows.Close()
			return nil, err
		}
		get(k).Top = append(get(k).Top, id)
	}
	rows.Close()
	out := make([]TopicPulse, 0, len(byKey))
	for k, p := range byKey {
		p.ActiveCommunities = active24[k]
		if p.Communities > 0 {
			out = append(out, *p)
		}
	}
	return out, nil
}

// Discussion is a public thread with its community.
type Discussion struct {
	PublicThread
	CommunitySlug, CommunityName string
	TopicKeys                    []string
}

// Discussions lists active public threads (most replies in the last 7 days).
func (r *DiscoveryRepo) Discussions(ctx context.Context, topics []string, communityIDs []uuid.UUID, limit int, now time.Time) ([]Discussion, error) {
	if limit <= 0 || limit > 30 {
		limit = 12
	}
	rows, err := r.pool.Query(ctx, `
		SELECT d.thread_id, d.community_id, d.channel_id, d.root_message_id, d.created_by_user_id, d.name, d.reply_count,
		       d.created_at, d.last_activity_at, c.slug, c.name, c.settings -> 'topic_keys'
		FROM community.discovery_threads d
		JOIN community.communities c ON c.id = d.community_id
		WHERE d.last_activity_at >= $1 AND d.reply_count > 0
		  AND c.visibility = 'PUBLIC' AND c.state = 'ACTIVE' AND c.deleted_at IS NULL
		  AND (cardinality($2::text[]) = 0 OR c.settings -> 'topic_keys' ?| $2::text[])
		  AND (cardinality($3::uuid[]) = 0 OR d.community_id = ANY($3))
		ORDER BY d.reply_count DESC, d.last_activity_at DESC
		LIMIT $4`, now.Add(-7*24*time.Hour), nonNilStrings(topics), nonNilIDs(communityIDs), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Discussion
	for rows.Next() {
		var d Discussion
		var topicsJSON []byte
		if err := rows.Scan(&d.ThreadID, &d.CommunityID, &d.ChannelID, &d.RootMessageID, &d.CreatedBy, &d.Name, &d.ReplyCount,
			&d.CreatedAt, &d.LastActivityAt, &d.CommunitySlug, &d.CommunityName, &topicsJSON); err != nil {
			return nil, err
		}
		if len(topicsJSON) > 0 {
			_ = json.Unmarshal(topicsJSON, &d.TopicKeys)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LanguageCount is one language facet.
type LanguageCount struct {
	Language    string
	Communities int
}

// Languages counts public communities per primary language.
func (r *DiscoveryRepo) Languages(ctx context.Context) ([]LanguageCount, error) {
	rows, err := r.pool.Query(ctx, `SELECT primary_language, count(*) FROM community.communities
		WHERE visibility = 'PUBLIC' AND state = 'ACTIVE' AND deleted_at IS NULL AND primary_language IS NOT NULL
		GROUP BY primary_language ORDER BY count(*) DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LanguageCount
	for rows.Next() {
		var l LanguageCount
		if err := rows.Scan(&l.Language, &l.Communities); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// AssetKey returns a community's icon or banner object key and whether the
// community is public (cache policy).
func (r *DiscoveryRepo) AssetKey(ctx context.Context, communityID uuid.UUID, kind string) (key string, public bool, err error) {
	col := "icon_object_key"
	if kind == "banner" {
		col = "banner_object_key"
	}
	var k *string
	var vis, state string
	err = r.pool.QueryRow(ctx, `SELECT `+col+`, visibility, state FROM community.communities
		WHERE id = $1 AND deleted_at IS NULL`, communityID).Scan(&k, &vis, &state)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (k == nil || *k == "")) {
		return "", false, ErrNotFound
	}
	if err != nil {
		return "", false, err
	}
	return *k, vis == "PUBLIC" && state == "ACTIVE", nil
}

// IsActiveMember reports whether the user is an ACTIVE member or the owner.
func (r *DiscoveryRepo) IsActiveMember(ctx context.Context, communityID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (
		    SELECT 1 FROM community.community_memberships WHERE community_id = $1 AND user_id = $2 AND status = 'ACTIVE')
		 OR EXISTS (SELECT 1 FROM community.communities WHERE id = $1 AND owner_user_id = $2)`, communityID, userID).Scan(&ok)
	return ok, err
}

// SetLanguage backfills primary_language (WorldSeed / admin tool).
func (r *DiscoveryRepo) SetLanguage(ctx context.Context, communityID uuid.UUID, lang string) error {
	_, err := r.pool.Exec(ctx, `UPDATE community.communities SET primary_language = $2 WHERE id = $1`, communityID, lang)
	return err
}

func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func nonNilIDs(v []uuid.UUID) []uuid.UUID {
	if v == nil {
		return []uuid.UUID{}
	}
	return v
}
