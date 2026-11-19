package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// SetMemberLimit applies the community's plan member limit
// (entitlement.changed). Joins already guard on member_limit, so a lower
// limit only blocks new joins; members above it are never removed. Writes
// community.updated so caches and clients refresh. No-op when unchanged.
func (r *CommunityRepo) SetMemberLimit(ctx context.Context, communityID uuid.UUID, limit *int, now time.Time) (bool, error) {
	var n, ob int64
	err := r.pool.QueryRow(ctx, `
		WITH upd AS (
		    UPDATE community.communities
		       SET member_limit = $2, updated_at = $3, version = version + 1
		     WHERE id = $1 AND deleted_at IS NULL AND member_limit IS DISTINCT FROM $2
		    RETURNING id, version
		), ob AS (
		    INSERT INTO community.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
		        schema_version, occurred_at, created_at, payload, next_attempt_at)
		    SELECT $4, 'community', upd.id, upd.version, 'community.updated', 1, $3, $3,
		           jsonb_build_object('community_id', upd.id, 'member_limit', $2::int, 'reason', 'PLAN_CHANGED'), $3
		      FROM upd
		    RETURNING 1
		)
		SELECT (SELECT count(*) FROM upd),
		       (SELECT count(*) FROM (SELECT pg_notify('community_outbox', '') FROM ob LIMIT 1) x)`,
		communityID, limit, now, uuid.Must(uuid.NewV7())).Scan(&n, &ob)
	if err != nil {
		return false, fmt.Errorf("postgres: set member limit: %w", err)
	}
	return n == 1, nil
}
