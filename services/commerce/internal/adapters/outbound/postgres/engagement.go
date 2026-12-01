package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// SetGoal: one transaction ends the active goal (uq_live_goals_active) and
// starts the new one, with live.goal_changed in the outbox.
func (s *Store) SetGoal(ctx context.Context, g ports.Goal, now time.Time) (ports.Goal, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return g, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE commerce.live_goals SET state = 'ENDED', ended_at = $2, updated_at = $2, version = version + 1
		WHERE broadcast_id = $1 AND state = 'ACTIVE'`, g.BroadcastID, now); err != nil {
		return g, err
	}
	g.StartedAt = now
	if _, err := tx.Exec(ctx, `INSERT INTO commerce.live_goals (id, broadcast_id, host_id, title, target_coins, started_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6, $6)`, g.ID, g.BroadcastID, g.HostID, g.Title, g.Target, now); err != nil {
		return g, err
	}
	if err := outbox(ctx, tx, "live_goal", g.ID, "live.goal_changed", now, map[string]any{"broadcast_id": g.BroadcastID, "goal_id": g.ID}); err != nil {
		return g, err
	}
	return g, tx.Commit(ctx)
}

// EndGoal: guarded update of the active row.
func (s *Store) EndGoal(ctx context.Context, broadcast uuid.UUID, now time.Time) (bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id uuid.UUID
	err = tx.QueryRow(ctx, `UPDATE commerce.live_goals SET state = 'ENDED', ended_at = $2, updated_at = $2, version = version + 1
		WHERE broadcast_id = $1 AND state = 'ACTIVE' RETURNING id`, broadcast, now).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := outbox(ctx, tx, "live_goal", id, "live.goal_changed", now, map[string]any{"broadcast_id": broadcast, "goal_id": id}); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// ActiveGoal: uq_live_goals_active, then idx_gift_sends_broadcast for the progress.
func (s *Store) ActiveGoal(ctx context.Context, broadcast uuid.UUID) (ports.Goal, error) {
	var g ports.Goal
	err := s.Pool.QueryRow(ctx, `SELECT g.id, g.broadcast_id, g.host_id, g.title, g.target_coins, g.started_at,
			COALESCE((SELECT sum(s.total_units) FROM commerce.gift_sends s
			           WHERE s.broadcast_id = g.broadcast_id AND s.state = 'COMMITTED' AND s.created_at >= g.started_at), 0)
		FROM commerce.live_goals g WHERE g.broadcast_id = $1 AND g.state = 'ACTIVE'`, broadcast).
		Scan(&g.ID, &g.BroadcastID, &g.HostID, &g.Title, &g.Target, &g.StartedAt, &g.Progress)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, ports.ErrNotFound
	}
	return g, err
}

// Supporters: idx_gift_sends_broadcast (one broadcast's sends), grouped by sender.
func (s *Store) Supporters(ctx context.Context, broadcast uuid.UUID, limit int) ([]ports.Supporter, error) {
	rows, err := s.Pool.Query(ctx, `SELECT sender_id, sum(total_units), sum(quantity) FROM commerce.gift_sends
		WHERE broadcast_id = $1 AND state = 'COMMITTED' GROUP BY sender_id ORDER BY 2 DESC, 1 LIMIT $2`, broadcast, limit)
	if err != nil {
		return nil, err
	}
	return collectSupporters(rows)
}

// Leaderboard: idx_gift_sends_committed_created (index-only scan of the window).
func (s *Store) Leaderboard(ctx context.Context, side string, from, to time.Time, limit int) ([]ports.Supporter, error) {
	col := "recipient_id"
	if side == "SENT" {
		col = "sender_id"
	}
	// col is one of two constants, never input.
	rows, err := s.Pool.Query(ctx, `SELECT `+col+`, sum(total_units), sum(quantity) FROM commerce.gift_sends
		WHERE state = 'COMMITTED' AND created_at >= $1 AND created_at < $2 GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT $3`, from, to, limit)
	if err != nil {
		return nil, err
	}
	return collectSupporters(rows)
}

func collectSupporters(rows pgx.Rows) ([]ports.Supporter, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.Supporter, error) {
		var x ports.Supporter
		err := r.Scan(&x.UserID, &x.Coins, &x.Gifts)
		return x, err
	})
}
