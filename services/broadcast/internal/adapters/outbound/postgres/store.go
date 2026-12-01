// Package postgres is the broadcast schema (pgx): guarded state moves with
// the generation fence, outputs, roles, moderation and the outbox.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/events"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/broadcast/internal/domain/live"
	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"
)

// Event types written to the outbox.
const (
	EventStarted = "broadcast.started"
	EventEnded   = "broadcast.ended"
)

// Store implements ports.Store.
type Store struct{ Pool *pgxpool.Pool }

const cols = `b.id, b.host_user_id, b.origin_type, b.community_id, b.channel_id, b.title, b.topic_key, b.orientation,
	b.audience, b.discoverable, b.gifts_enabled, b.chat_mode, b.slow_mode_seconds, b.state, b.recording_policy, b.generation,
	b.stream_key, b.publish_secret_hash, b.stage_room, b.started_at, b.live_at, b.ended_at, b.end_reason, b.failure_code,
	b.peak_viewers, b.share_count, b.created_at, b.updated_at, b.version`

func scan(row pgx.Row) (live.Broadcast, error) {
	var b live.Broadcast
	err := row.Scan(&b.ID, &b.HostID, &b.Origin, &b.CommunityID, &b.ChannelID, &b.Title, &b.TopicKey, &b.Orientation,
		&b.Audience, &b.Discoverable, &b.GiftsEnabled, &b.ChatMode, &b.SlowModeSeconds, &b.State, &b.RecordingPolicy, &b.Generation,
		&b.StreamKey, &b.PublishSecretHash, &b.StageRoom, &b.StartedAt, &b.LiveAt, &b.EndedAt, &b.EndReason, &b.FailureCode,
		&b.PeakViewers, &b.ShareCount, &b.CreatedAt, &b.UpdatedAt, &b.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, ports.ErrNotFound
	}
	return b, err
}

func (s *Store) list(ctx context.Context, sql string, args ...any) ([]live.Broadcast, error) {
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []live.Broadcast{}
	for rows.Next() {
		b, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func outbox(ctx context.Context, tx pgx.Tx, b live.Broadcast, eventType string, now time.Time) error {
	raw, err := json.Marshal(map[string]any{
		"broadcast_id": b.ID, "host_user_id": b.HostID, "title": b.Title, "origin_type": b.Origin, "community_id": b.CommunityID,
		"channel_id": b.ChannelID, "audience": b.Audience, "discoverable": b.Discoverable, "state": b.State,
		"generation": b.Generation, "live_at": b.LiveAt, "ended_at": b.EndedAt, "end_reason": b.EndReason, "version": b.Version,
	})
	if err != nil {
		return err
	}
	// next_attempt_at on the database clock: the relay compares with now().
	_, err = tx.Exec(ctx, `INSERT INTO broadcast.outbox_events (event_id, aggregate_type, aggregate_id, aggregate_version,
		event_type, occurred_at, created_at, payload, next_attempt_at, trace_parent) VALUES ($1, 'broadcasts', $2, $3, $4, $5, $5, $6, now(), NULLIF($7, ''))`,
		uuid.Must(uuid.NewV7()), b.ID, b.Version, eventType, now, raw, events.TraceParent(ctx))
	return err
}

// Create inserts a DRAFT and its HOST role.
func (s *Store) Create(ctx context.Context, b live.Broadcast) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO broadcast.broadcasts (id, host_user_id, origin_type, community_id, channel_id,
			title, topic_key, orientation, audience, discoverable, gifts_enabled, chat_mode, slow_mode_seconds, state,
			recording_policy, generation, stream_key, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'DRAFT','OFF',0,$14,$15,$15)`,
			b.ID, b.HostID, b.Origin, b.CommunityID, b.ChannelID, b.Title, b.TopicKey, b.Orientation, b.Audience,
			b.Discoverable, b.GiftsEnabled, b.ChatMode, b.SlowModeSeconds, b.StreamKey, b.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO broadcast.broadcast_roles (broadcast_id, user_id, role, state, granted_by, created_at, updated_at)
			VALUES ($1, $2, 'HOST', 'ACTIVE', $2, $3, $3)`, b.ID, b.HostID, b.CreatedAt)
		return err
	})
}

// Get: PK.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (live.Broadcast, error) {
	return scan(s.Pool.QueryRow(ctx, `SELECT `+cols+` FROM broadcast.broadcasts b WHERE b.id = $1`, id))
}

// GetByStreamKey: uq_broadcasts_stream_key.
func (s *Store) GetByStreamKey(ctx context.Context, key string) (live.Broadcast, error) {
	return scan(s.Pool.QueryRow(ctx, `SELECT `+cols+` FROM broadcast.broadcasts b WHERE b.stream_key = $1`, key))
}

// StartGeneration: DRAFT → STARTING (optimistic version); the partial unique
// index refuses a second active broadcast of the same host.
func (s *Store) StartGeneration(ctx context.Context, id uuid.UUID, version int64, streamKey string, secretHash []byte, room string, maxActive int, now time.Time) (live.Broadcast, error) {
	var b live.Broadcast
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		if maxActive > 0 {
			// Starts are serialized for the count (encoders are the scarce
			// resource); the lock lives until this transaction ends.
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('broadcast.start'))`); err != nil {
				return err
			}
			var active int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM broadcast.broadcasts WHERE state IN ('STARTING', 'LIVE', 'RECONNECTING')`).Scan(&active); err != nil {
				return err
			}
			if active >= maxActive {
				return ports.ErrCapacity
			}
		}
		b, err = scan(tx.QueryRow(ctx, `UPDATE broadcast.broadcasts b SET state = 'STARTING', generation = generation + 1,
			stream_key = $3, publish_secret_hash = $4, stage_room = $5, started_at = $6, failure_code = NULL,
			updated_at = $6, version = version + 1, start_trace_parent = NULLIF($7, '')
			WHERE b.id = $1 AND b.version = $2 AND b.state = 'DRAFT' RETURNING `+cols, id, version, streamKey, secretHash, room, now,
			events.TraceParent(ctx)))
		if errors.Is(err, ports.ErrNotFound) {
			return ports.ErrConflict
		}
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "uq_broadcasts_host_active" {
			return ports.ErrHostBusy
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO broadcast.broadcast_outputs (id, broadcast_id, generation, provider, profile_key, state,
			created_at, updated_at) VALUES ($1, $2, $3, 'LIVEKIT_EGRESS', 'COMPOSITE_720P', 'REQUESTED', $4, $4)`,
			uuid.Must(uuid.NewV7()), id, b.Generation, now)
		return err
	})
	return b, err
}

// SetEgress records the composite of one generation.
func (s *Store) SetEgress(ctx context.Context, id uuid.UUID, generation int, egressID, state string, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE broadcast.broadcast_outputs SET provider_ref = COALESCE(NULLIF($3, ''), provider_ref),
		state = $4, first_ready_at = CASE WHEN $4 = 'ACTIVE' AND first_ready_at IS NULL THEN $5 ELSE first_ready_at END,
		updated_at = $5, version = version + 1
		WHERE broadcast_id = $1 AND generation = $2 AND provider = 'LIVEKIT_EGRESS'`, id, generation, egressID, state, now)
	return err
}

// EgressOf: uq_broadcast_outputs prefix.
func (s *Store) EgressOf(ctx context.Context, id uuid.UUID, generation int) (string, error) {
	var ref *string
	err := s.Pool.QueryRow(ctx, `SELECT provider_ref FROM broadcast.broadcast_outputs
		WHERE broadcast_id = $1 AND generation = $2 AND provider = 'LIVEKIT_EGRESS'`, id, generation).Scan(&ref)
	if errors.Is(err, pgx.ErrNoRows) || ref == nil {
		return "", nil
	}
	return *ref, err
}

// MarkLive is fenced by generation: an old encoder's late success never
// flips a newer generation.
func (s *Store) MarkLive(ctx context.Context, id uuid.UUID, generation int, now time.Time) (live.Broadcast, bool, error) {
	var b live.Broadcast
	moved := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		b, err = scan(tx.QueryRow(ctx, `UPDATE broadcast.broadcasts b SET state = 'LIVE',
			live_at = COALESCE(live_at, $3), updated_at = $3, version = version + 1
			WHERE b.id = $1 AND b.generation = $2 AND b.state IN ('STARTING', 'RECONNECTING') RETURNING `+cols, id, generation, now))
		if errors.Is(err, ports.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		moved = true
		if _, err := tx.Exec(ctx, `UPDATE broadcast.broadcast_outputs SET state = 'ACTIVE', first_ready_at = COALESCE(first_ready_at, $3),
			updated_at = $3 WHERE broadcast_id = $1 AND generation = $2`, id, generation, now); err != nil {
			return err
		}
		// The watcher runs in the background: when the caller has no trace,
		// broadcast.started continues the host's start request instead.
		var startTrace *string
		if err := tx.QueryRow(ctx, `SELECT start_trace_parent FROM broadcast.broadcasts WHERE id = $1`, id).Scan(&startTrace); err != nil {
			return err
		}
		ectx := ctx
		if events.TraceParent(ctx) == "" && startTrace != nil {
			ectx = events.FromTraceParent(ctx, *startTrace)
		}
		return outbox(ectx, tx, b, EventStarted, now)
	})
	if err == nil && !moved {
		b, err = s.Get(ctx, id)
	}
	return b, moved, err
}

// Finish ends a non-terminal broadcast once.
func (s *Store) Finish(ctx context.Context, id uuid.UUID, to, reason string, now time.Time) (live.Broadcast, bool, error) {
	var b live.Broadcast
	moved := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		b, err = scan(tx.QueryRow(ctx, `UPDATE broadcast.broadcasts b SET state = $2, ended_at = $4, end_reason = $3,
			failure_code = CASE WHEN $2 = 'FAILED' THEN $3 ELSE failure_code END, updated_at = $4, version = version + 1
			WHERE b.id = $1 AND b.state NOT IN ('ENDED', 'FAILED', 'CANCELLED') RETURNING `+cols, id, to, reason, now))
		if errors.Is(err, ports.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		moved = true
		if _, err := tx.Exec(ctx, `UPDATE broadcast.broadcast_outputs SET state = 'STOPPED', updated_at = $2
			WHERE broadcast_id = $1 AND state IN ('REQUESTED', 'STARTING', 'ACTIVE', 'STOPPING')`, id, now); err != nil {
			return err
		}
		return outbox(ctx, tx, b, EventEnded, now)
	})
	if err == nil && !moved {
		b, err = s.Get(ctx, id)
	}
	return b, moved, err
}

// Running: idx_broadcasts_transitional + idx_broadcasts_live_all.
func (s *Store) Running(ctx context.Context, limit int) ([]live.Broadcast, error) {
	return s.list(ctx, `SELECT `+cols+` FROM broadcast.broadcasts b
		WHERE b.state IN ('STARTING', 'LIVE', 'RECONNECTING') ORDER BY b.updated_at, b.id LIMIT $1`, limit)
}

// ListLive: idx_broadcasts_live_discoverable / idx_broadcasts_live_community.
func (s *Store) ListLive(ctx context.Context, community *uuid.UUID, discoverableOnly bool, limit int) ([]live.Broadcast, error) {
	if community != nil {
		return s.list(ctx, `SELECT `+cols+` FROM broadcast.broadcasts b
			WHERE b.community_id = $1 AND b.state IN ('LIVE', 'RECONNECTING') ORDER BY b.live_at DESC, b.id DESC LIMIT $2`, *community, limit)
	}
	if discoverableOnly {
		return s.list(ctx, `SELECT `+cols+` FROM broadcast.broadcasts b
			WHERE b.state IN ('LIVE', 'RECONNECTING') AND b.discoverable ORDER BY b.live_at DESC, b.id DESC LIMIT $1`, limit)
	}
	return s.list(ctx, `SELECT `+cols+` FROM broadcast.broadcasts b
		WHERE b.state IN ('LIVE', 'RECONNECTING') ORDER BY b.live_at DESC, b.id DESC LIMIT $1`, limit)
}

// ListHost: idx_broadcasts_host.
func (s *Store) ListHost(ctx context.Context, host uuid.UUID, limit int) ([]live.Broadcast, error) {
	return s.list(ctx, `SELECT `+cols+` FROM broadcast.broadcasts b
		WHERE b.host_user_id = $1 ORDER BY b.created_at DESC, b.id DESC LIMIT $2`, host, limit)
}

// Roles: PK prefix.
func (s *Store) Roles(ctx context.Context, id uuid.UUID) ([]ports.Role, error) {
	rows, err := s.Pool.Query(ctx, `SELECT user_id, role, state, granted_by, created_at FROM broadcast.broadcast_roles
		WHERE broadcast_id = $1 ORDER BY created_at, user_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Role{}
	for rows.Next() {
		var r ports.Role
		if err := rows.Scan(&r.UserID, &r.Role, &r.State, &r.GrantedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetRole upserts one role row.
func (s *Store) SetRole(ctx context.Context, id, user uuid.UUID, role, state string, by uuid.UUID, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO broadcast.broadcast_roles (broadcast_id, user_id, role, state, granted_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6) ON CONFLICT (broadcast_id, user_id, role) DO UPDATE
		SET state = EXCLUDED.state, granted_by = EXCLUDED.granted_by, updated_at = EXCLUDED.updated_at, version = broadcast_roles.version + 1`,
		id, user, role, state, by, now)
	return err
}

func (s *Store) setting(ctx context.Context, id, actor uuid.UUID, set string, arg any, action string, now time.Time) (live.Broadcast, error) {
	var b live.Broadcast
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		b, err = scan(tx.QueryRow(ctx, `UPDATE broadcast.broadcasts b SET `+set+`, updated_at = $3, version = version + 1
			WHERE b.id = $1 RETURNING `+cols, id, arg, now))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO broadcast.broadcast_moderation_actions (id, broadcast_id, actor_user_id, action, created_at)
			VALUES ($1, $2, $3, $4, $5)`, uuid.Must(uuid.NewV7()), id, actor, action, now)
		return err
	})
	return b, err
}

// SetGifts toggles gifts (audited).
func (s *Store) SetGifts(ctx context.Context, id, actor uuid.UUID, on bool, now time.Time) (live.Broadcast, error) {
	action := "DISABLE_GIFTS"
	if on {
		action = "ENABLE_GIFTS"
	}
	return s.setting(ctx, id, actor, "gifts_enabled = $2", on, action, now)
}

// SetSlowMode sets chat slow mode (audited).
func (s *Store) SetSlowMode(ctx context.Context, id, actor uuid.UUID, seconds int, now time.Time) (live.Broadcast, error) {
	return s.setting(ctx, id, actor, "slow_mode_seconds = $2", seconds, "SLOW_MODE", now)
}

// Moderate records a chat action.
func (s *Store) Moderate(ctx context.Context, id, actor, target uuid.UUID, action string, until *time.Time, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO broadcast.broadcast_moderation_actions (id, broadcast_id, actor_user_id, target_user_id,
		action, expires_at, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`, uuid.Must(uuid.NewV7()), id, actor, target, action, until, now)
	if err != nil {
		return fmt.Errorf("postgres: moderate: %w", err)
	}
	return nil
}

// ChatBanned: the latest ban / unban / timeout of user decides
// (idx_broadcast_moderation_bans).
func (s *Store) ChatBanned(ctx context.Context, id, user uuid.UUID, now time.Time) (bool, error) {
	var action string
	var until *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT action, expires_at FROM broadcast.broadcast_moderation_actions
		WHERE broadcast_id = $1 AND target_user_id = $2 AND action IN ('BAN_CHAT', 'UNBAN_CHAT', 'TIMEOUT_CHAT')
		ORDER BY created_at DESC, id DESC LIMIT 1`, id, user).Scan(&action, &until)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch action {
	case "BAN_CHAT":
		return true, nil
	case "TIMEOUT_CHAT":
		return until != nil && until.After(now), nil
	}
	return false, nil
}

// WatchBans lists the viewers currently removed from a broadcast: for each
// target the latest BAN_WATCH / UNBAN_WATCH decides (idx_broadcast_moderation_watch).
func (s *Store) WatchBans(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT target_user_id FROM (
		    SELECT DISTINCT ON (target_user_id) target_user_id, action
		    FROM broadcast.broadcast_moderation_actions
		    WHERE broadcast_id = $1 AND action IN ('BAN_WATCH', 'UNBAN_WATCH') AND target_user_id IS NOT NULL
		    ORDER BY target_user_id, created_at DESC, id DESC) last
		WHERE action = 'BAN_WATCH'`, id)
	if err != nil {
		return nil, fmt.Errorf("postgres: watch bans: %w", err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var u uuid.UUID
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// BumpPeak keeps the highest approximate viewer count.
func (s *Store) BumpPeak(ctx context.Context, id uuid.UUID, viewers int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE broadcast.broadcasts SET peak_viewers = $2 WHERE id = $1 AND peak_viewers < $2`, id, viewers)
	return err
}

// RecordShare counts one share of a broadcast (per sharer and channel) and
// returns the new total. Rate limiting is the caller's job.
func (s *Store) RecordShare(ctx context.Context, id, user uuid.UUID, channel string, now time.Time) (int64, error) {
	var total int64
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO broadcast.broadcast_shares (broadcast_id, user_id, channel, first_at, last_at)
			VALUES ($1, $2, $3, $4, $4)
			ON CONFLICT (broadcast_id, user_id, channel) DO UPDATE SET times = broadcast.broadcast_shares.times + 1, last_at = $4`,
			id, user, channel, now); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `UPDATE broadcast.broadcasts SET share_count = share_count + 1 WHERE id = $1 RETURNING share_count`, id).Scan(&total)
	})
	return total, err
}

// Restrictions: the latest chat and watch action of each target in one
// broadcast (DISTINCT ON over the broadcast's moderation rows; the partial
// *_latest indexes keep per-viewer lookups fast, and a host's panel reads one
// broadcast at a time), kept when it still restricts.
func (s *Store) Restrictions(ctx context.Context, id uuid.UUID, now time.Time) ([]ports.Restriction, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT ON (target_user_id, kind) target_user_id, kind, action, expires_at, actor_user_id, created_at
		FROM (SELECT target_user_id, action, expires_at, actor_user_id, created_at, id,
		             CASE WHEN action IN ('BAN_WATCH', 'UNBAN_WATCH') THEN 'WATCH' ELSE 'CHAT' END AS kind
		        FROM broadcast.broadcast_moderation_actions
		       WHERE broadcast_id = $1 AND target_user_id IS NOT NULL
		         AND action IN ('BAN_CHAT', 'UNBAN_CHAT', 'TIMEOUT_CHAT', 'BAN_WATCH', 'UNBAN_WATCH')) t
		ORDER BY target_user_id, kind, created_at DESC, id DESC`, id)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ports.Restriction, error) {
		var x ports.Restriction
		err := r.Scan(&x.UserID, &x.Kind, &x.Action, &x.Until, &x.By, &x.At)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	out := make([]ports.Restriction, 0, len(all))
	for _, x := range all {
		switch {
		case x.Action == "BAN_CHAT" || x.Action == "BAN_WATCH":
		case x.Action == "TIMEOUT_CHAT" && x.Until != nil && x.Until.After(now):
		default:
			continue
		}
		out = append(out, x)
	}
	return out, nil
}
