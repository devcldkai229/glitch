package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/friendship"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// FriendshipRepo persists identity.friendships (00009) with pgx: every write
// locks the pair row (uq_friendships_pair) and commits its outbox event in the
// same transaction.
type FriendshipRepo struct {
	db *DB
}

// NewFriendshipRepo constructs a FriendshipRepo.
func NewFriendshipRepo(db *DB) *FriendshipRepo { return &FriendshipRepo{db: db} }

const friendshipCols = `id, user_low_id, user_high_id, requester_user_id, status,
	requested_at, accepted_at, created_at, updated_at, version`

// Friend event types. requested/accepted are durable (Notification);
// removed is realtime-only (the other side's open UI refreshes).
const (
	EventFriendRequested = "identity.friend.requested"
	EventFriendAccepted  = "identity.friend.accepted"
	EventFriendRemoved   = "identity.friend.removed"
)

func scanFriendship(row pgx.Row) (friendship.Friendship, error) {
	var f friendship.Friendship
	var status string
	err := row.Scan(&f.ID, &f.UserLowID, &f.UserHighID, &f.RequesterUserID, &status,
		&f.RequestedAt, &f.AcceptedAt, &f.CreatedAt, &f.UpdatedAt, &f.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return friendship.Friendship{}, ports.ErrFriendshipNotFound
	}
	if err != nil {
		return friendship.Friendship{}, err
	}
	f.Status = friendship.Status(status)
	return f, nil
}

// Get loads the pair by uq_friendships_pair.
func (r *FriendshipRepo) Get(ctx context.Context, a, b uuid.UUID) (friendship.Friendship, error) {
	low, high := friendship.Pair(a, b)
	f, err := scanFriendship(r.db.Pool.QueryRow(ctx,
		`SELECT `+friendshipCols+` FROM identity.friendships WHERE user_low_id = $1 AND user_high_id = $2`, low, high))
	if err != nil && !errors.Is(err, ports.ErrFriendshipNotFound) {
		return f, fmt.Errorf("postgres: get friendship: %w", err)
	}
	return f, err
}

// AreFriends probes uq_friendships_pair for an ACCEPTED row.
func (r *FriendshipRepo) AreFriends(ctx context.Context, a, b uuid.UUID) (bool, error) {
	low, high := friendship.Pair(a, b)
	var ok bool
	err := r.db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM identity.friendships
		WHERE user_low_id = $1 AND user_high_id = $2 AND status = 'ACCEPTED')`, low, high).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("postgres: are friends: %w", err)
	}
	return ok, nil
}

func (r *FriendshipRepo) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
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

func lockPair(ctx context.Context, tx pgx.Tx, low, high uuid.UUID) (friendship.Friendship, error) {
	return scanFriendship(tx.QueryRow(ctx,
		`SELECT `+friendshipCols+` FROM identity.friendships
		  WHERE user_low_id = $1 AND user_high_id = $2 FOR UPDATE`, low, high))
}

const acceptSQL = `
	UPDATE identity.friendships
	   SET status = 'ACCEPTED', accepted_at = $2, updated_at = $2, version = version + 1
	 WHERE id = $1 AND status = 'PENDING'
	RETURNING ` + friendshipCols

// Request inserts a PENDING row, or accepts when target already asked actor.
func (r *FriendshipRepo) Request(ctx context.Context, actor, target uuid.UUID, now time.Time) (friendship.Friendship, friendship.Outcome, error) {
	low, high := friendship.Pair(actor, target)
	var out friendship.Friendship
	var outcome friendship.Outcome
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		existing, err := lockPair(ctx, tx, low, high)
		if errors.Is(err, ports.ErrFriendshipNotFound) {
			// ON CONFLICT DO NOTHING: a concurrent insert of the same pair wins and
			// this call re-reads it under lock below.
			out, err = scanFriendship(tx.QueryRow(ctx, `
				INSERT INTO identity.friendships (id, user_low_id, user_high_id, requester_user_id, status,
				    requested_at, created_at, updated_at)
				VALUES ($1, $2, $3, $4, 'PENDING', $5, $5, $5)
				ON CONFLICT (user_low_id, user_high_id) DO NOTHING
				RETURNING `+friendshipCols, uuid.Must(uuid.NewV7()), low, high, actor, now))
			if err == nil {
				outcome = friendship.OutcomeRequested
				return insertFriendOutbox(ctx, tx, EventFriendRequested, out, target, actor, now)
			}
			if !errors.Is(err, ports.ErrFriendshipNotFound) {
				return fmt.Errorf("postgres: insert friendship: %w", err)
			}
			existing, err = lockPair(ctx, tx, low, high)
		}
		if err != nil {
			return fmt.Errorf("postgres: lock friendship: %w", err)
		}
		switch {
		case existing.Status == friendship.StatusAccepted:
			out, outcome = existing, friendship.OutcomeAlreadyFriends
			return nil
		case existing.RequesterUserID == actor:
			out, outcome = existing, friendship.OutcomeAlreadyPending
			return nil
		}
		// Mutual request: target asked first, so this is an accept.
		out, err = scanFriendship(tx.QueryRow(ctx, acceptSQL, existing.ID, now))
		if err != nil {
			return fmt.Errorf("postgres: accept friendship: %w", err)
		}
		outcome = friendship.OutcomeAccepted
		return insertFriendOutbox(ctx, tx, EventFriendAccepted, out, target, actor, now)
	})
	return out, outcome, err
}

// Accept accepts other's PENDING request to actor.
func (r *FriendshipRepo) Accept(ctx context.Context, actor, other uuid.UUID, now time.Time) (friendship.Friendship, error) {
	low, high := friendship.Pair(actor, other)
	var out friendship.Friendship
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		existing, err := lockPair(ctx, tx, low, high)
		if err != nil {
			return err
		}
		if existing.Status == friendship.StatusAccepted {
			out = existing // idempotent; no second event
			return nil
		}
		if existing.RequesterUserID != other {
			return ports.ErrFriendshipNotFound // actor cannot accept their own request
		}
		if out, err = scanFriendship(tx.QueryRow(ctx, acceptSQL, existing.ID, now)); err != nil {
			return fmt.Errorf("postgres: accept friendship: %w", err)
		}
		return insertFriendOutbox(ctx, tx, EventFriendAccepted, out, other, actor, now)
	})
	return out, err
}

// Remove deletes the pair whatever its state (decline, cancel, unfriend).
func (r *FriendshipRepo) Remove(ctx context.Context, actor, other uuid.UUID, now time.Time) (friendship.Friendship, error) {
	low, high := friendship.Pair(actor, other)
	var out friendship.Friendship
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanFriendship(tx.QueryRow(ctx,
			`DELETE FROM identity.friendships WHERE user_low_id = $1 AND user_high_id = $2
			 RETURNING `+friendshipCols, low, high))
		if err != nil {
			return err
		}
		return insertFriendOutbox(ctx, tx, EventFriendRemoved, out, other, actor, now)
	})
	return out, err
}

// List pages one side's rows. Each branch of the UNION ALL is an index range
// on idx_friendships_low_status / idx_friendships_high_status (user, status,
// updated_at DESC, id DESC) with its own LIMIT, so a page reads at most
// 2×limit index entries however many friends the user has.
func (r *FriendshipRepo) List(ctx context.Context, actor uuid.UUID, filter ports.FriendFilter, cursor *ports.FriendCursor, limit int) ([]friendship.Friendship, error) {
	status, direction := "ACCEPTED", ""
	switch filter {
	case ports.FriendsAccepted:
	case ports.FriendsIncoming:
		status, direction = "PENDING", " AND requester_user_id <> $1"
	case ports.FriendsOutgoing:
		status, direction = "PENDING", " AND requester_user_id = $1"
	default:
		return nil, fmt.Errorf("postgres: list friendships: unknown filter %q", filter)
	}
	args := []any{actor, status, limit}
	keyset := ""
	if cursor != nil {
		keyset = " AND (updated_at, id) < ($4, $5)"
		args = append(args, cursor.UpdatedAt, cursor.ID)
	}
	branch := func(side string) string {
		return `(SELECT ` + friendshipCols + ` FROM identity.friendships
		          WHERE ` + side + ` = $1 AND status = $2` + direction + keyset + `
		          ORDER BY updated_at DESC, id DESC LIMIT $3)`
	}
	rows, err := r.db.Pool.Query(ctx, branch("user_low_id")+` UNION ALL `+branch("user_high_id")+`
		ORDER BY updated_at DESC, id DESC LIMIT $3`, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list friendships: %w", err)
	}
	defer rows.Close()
	out := make([]friendship.Friendship, 0, limit)
	for rows.Next() {
		f, err := scanFriendship(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan friendship: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// CountPending counts at most max PENDING rows in one direction (same indexes).
func (r *FriendshipRepo) CountPending(ctx context.Context, actor uuid.UUID, incoming bool, max int) (int, error) {
	dir := "requester_user_id = $1"
	if incoming {
		dir = "requester_user_id <> $1"
	}
	var n int
	err := r.db.Pool.QueryRow(ctx, `
		SELECT count(*) FROM (
		  (SELECT 1 FROM identity.friendships WHERE user_low_id = $1 AND status = 'PENDING' AND `+dir+` LIMIT $2)
		  UNION ALL
		  (SELECT 1 FROM identity.friendships WHERE user_high_id = $1 AND status = 'PENDING' AND `+dir+` LIMIT $2)
		) x`, actor, max).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: count pending friendships: %w", err)
	}
	if n > max {
		n = max
	}
	return n, nil
}

// DMFacts reads the DM rule inputs in one round trip; every probe is a PK or
// UNIQUE lookup (user_profiles PK, uq user_preferences.user_id,
// uq_user_blocks (blocker, blocked), uq_friendships_pair).
func (r *FriendshipRepo) DMFacts(ctx context.Context, sender, recipient uuid.UUID) (friendship.DMFacts, error) {
	low, high := friendship.Pair(sender, recipient)
	var f friendship.DMFacts
	err := r.db.Pool.QueryRow(ctx, `
		SELECT
		  COALESCE((SELECT status = 'ACTIVE' AND deleted_at IS NULL FROM identity.user_profiles WHERE id = $1), false),
		  COALESCE((SELECT status = 'ACTIVE' AND deleted_at IS NULL FROM identity.user_profiles WHERE id = $2), false),
		  COALESCE((SELECT allow_dm FROM identity.user_preferences WHERE user_id = $2), true),
		  EXISTS (SELECT 1 FROM identity.user_blocks WHERE blocker_user_id = $1 AND blocked_user_id = $2
		           AND (expires_at IS NULL OR expires_at > now())),
		  EXISTS (SELECT 1 FROM identity.user_blocks WHERE blocker_user_id = $2 AND blocked_user_id = $1
		           AND (expires_at IS NULL OR expires_at > now())),
		  EXISTS (SELECT 1 FROM identity.friendships WHERE user_low_id = $3 AND user_high_id = $4
		           AND status = 'ACCEPTED')`,
		sender, recipient, low, high).
		Scan(&f.SenderActive, &f.RecipientActive, &f.RecipientAllow, &f.SenderBlocks, &f.RecipientBlocks, &f.Friends)
	if err != nil {
		return friendship.DMFacts{}, fmt.Errorf("postgres: dm facts: %w", err)
	}
	return f, nil
}

func insertFriendOutbox(ctx context.Context, tx pgx.Tx, eventType string, f friendship.Friendship, forUser, actor uuid.UUID, now time.Time) error {
	payload, err := json.Marshal(ports.FriendEventPayload{
		UserID: forUser, ActorUserID: actor, FriendshipID: f.ID, Status: string(f.Status), OccurredAt: now,
	})
	if err != nil {
		return fmt.Errorf("postgres: marshal friend outbox: %w", err)
	}
	var version *int64
	if eventType != EventFriendRemoved {
		v := f.Version
		version = &v
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO identity.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		    event_type, schema_version, occurred_at, created_at, payload, next_attempt_at, traceparent)
		VALUES ($1, 'friendships', $2, $3, $4, 1, $5, $5, $6, $5, $7)`,
		uuid.Must(uuid.NewV7()), f.ID, version, eventType, now, payload, traceOf(ctx)); err != nil {
		return fmt.Errorf("postgres: insert friend outbox: %w", err)
	}
	_, err = tx.Exec(ctx, `SELECT pg_notify('identity_outbox', '')`)
	return err
}
