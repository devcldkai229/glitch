package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// GlintFact is what one Publishing glint.published / glint.updated /
// glint.removed event says about a Glint's eligibility for Discovery.
type GlintFact struct {
	GlintID     uuid.UUID
	CommunityID *uuid.UUID
	Version     int64
	Eligible    bool
	PublishedAt time.Time
}

// UpsertGlint applies a fact only when it is newer than the stored one, so a
// late or replayed event never resurrects a removed Glint.
func (r *DiscoveryRepo) UpsertGlint(ctx context.Context, f GlintFact) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO community.discovery_glints (glint_id, community_id, version, eligible, published_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (glint_id) DO UPDATE
		   SET community_id = EXCLUDED.community_id, version = EXCLUDED.version, eligible = EXCLUDED.eligible,
		       published_at = EXCLUDED.published_at, updated_at = now()
		 WHERE community.discovery_glints.version < EXCLUDED.version`,
		f.GlintID, f.CommunityID, f.Version, f.Eligible, f.PublishedAt)
	return err
}

// SetGlintCounts stores engagement totals observed at at (newer only). A
// Glint Discovery has not seen yet is ignored: only eligible ones matter.
func (r *DiscoveryRepo) SetGlintCounts(ctx context.Context, glintID uuid.UUID, reactions, comments int64, at time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE community.discovery_glints
		   SET reactions = GREATEST($2, 0), comments = GREATEST($3, 0), counts_at = $4, updated_at = now()
		 WHERE glint_id = $1 AND (counts_at IS NULL OR counts_at < $4)`, glintID, reactions, comments, at)
	return err
}

// MaxTrendingGlints bounds one trending read.
const MaxTrendingGlints = 100

// TrendingGlints ranks eligible Glints of the last 7 days by engagement with
// time decay (Hacker-News style gravity 1.5). Scored at read time: the window
// is small and bounded by idx_discovery_glints_window.
func (r *DiscoveryRepo) TrendingGlints(ctx context.Context, limit int, now time.Time) ([]uuid.UUID, error) {
	if limit < 1 || limit > MaxTrendingGlints {
		limit = MaxTrendingGlints
	}
	rows, err := r.pool.Query(ctx, `
		SELECT glint_id
		  FROM community.discovery_glints
		 WHERE eligible AND published_at >= $1::timestamptz - interval '7 days' AND published_at <= $1::timestamptz
		 ORDER BY (1 + reactions + 2 * comments)
		          / power(GREATEST(extract(epoch FROM ($1::timestamptz - published_at)) / 3600.0, 0) + 2, 1.5) DESC,
		          published_at DESC, glint_id DESC
		 LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]uuid.UUID, 0, limit)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
