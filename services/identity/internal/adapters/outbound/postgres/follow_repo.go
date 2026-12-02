package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/follow"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// FollowRepo persists identity.user_follows (00010) with pgx. Writes lock the
// edge by its PK and commit the outbox event in the same transaction; counters
// move by trigger. Reads skip any pair with an active block (a block wins).
type FollowRepo struct {
	db *DB
}

// NewFollowRepo constructs a FollowRepo.
func NewFollowRepo(db *DB) *FollowRepo { return &FollowRepo{db: db} }

// Follow event types: created/requested/accepted are durable (Notification);
// removed is realtime-only.
const (
	EventFollowCreated   = "identity.follow.created"
	EventFollowRequested = "identity.follow.requested"
	EventFollowAccepted  = "identity.follow.accepted"
	EventFollowRemoved   = "identity.follow.removed"
)

const followCols = `follower_id, followee_id, state, created_at, accepted_at, updated_at, version`
const followColsF = `f.follower_id, f.followee_id, f.state, f.created_at, f.accepted_at, f.updated_at, f.version`

// notBlocked is true when neither a nor b blocks the other (PK-prefix probes
// on uq_user_blocks (blocker, blocked)).
func notBlocked(a, b string) string {
	return `NOT EXISTS (SELECT 1 FROM identity.user_blocks ub
	          WHERE ((ub.blocker_user_id = ` + a + ` AND ub.blocked_user_id = ` + b + `)
	              OR (ub.blocker_user_id = ` + b + ` AND ub.blocked_user_id = ` + a + `))
	            AND (ub.expires_at IS NULL OR ub.expires_at > now()))`
}

func scanFollow(row pgx.Row) (follow.Follow, error) {
	var f follow.Follow
	var state string
	err := row.Scan(&f.FollowerID, &f.FolloweeID, &state, &f.CreatedAt, &f.AcceptedAt, &f.UpdatedAt, &f.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return follow.Follow{}, ports.ErrFollowNotFound
	}
	if err != nil {
		return follow.Follow{}, err
	}
	f.State = follow.State(state)
	return f, nil
}

func (r *FollowRepo) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.db.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Facts reads account states, the followee's visibility and blocks at once.
func (r *FollowRepo) Facts(ctx context.Context, follower, followee uuid.UUID) (ports.FollowFacts, error) {
	var f ports.FollowFacts
	err := r.db.Pool.QueryRow(ctx, `
		SELECT
		  COALESCE((SELECT status = 'ACTIVE' AND deleted_at IS NULL FROM identity.user_profiles WHERE id = $1), false),
		  COALESCE((SELECT status = 'ACTIVE' AND deleted_at IS NULL FROM identity.user_profiles WHERE id = $2), false),
		  COALESCE((SELECT profile_visibility = 'PRIVATE' FROM identity.user_profiles WHERE id = $2), false),
		  NOT `+notBlocked("$1::uuid", "$2::uuid"), follower, followee).
		Scan(&f.FollowerActive, &f.FolloweeActive, &f.FolloweePrivate, &f.Blocked)
	if err != nil {
		return ports.FollowFacts{}, fmt.Errorf("postgres: follow facts: %w", err)
	}
	return f, nil
}

// Follow inserts the edge or returns the existing one (idempotent).
func (r *FollowRepo) Follow(ctx context.Context, follower, followee uuid.UUID, state follow.State, now time.Time) (follow.Follow, follow.Outcome, error) {
	var out follow.Follow
	var outcome follow.Outcome
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var accepted *time.Time
		if state == follow.StateAccepted {
			accepted = &now
		}
		f, err := scanFollow(tx.QueryRow(ctx, `
			INSERT INTO identity.user_follows (follower_id, followee_id, state, created_at, accepted_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $4)
			ON CONFLICT (follower_id, followee_id) DO NOTHING
			RETURNING `+followCols, follower, followee, string(state), now, accepted))
		if err == nil {
			out = f
			if state == follow.StateAccepted {
				outcome = follow.OutcomeFollowed
				return insertFollowOutbox(ctx, tx, EventFollowCreated, f, followee, follower, now)
			}
			outcome = follow.OutcomeRequested
			return insertFollowOutbox(ctx, tx, EventFollowRequested, f, followee, follower, now)
		}
		if !errors.Is(err, ports.ErrFollowNotFound) {
			return fmt.Errorf("postgres: insert follow: %w", err)
		}
		if out, err = scanFollow(tx.QueryRow(ctx, `SELECT `+followCols+` FROM identity.user_follows
			WHERE follower_id = $1 AND followee_id = $2`, follower, followee)); err != nil {
			return fmt.Errorf("postgres: read follow: %w", err)
		}
		outcome = follow.OutcomeAlreadyFollowing
		if out.State == follow.StatePending {
			outcome = follow.OutcomeAlreadyPending
		}
		return nil
	})
	return out, outcome, err
}

// Accept approves follower's PENDING request to followee (idempotent).
func (r *FollowRepo) Accept(ctx context.Context, followee, follower uuid.UUID, now time.Time) (follow.Follow, error) {
	var out follow.Follow
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		f, err := scanFollow(tx.QueryRow(ctx, `SELECT `+followCols+` FROM identity.user_follows
			WHERE follower_id = $1 AND followee_id = $2 FOR UPDATE`, follower, followee))
		if err != nil {
			return err
		}
		if f.State == follow.StateAccepted {
			out = f
			return nil
		}
		if out, err = scanFollow(tx.QueryRow(ctx, `
			UPDATE identity.user_follows
			   SET state = 'ACCEPTED', accepted_at = $3, updated_at = $3, version = version + 1
			 WHERE follower_id = $1 AND followee_id = $2
			RETURNING `+followCols, follower, followee, now)); err != nil {
			return fmt.Errorf("postgres: accept follow: %w", err)
		}
		return insertFollowOutbox(ctx, tx, EventFollowAccepted, out, follower, followee, now)
	})
	return out, err
}

// Remove deletes follower -> followee (unfollow, cancel, decline, remove follower).
func (r *FollowRepo) Remove(ctx context.Context, follower, followee, actor uuid.UUID, now time.Time) (follow.Follow, error) {
	var out follow.Follow
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		if out, err = scanFollow(tx.QueryRow(ctx, `DELETE FROM identity.user_follows
			WHERE follower_id = $1 AND followee_id = $2 RETURNING `+followCols, follower, followee)); err != nil {
			return err
		}
		forUser := followee
		if actor == followee {
			forUser = follower
		}
		return insertFollowOutbox(ctx, tx, EventFollowRemoved, out, forUser, actor, now)
	})
	return out, err
}

// Relation reads both directions (two PK probes) unless a block hides them.
func (r *FollowRepo) Relation(ctx context.Context, me, other uuid.UUID) (follow.Relation, error) {
	var a, b *string
	err := r.db.Pool.QueryRow(ctx, `
		SELECT (SELECT state FROM identity.user_follows WHERE follower_id = $1 AND followee_id = $2),
		       (SELECT state FROM identity.user_follows WHERE follower_id = $2 AND followee_id = $1)
		 WHERE `+notBlocked("$1::uuid", "$2::uuid"), me, other).Scan(&a, &b)
	if errors.Is(err, pgx.ErrNoRows) {
		return follow.Relation{}, nil
	}
	if err != nil {
		return follow.Relation{}, fmt.Errorf("postgres: follow relation: %w", err)
	}
	var rel follow.Relation
	if a != nil {
		rel.Following = follow.State(*a)
	}
	if b != nil {
		rel.FollowedBy = follow.State(*b)
	}
	return rel, nil
}

// Stats reads the trigger-maintained counters (zero when no row yet).
func (r *FollowRepo) Stats(ctx context.Context, user uuid.UUID) (follow.Stats, error) {
	var s follow.Stats
	err := r.db.Pool.QueryRow(ctx, `
		SELECT COALESCE(max(followers_count), 0), COALESCE(max(following_count), 0)
		  FROM identity.user_follow_stats WHERE user_id = $1`, user).Scan(&s.Followers, &s.Following)
	if err != nil {
		return follow.Stats{}, fmt.Errorf("postgres: follow stats: %w", err)
	}
	return s, nil
}

// List pages one list on idx_user_follows_followee / _follower (user, state,
// updated_at DESC, other DESC): an index range of at most limit entries plus
// one block probe per row.
func (r *FollowRepo) List(ctx context.Context, me uuid.UUID, list ports.FollowList, cursor *ports.FollowCursor, limit int) ([]follow.Follow, error) {
	var mine, other, state string
	switch list {
	case ports.FollowListFollowers:
		mine, other, state = "followee_id", "follower_id", "ACCEPTED"
	case ports.FollowListRequests:
		mine, other, state = "followee_id", "follower_id", "PENDING"
	case ports.FollowListFollowing:
		mine, other, state = "follower_id", "followee_id", "ACCEPTED"
	case ports.FollowListSent:
		mine, other, state = "follower_id", "followee_id", "PENDING"
	default:
		return nil, fmt.Errorf("postgres: list follows: unknown list %q", list)
	}
	return r.page(ctx, mine, other, state, me, cursor, limit)
}

// FollowingPage pages the edges viewer follows (same index as List).
func (r *FollowRepo) FollowingPage(ctx context.Context, viewer uuid.UUID, cursor *ports.FollowCursor, limit int) ([]follow.Follow, error) {
	return r.page(ctx, "follower_id", "followee_id", "ACCEPTED", viewer, cursor, limit)
}

// page: mine/other are column names from the switch above, never user input.
func (r *FollowRepo) page(ctx context.Context, mine, other, state string, me uuid.UUID, cursor *ports.FollowCursor, limit int) ([]follow.Follow, error) {
	args := []any{me, state, limit}
	keyset := ""
	if cursor != nil {
		keyset = ` AND (f.updated_at, f.` + other + `) < ($4, $5)`
		args = append(args, cursor.UpdatedAt, cursor.OtherID)
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT `+followColsF+` FROM identity.user_follows f
		 WHERE f.`+mine+` = $1 AND f.state = $2`+keyset+`
		   AND `+notBlocked("f.follower_id", "f.followee_id")+`
		 ORDER BY f.updated_at DESC, f.`+other+` DESC
		 LIMIT $3`, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list follows: %w", err)
	}
	defer rows.Close()
	out := make([]follow.Follow, 0, limit)
	for rows.Next() {
		f, err := scanFollow(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan follow: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Following filters candidates to the ones viewer follows (one PK probe per
// candidate through unnest).
func (r *FollowRepo) Following(ctx context.Context, viewer uuid.UUID, candidates []uuid.UUID) ([]uuid.UUID, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT f.followee_id FROM unnest($2::uuid[]) c(id)
		  JOIN identity.user_follows f ON f.follower_id = $1 AND f.followee_id = c.id AND f.state = 'ACCEPTED'
		 WHERE `+notBlocked("f.follower_id", "f.followee_id"), viewer, candidates)
	if err != nil {
		return nil, fmt.Errorf("postgres: follows check: %w", err)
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

// CountPending counts follower's open requests, stopping at max.
func (r *FollowRepo) CountPending(ctx context.Context, follower uuid.UUID, max int) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM identity.user_follows
		WHERE follower_id = $1 AND state = 'PENDING' LIMIT $2) x`, follower, max).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: count pending follows: %w", err)
	}
	return n, nil
}

func insertFollowOutbox(ctx context.Context, tx pgx.Tx, eventType string, f follow.Follow, forUser, actor uuid.UUID, now time.Time) error {
	payload, err := json.Marshal(ports.FollowEventPayload{
		UserID: forUser, ActorUserID: actor, FollowerID: f.FollowerID, FolloweeID: f.FolloweeID,
		State: string(f.State), OccurredAt: now,
	})
	if err != nil {
		return fmt.Errorf("postgres: marshal follow outbox: %w", err)
	}
	var version *int64
	if eventType != EventFollowRemoved {
		v := f.Version
		version = &v
	}
	// The followee is the aggregate: its follower graph is what changed.
	if _, err := tx.Exec(ctx, `
		INSERT INTO identity.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		    event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		VALUES ($1, 'user_follows', $2, $3, $4, 1, $5, $5, $6, $5, $7)`,
		uuid.Must(uuid.NewV7()), f.FolloweeID, version, eventType, now, payload, traceOf(ctx)); err != nil {
		return fmt.Errorf("postgres: insert follow outbox: %w", err)
	}
	_, err = tx.Exec(ctx, `SELECT pg_notify('identity_outbox', '')`)
	return err
}
