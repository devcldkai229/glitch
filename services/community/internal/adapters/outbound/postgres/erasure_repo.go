package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Account erasure (identity.user.deletion_started): Community removes the
// user from every community in short batches, archives any community the
// user still owns (the deletion request was refused while they owned one, so
// these are created during the grace period), cancels pending ownership
// transfers addressed to them, and answers community.user_erasure_completed.

// OwnedActive serves #61 (deletion guard) on idx_communities_owner.
func (r *CommunityRepo) OwnedActive(ctx context.Context, userID uuid.UUID) ([]ports.OwnedCommunity, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, name FROM community.communities
		 WHERE owner_user_id = $1 AND deleted_at IS NULL AND state = 'ACTIVE'
		 ORDER BY created_at
		 LIMIT 100`, userID)
	if err != nil {
		return nil, fmt.Errorf("postgres: owned communities: %w", err)
	}
	defer rows.Close()
	out := []ports.OwnedCommunity{}
	for rows.Next() {
		var c ports.OwnedCommunity
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// EraseMembershipsSQL: one batch of the user's open memberships, by
// idx_community_memberships_user_status_joined. Communities are locked in id
// order before the count update so concurrent joins/leaves cannot deadlock
// with it beyond what the retry absorbs. $1 user, $2 limit, $3 now,
// $4 audit ids, $5 event ids (≥ limit each).
const EraseMembershipsSQL = `
	WITH m AS (
	    SELECT id, community_id, status FROM community.community_memberships
	     WHERE user_id = $1 AND status IN ('ACTIVE', 'INVITED', 'PENDING')
	     ORDER BY community_id
	     LIMIT $2
	     FOR UPDATE
	), counts AS (
	    SELECT community_id, count(*) AS n FROM m WHERE status = 'ACTIVE' GROUP BY community_id
	), lockc AS (
	    SELECT c.id FROM community.communities c
	     WHERE c.id IN (SELECT community_id FROM counts)
	     ORDER BY c.id
	     FOR NO KEY UPDATE
	), upd AS (
	    UPDATE community.community_memberships cm
	       SET status = 'LEFT', left_at = $3, roles_version = cm.roles_version + 1,
	           version = cm.version + 1, updated_at = $3
	      FROM m
	     WHERE cm.id = m.id
	    RETURNING cm.id, cm.community_id, m.status AS was
	), grants AS (
	    DELETE FROM community.membership_role_grants WHERE membership_id IN (SELECT id FROM upd) RETURNING 1
	), cnt AS (
	    UPDATE community.communities c
	       SET member_count = GREATEST(c.member_count - counts.n, 0), updated_at = $3
	      FROM counts
	     WHERE c.id = counts.community_id AND c.id IN (SELECT id FROM lockc)
	    RETURNING 1
	), numbered AS (
	    SELECT upd.*, row_number() OVER (ORDER BY upd.id) AS rn FROM upd
	), audit AS (
	    INSERT INTO community.access_policy_audit (id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at)
	    SELECT a.id, u.community_id, 'MEMBERSHIP', u.id, $1, 'member.left', 0, $3
	      FROM numbered u JOIN unnest($4::uuid[]) WITH ORDINALITY AS a(id, ord) ON a.ord = u.rn
	    RETURNING 1
	), ob AS (
	    INSERT INTO community.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
	        schema_version, occurred_at, created_at, payload, next_attempt_at)
	    SELECT e.id, 'membership', u.id, 1, 'member.left', 1, $3, $3,
	           jsonb_build_object('community_id', u.community_id, 'user_id', $1::uuid, 'membership_id', u.id,
	               'reason', 'ACCOUNT_DELETION'), $3
	      FROM numbered u JOIN unnest($5::uuid[]) WITH ORDINALITY AS e(id, ord) ON e.ord = u.rn
	     WHERE u.was = 'ACTIVE'
	    RETURNING 1
	), n AS (
	    SELECT pg_notify('community_outbox', '') FROM ob LIMIT 1
	)
	SELECT (SELECT count(*) FROM m), (SELECT count(*) FROM upd), (SELECT count(*) FROM ob), (SELECT count(*) FROM n), (SELECT count(*) FROM cnt)`

// ArchiveOwnedSQL archives the user's remaining ACTIVE communities (≤ $2)
// with audit and community.archived events. $1 user, $2 limit, $3 now,
// $4 audit ids, $5 event ids.
const ArchiveOwnedSQL = `
	WITH c AS (
	    SELECT id FROM community.communities
	     WHERE owner_user_id = $1 AND deleted_at IS NULL AND state = 'ACTIVE'
	     ORDER BY id
	     LIMIT $2
	     FOR NO KEY UPDATE
	), upd AS (
	    UPDATE community.communities k
	       SET state = 'ARCHIVED', archived_at = $3, updated_at = $3,
	           version = k.version + 1, policy_version = k.policy_version + 1
	      FROM c
	     WHERE k.id = c.id
	    RETURNING k.id, k.version, k.policy_version
	), numbered AS (
	    SELECT upd.*, row_number() OVER (ORDER BY upd.id) AS rn FROM upd
	), audit AS (
	    INSERT INTO community.access_policy_audit (id, community_id, resource_type, resource_id, actor_user_id, action, policy_version, created_at)
	    SELECT a.id, u.id, 'COMMUNITY', u.id, $1, 'community.archived', u.policy_version, $3
	      FROM numbered u JOIN unnest($4::uuid[]) WITH ORDINALITY AS a(id, ord) ON a.ord = u.rn
	    RETURNING 1
	), ob AS (
	    INSERT INTO community.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version, event_type,
	        schema_version, occurred_at, created_at, payload, next_attempt_at)
	    SELECT e.id, 'community', u.id, u.version, 'community.archived', 1, $3, $3,
	           jsonb_build_object('community_id', u.id, 'from_state', 'ACTIVE', 'to_state', 'ARCHIVED',
	               'version', u.version, 'policy_version', u.policy_version, 'reason', 'ACCOUNT_DELETION'), $3
	      FROM numbered u JOIN unnest($5::uuid[]) WITH ORDINALITY AS e(id, ord) ON e.ord = u.rn
	    RETURNING 1
	), n AS (
	    SELECT pg_notify('community_outbox', '') FROM ob LIMIT 1
	)
	SELECT (SELECT count(*) FROM c), (SELECT count(*) FROM n)`

// CancelTransfersSQL cancels pending ownership transfers from or to the user.
// The table holds at most one PENDING row per community (uq partial index);
// this rare erasure-only scan has no dedicated index on purpose.
const CancelTransfersSQL = `
	UPDATE community.ownership_transfers
	   SET state = 'CANCELLED', updated_at = $2, version = version + 1
	 WHERE state = 'PENDING' AND (from_user_id = $1 OR to_user_id = $1)`

// CompleteErasureSQL writes the saga answer. $1 user, $2 request, $3 now, $4 event id.
const CompleteErasureSQL = `
	WITH ob AS (
	    INSERT INTO community.outbox_events (event_id, aggregate_type, aggregate_id, event_type,
	        schema_version, occurred_at, created_at, payload, next_attempt_at)
	    VALUES ($4, 'user', $1, 'community.user_erasure_completed', 1, $3, $3,
	            jsonb_build_object('user_id', $1::uuid, 'request_id', $2::uuid, 'service', 'community'), $3)
	    RETURNING 1
	)
	SELECT count(*), (SELECT count(*) FROM (SELECT pg_notify('community_outbox', '') FROM ob LIMIT 1) x) FROM ob`

// ErasureBatchSize bounds one membership batch (one short transaction).
const ErasureBatchSize = 200

var _ ports.ErasureRepository = (*CommunityRepo)(nil)

func newIDs(n int) []uuid.UUID {
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.Must(uuid.NewV7())
	}
	return ids
}

func retryable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001")
}

// EraseUserStep runs one short transaction of the erasure: a membership
// batch, or — once none are left — the owned-community archive, transfer
// cancellation and the completion event. done=true after the completion.
func (r *CommunityRepo) EraseUserStep(ctx context.Context, userID, requestID uuid.UUID, now time.Time) (done bool, err error) {
	for attempt := 0; attempt < 3; attempt++ {
		done, err = r.eraseUserStep(ctx, userID, requestID, now)
		if !retryable(err) {
			return done, err
		}
	}
	return done, err
}

func (r *CommunityRepo) eraseUserStep(ctx context.Context, userID, requestID uuid.UUID, now time.Time) (bool, error) {
	done := false
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var picked, left, events, notified, counted int64
		if err := tx.QueryRow(ctx, EraseMembershipsSQL, userID, ErasureBatchSize, now,
			newIDs(ErasureBatchSize), newIDs(ErasureBatchSize)).Scan(&picked, &left, &events, &notified, &counted); err != nil {
			return fmt.Errorf("postgres: erase memberships: %w", err)
		}
		if picked > 0 {
			return nil // more batches may follow
		}
		var archived, n int64
		if err := tx.QueryRow(ctx, ArchiveOwnedSQL, userID, 100, now, newIDs(100), newIDs(100)).Scan(&archived, &n); err != nil {
			return fmt.Errorf("postgres: archive owned: %w", err)
		}
		if archived == 100 {
			return nil // unlikely: more owned communities next step
		}
		if _, err := tx.Exec(ctx, CancelTransfersSQL, userID, now); err != nil {
			return fmt.Errorf("postgres: cancel transfers: %w", err)
		}
		var c, cn int64
		if err := tx.QueryRow(ctx, CompleteErasureSQL, userID, requestID, now, uuid.Must(uuid.NewV7())).Scan(&c, &cn); err != nil {
			return fmt.Errorf("postgres: erasure completion: %w", err)
		}
		done = true
		return nil
	})
	return done, err
}
