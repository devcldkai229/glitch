// Package postgres is the media schema (GL-ADR-032). Every multi-row change
// is one transaction; lock order is always user lease → session, so two joins
// never deadlock, and no transaction is held across a LiveKit call.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"github.com/devcldkai229/glitch/services/media/internal/domain/voice"
	"github.com/devcldkai229/glitch/services/media/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store implements ports.Store.
type Store struct {
	Pool *pgxpool.Pool
}

// Open connects with a bounded pool.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if cfg.MaxConns < 10 {
		cfg.MaxConns = 20
	}
	cfg.MaxConnLifetime = 30 * time.Minute
	return pgwatch.OpenAPI(ctx, cfg)
}

const participantCols = `p.id, p.session_id, s.context_id, s.provider_room_name, p.user_id, p.lease_fence,
	p.provider_identity, p.state, p.can_speak, p.self_mute, p.self_deaf, p.server_mute, p.server_deaf,
	EXISTS (SELECT 1 FROM media.media_publish_slots ps WHERE ps.participant_id = p.id AND ps.source = 'CAMERA'),
	EXISTS (SELECT 1 FROM media.media_publish_slots ps WHERE ps.participant_id = p.id AND ps.source = 'SCREEN'),
	COALESCE(s.active_since, s.opened_at), p.joined_at, p.created_at, s.context_type`

const participantFrom = ` FROM media.media_participants p JOIN media.media_sessions s ON s.id = p.session_id`

func scanParticipant(row pgx.Row) (ports.Participant, error) {
	var p ports.Participant
	err := row.Scan(&p.ID, &p.SessionID, &p.ChannelID, &p.RoomName, &p.UserID, &p.Fence, &p.Identity, &p.State,
		&p.CanSpeak, &p.SelfMute, &p.SelfDeaf, &p.ServerMute, &p.ServerDeaf, &p.Camera, &p.Screen, &p.RoomActiveSince,
		&p.JoinedAt, &p.CreatedAt, &p.ContextType)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.Participant{}, ports.ErrNotFound
	}
	return p, err
}

const sessionCols = `id, context_id, COALESCE(community_id, '00000000-0000-0000-0000-000000000000'::uuid), generation,
	provider_room_name, state, user_limit, COALESCE(active_since, opened_at)`

func scanSession(row pgx.Row) (ports.Session, error) {
	var s ports.Session
	err := row.Scan(&s.ID, &s.ChannelID, &s.CommunityID, &s.Generation, &s.RoomName, &s.State, &s.UserLimit, &s.ActiveSince)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.Session{}, ports.ErrNotFound
	}
	return s, err
}

func (st *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := st.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// lockLease returns the user's lease row under FOR UPDATE (created on first use).
func lockLease(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (fence int64, active *uuid.UUID, err error) {
	if _, err = tx.Exec(ctx, `INSERT INTO media.media_user_leases (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return 0, nil, fmt.Errorf("postgres: lease upsert: %w", err)
	}
	err = tx.QueryRow(ctx, `SELECT fence, active_participant_id FROM media.media_user_leases WHERE user_id = $1 FOR UPDATE`, userID).
		Scan(&fence, &active)
	return fence, active, err
}

// endParticipant moves an active participant to a terminal state and stamps
// the room as empty when it was the last one. The caller holds the lease lock.
func endParticipant(ctx context.Context, tx pgx.Tx, id uuid.UUID, state, reason string, now time.Time) (*ports.Participant, error) {
	// An ended admission publishes nothing: its video slots go first, so the
	// returned row (and its roster event) already shows camera/screen off.
	if _, err := tx.Exec(ctx, `DELETE FROM media.media_publish_slots WHERE participant_id = $1`, id); err != nil {
		return nil, fmt.Errorf("postgres: drop slots: %w", err)
	}
	p, err := scanParticipant(tx.QueryRow(ctx, `
		WITH u AS (
		    UPDATE media.media_participants
		       SET state = $2, left_at = $4, leave_reason = $3, updated_at = $4, version = version + 1
		     WHERE id = $1 AND state IN ('CONNECTING', 'CONNECTED')
		    RETURNING *)
		SELECT `+participantCols+` FROM u p JOIN media.media_sessions s ON s.id = p.session_id`, id, state, reason, now))
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil // already ended: idempotent
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: end participant: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE media.media_sessions SET last_empty_at = $2, updated_at = $2
		 WHERE id = $1 AND state = 'OPEN' AND NOT EXISTS (
		       SELECT 1 FROM media.media_participants
		        WHERE session_id = $1 AND state IN ('CONNECTING', 'CONNECTED'))`, p.SessionID, now); err != nil {
		return nil, fmt.Errorf("postgres: mark empty: %w", err)
	}
	return &p, nil
}

// Join admits the user to the channel's open room in one transaction:
// lease lock (fence+1) → revoke the previous admission → open-or-create the
// session → seat check under the session lock → insert the participant.
func (st *Store) Join(ctx context.Context, in ports.JoinInput) (ports.JoinResult, error) {
	var out ports.JoinResult
	ctxType := in.ContextType
	if ctxType == "" {
		ctxType = voice.ContextCommunityVoice
	}
	var community *uuid.UUID
	if in.CommunityID != uuid.Nil {
		community = &in.CommunityID
	}
	err := st.tx(ctx, func(tx pgx.Tx) error {
		// Idempotent replay (double click, retried request).
		prev, err := scanParticipant(tx.QueryRow(ctx, `SELECT `+participantCols+participantFrom+`
			WHERE p.user_id = $1 AND p.idempotency_key = $2`, in.UserID, in.IdempotencyKey))
		switch {
		case err == nil && voice.Active(prev.State) && prev.ChannelID == in.ChannelID:
			s, err := scanSession(tx.QueryRow(ctx, `SELECT `+sessionCols+` FROM media.media_sessions WHERE id = $1`, prev.SessionID))
			if err != nil {
				return err
			}
			out = ports.JoinResult{Session: s, Participant: prev, Replayed: true}
			return nil
		case err == nil:
			return ports.ErrStaleIdempotency
		case !errors.Is(err, ports.ErrNotFound):
			return err
		}

		fence, active, err := lockLease(ctx, tx, in.UserID)
		if err != nil {
			return err
		}
		if active != nil {
			replaced, err := endParticipant(ctx, tx, *active, voice.StateRevoked, "REPLACED", in.Now)
			if err != nil {
				return err
			}
			out.Replaced = replaced
		}

		sess, err := scanSession(tx.QueryRow(ctx, `SELECT `+sessionCols+` FROM media.media_sessions
			WHERE context_type = $1 AND context_id = $2 AND state = 'OPEN' FOR UPDATE`, ctxType, in.ChannelID))
		if errors.Is(err, ports.ErrNotFound) {
			var gen int
			if err := tx.QueryRow(ctx, `SELECT COALESCE(max(generation), 0) + 1 FROM media.media_sessions
				WHERE context_type = $1 AND context_id = $2`, ctxType, in.ChannelID).Scan(&gen); err != nil {
				return err
			}
			sess, err = scanSession(tx.QueryRow(ctx, `
				INSERT INTO media.media_sessions (id, context_type, context_id, community_id, generation,
				    provider_room_name, state, user_limit, opened_at, active_since, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, 'OPEN', $7, $8, $8, $8, $8)
				-- A concurrent join may win either unique (open room, or the same
				-- next generation): both mean "it exists now", so re-read it locked.
				ON CONFLICT DO NOTHING
				RETURNING `+sessionCols,
				uuid.Must(uuid.NewV7()), ctxType, in.ChannelID, community, gen,
				voice.RoomName(in.ChannelID, gen), in.UserLimit, in.Now))
			if err == nil {
				out.NewSession = true
			} else if errors.Is(err, ports.ErrNotFound) {
				// A concurrent join opened it first: take its lock.
				sess, err = scanSession(tx.QueryRow(ctx, `SELECT `+sessionCols+` FROM media.media_sessions
					WHERE context_type = $1 AND context_id = $2 AND state = 'OPEN' FOR UPDATE`, ctxType, in.ChannelID))
			}
		}
		if err != nil {
			return fmt.Errorf("postgres: session: %w", err)
		}
		if sess.UserLimit != in.UserLimit {
			if _, err := tx.Exec(ctx, `UPDATE media.media_sessions SET user_limit = $2 WHERE id = $1`, sess.ID, in.UserLimit); err != nil {
				return err
			}
			sess.UserLimit = in.UserLimit
		}
		var seated int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM media.media_participants
			WHERE session_id = $1 AND state IN ('CONNECTING', 'CONNECTED')`, sess.ID).Scan(&seated); err != nil {
			return err
		}
		if seated >= sess.UserLimit {
			return ports.ErrRoomFull
		}

		// First person into a room that had become empty: a new conversation
		// starts (the call timer restarts). Before the insert, so the returned
		// participant already carries the new start.
		tag, err := tx.Exec(ctx, `UPDATE media.media_sessions SET last_empty_at = NULL, active_since = $2
			WHERE id = $1 AND last_empty_at IS NOT NULL`, sess.ID, in.Now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			sess.ActiveSince = in.Now
		}

		fence++
		pid := uuid.Must(uuid.NewV7())
		p, err := scanParticipant(tx.QueryRow(ctx, `
			WITH ins AS (
			    INSERT INTO media.media_participants (id, session_id, user_id, lease_fence, provider_identity,
			        state, can_speak, idempotency_key, created_at, updated_at)
			    VALUES ($1, $2, $3, $4, $5, 'CONNECTING', $6, $7, $8, $8)
			    RETURNING *)
			SELECT `+participantCols+` FROM ins p JOIN media.media_sessions s ON s.id = p.session_id`,
			pid, sess.ID, in.UserID, fence, voice.Identity(in.UserID, fence), in.CanSpeak, in.IdempotencyKey, in.Now))
		if err != nil {
			return fmt.Errorf("postgres: insert participant: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE media.media_user_leases
			   SET fence = $2, active_session_id = $3, active_participant_id = $4, updated_at = $5, version = version + 1
			 WHERE user_id = $1`, in.UserID, fence, sess.ID, pid, in.Now); err != nil {
			return err
		}
		out.Session, out.Participant = sess, p
		return nil
	})
	return out, err
}

// Leave ends the user's active admission (idempotent: nil when none).
func (st *Store) Leave(ctx context.Context, userID uuid.UUID, state, reason string, now time.Time) (*ports.Participant, error) {
	var out *ports.Participant
	err := st.tx(ctx, func(tx pgx.Tx) error {
		_, active, err := lockLease(ctx, tx, userID)
		if err != nil || active == nil {
			return err
		}
		if out, err = endParticipant(ctx, tx, *active, state, reason, now); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE media.media_user_leases SET active_session_id = NULL, active_participant_id = NULL,
			updated_at = $2, version = version + 1 WHERE user_id = $1`, userID, now)
		return err
	})
	return out, err
}

// EndByIdentity ends the admission behind a LiveKit identity, but only while
// it is still the user's current one (an old fence is already terminal).
func (st *Store) EndByIdentity(ctx context.Context, room, identity, state, reason string, now time.Time) (*ports.Participant, error) {
	userID, fence, err := voice.ParseIdentity(identity)
	if err != nil {
		return nil, err
	}
	var out *ports.Participant
	err = st.tx(ctx, func(tx pgx.Tx) error {
		_, active, err := lockLease(ctx, tx, userID)
		if err != nil {
			return err
		}
		var pid uuid.UUID
		err = tx.QueryRow(ctx, `SELECT p.id`+participantFrom+` WHERE p.user_id = $1 AND p.lease_fence = $2
			AND s.provider_room_name = $3`, userID, fence, room).Scan(&pid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if out, err = endParticipant(ctx, tx, pid, state, reason, now); err != nil {
			return err
		}
		if active != nil && *active == pid {
			_, err = tx.Exec(ctx, `UPDATE media.media_user_leases SET active_session_id = NULL, active_participant_id = NULL,
				updated_at = $2, version = version + 1 WHERE user_id = $1`, userID, now)
		}
		return err
	})
	return out, err
}

// MarkConnected confirms the SFU connection (webhook participant_joined).
func (st *Store) MarkConnected(ctx context.Context, room, identity, sid string, now time.Time) (*ports.Participant, error) {
	p, err := scanParticipant(st.Pool.QueryRow(ctx, `
		WITH u AS (
		    UPDATE media.media_participants p
		       SET state = 'CONNECTED', provider_sid = $3, joined_at = COALESCE(p.joined_at, $4),
		           updated_at = $4, version = p.version + 1
		      FROM media.media_sessions s
		     WHERE s.id = p.session_id AND s.provider_room_name = $1 AND p.provider_identity = $2
		       AND p.state IN ('CONNECTING', 'CONNECTED')
		    RETURNING p.*)
		SELECT `+participantCols+` FROM u p JOIN media.media_sessions s ON s.id = p.session_id`, room, identity, sid, now))
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil // ended meanwhile (kicked, switched): the reconciler removes it at the SFU
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: mark connected: %w", err)
	}
	return &p, nil
}

// SetSelfState updates the user's own mute/deafen on the active admission.
func (st *Store) SetSelfState(ctx context.Context, userID uuid.UUID, selfMute, selfDeaf bool) (*ports.Participant, error) {
	p, err := scanParticipant(st.Pool.QueryRow(ctx, `
		WITH u AS (
		    UPDATE media.media_participants p
		       SET self_mute = $2, self_deaf = $3, updated_at = now(), version = p.version + 1
		      FROM media.media_user_leases l
		     WHERE l.user_id = $1 AND p.id = l.active_participant_id AND p.state IN ('CONNECTING', 'CONNECTED')
		    RETURNING p.*)
		SELECT `+participantCols+` FROM u p JOIN media.media_sessions s ON s.id = p.session_id`, userID, selfMute, selfDeaf))
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// SetServerState applies a moderator's mute/deafen on the target's active
// admission in this session and appends the audit row, atomically.
func (st *Store) SetServerState(ctx context.Context, sessionID, actorID, targetID uuid.UUID, mute, deaf *bool, action string, now time.Time) (*ports.Participant, error) {
	var out ports.Participant
	err := st.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanParticipant(tx.QueryRow(ctx, `
			WITH u AS (
			    UPDATE media.media_participants p
			       SET server_mute = COALESCE($3::boolean, p.server_mute), server_deaf = COALESCE($4::boolean, p.server_deaf),
			           updated_at = $5, version = p.version + 1
			     WHERE p.session_id = $1 AND p.user_id = $2 AND p.state IN ('CONNECTING', 'CONNECTED')
			    RETURNING p.*)
			SELECT `+participantCols+` FROM u p JOIN media.media_sessions s ON s.id = p.session_id`, sessionID, targetID, mute, deaf, now))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO media.media_moderation_actions (id, session_id, actor_user_id, target_user_id, action, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)`, uuid.Must(uuid.NewV7()), sessionID, actorID, targetID, action, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// RecordDisconnect appends a DISCONNECT audit row.
func (st *Store) RecordDisconnect(ctx context.Context, sessionID, actorID, targetID uuid.UUID, now time.Time) error {
	_, err := st.Pool.Exec(ctx, `INSERT INTO media.media_moderation_actions (id, session_id, actor_user_id, target_user_id, action, created_at)
		VALUES ($1, $2, $3, $4, 'DISCONNECT', $5)`, uuid.Must(uuid.NewV7()), sessionID, actorID, targetID, now)
	return err
}

// ActiveByUser is the user's current admission (nil when none).
func (st *Store) ActiveByUser(ctx context.Context, userID uuid.UUID) (*ports.Participant, error) {
	p, err := scanParticipant(st.Pool.QueryRow(ctx, `SELECT `+participantCols+`
		FROM media.media_user_leases l
		JOIN media.media_participants p ON p.id = l.active_participant_id
		JOIN media.media_sessions s ON s.id = p.session_id
		WHERE l.user_id = $1 AND p.state IN ('CONNECTING', 'CONNECTED')`, userID))
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// AdmissionValid is the RTC edge check: three PK/unique probes, primary only.
func (st *Store) AdmissionValid(ctx context.Context, userID uuid.UUID, fence int64, room string) (bool, error) {
	var ok bool
	err := st.Pool.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM media.media_user_leases l
		    JOIN media.media_participants p ON p.id = l.active_participant_id
		    JOIN media.media_sessions s ON s.id = p.session_id
		    WHERE l.user_id = $1 AND l.fence = $2 AND p.lease_fence = $2
		      AND p.state IN ('CONNECTING', 'CONNECTED') AND s.state = 'OPEN' AND s.provider_room_name = $3)`,
		userID, fence, room).Scan(&ok)
	return ok, err
}

// OpenSession is the channel's open room (nil when none).
func (st *Store) OpenSession(ctx context.Context, channelID uuid.UUID) (*ports.Session, error) {
	s, err := scanSession(st.Pool.QueryRow(ctx, `SELECT `+sessionCols+` FROM media.media_sessions
		WHERE context_type = $1 AND context_id = $2 AND state = 'OPEN'`, voice.ContextCommunityVoice, channelID))
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// Rosters lists active participants of the open rooms of these channels
// (uq_media_sessions_open + idx_media_participants_session_active).
// StageParticipants lists the active seats of a broadcast's open stage.
func (st *Store) StageParticipants(ctx context.Context, broadcastID uuid.UUID) ([]ports.Participant, error) {
	rows, err := st.Pool.Query(ctx, `SELECT `+participantCols+participantFrom+`
		WHERE s.context_type = $1 AND s.context_id = $2 AND s.state = 'OPEN'
		  AND p.state IN ('CONNECTING', 'CONNECTED') ORDER BY p.created_at`, voice.ContextBroadcastStage, broadcastID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Participant
	for rows.Next() {
		p, err := scanParticipant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (st *Store) Rosters(ctx context.Context, channelIDs []uuid.UUID) (map[uuid.UUID][]ports.Participant, error) {
	out := make(map[uuid.UUID][]ports.Participant, len(channelIDs))
	if len(channelIDs) == 0 {
		return out, nil
	}
	rows, err := st.Pool.Query(ctx, `SELECT `+participantCols+participantFrom+`
		WHERE s.context_type = $1 AND s.context_id = ANY($2) AND s.state = 'OPEN'
		  AND p.state IN ('CONNECTING', 'CONNECTED')
		ORDER BY s.context_id, p.created_at`, voice.ContextCommunityVoice, channelIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		p, err := scanParticipant(rows)
		if err != nil {
			return nil, err
		}
		out[p.ChannelID] = append(out[p.ChannelID], p)
	}
	return out, rows.Err()
}

func (st *Store) list(ctx context.Context, sql string, args ...any) ([]ports.Participant, error) {
	rows, err := st.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Participant
	for rows.Next() {
		p, err := scanParticipant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// StaleConnecting are admissions that never reached the SFU (idx_media_participants_connecting).
func (st *Store) StaleConnecting(ctx context.Context, olderThan time.Time, limit int) ([]ports.Participant, error) {
	return st.list(ctx, `SELECT `+participantCols+participantFrom+`
		WHERE p.state = 'CONNECTING' AND p.created_at < $1 ORDER BY p.created_at LIMIT $2`, olderThan, limit)
}

// ConnectedSample are active admissions for the periodic permission recheck.
func (st *Store) ConnectedSample(ctx context.Context, limit int) ([]ports.Participant, error) {
	return st.list(ctx, `SELECT `+participantCols+participantFrom+`
		WHERE p.state IN ('CONNECTING', 'CONNECTED') AND s.state = 'OPEN' ORDER BY p.created_at LIMIT $1`, limit)
}

// CloseEmpty closes rooms empty since before emptySince (idx_media_sessions_open_empty).
func (st *Store) CloseEmpty(ctx context.Context, emptySince time.Time, limit int, now time.Time) ([]ports.Session, error) {
	rows, err := st.Pool.Query(ctx, `
		UPDATE media.media_sessions s
		   SET state = 'CLOSED', closed_at = $3, close_reason = 'EMPTY', updated_at = $3, version = s.version + 1
		 WHERE s.id IN (
		       SELECT id FROM media.media_sessions
		        WHERE state = 'OPEN' AND last_empty_at < $1
		        ORDER BY last_empty_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		   AND NOT EXISTS (SELECT 1 FROM media.media_participants p
		                    WHERE p.session_id = s.id AND p.state IN ('CONNECTING', 'CONNECTED'))
		RETURNING `+sessionCols, emptySince, limit, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Session
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// RecordWebhook returns false for a duplicate event id.
func (st *Store) RecordWebhook(ctx context.Context, eventID, eventType string) (bool, error) {
	tag, err := st.Pool.Exec(ctx, `INSERT INTO media.media_webhook_inbox (event_id, event_type) VALUES ($1, $2)
		ON CONFLICT (event_id) DO NOTHING`, eventID, eventType)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// activeParticipant is the user's active admission under the lease lock.
func activeParticipant(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (*ports.Participant, error) {
	_, active, err := lockLease(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if active == nil {
		return nil, nil
	}
	p, err := scanParticipant(tx.QueryRow(ctx, `SELECT `+participantCols+participantFrom+`
		WHERE p.id = $1 AND p.state IN ('CONNECTING', 'CONNECTED')`, *active))
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func reread(ctx context.Context, tx pgx.Tx, id uuid.UUID) (*ports.Participant, error) {
	p, err := scanParticipant(tx.QueryRow(ctx, `SELECT `+participantCols+participantFrom+` WHERE p.id = $1`, id))
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ReservePublish grants the caller one video source in their current room.
// Lock order lease → session (same as Join); the cap is counted under the
// session lock, so concurrent reservations never exceed it.
func (st *Store) ReservePublish(ctx context.Context, userID uuid.UUID, source string, limit int, now time.Time) (*ports.Participant, error) {
	var out *ports.Participant
	err := st.tx(ctx, func(tx pgx.Tx) error {
		p, err := activeParticipant(ctx, tx, userID)
		if err != nil {
			return err
		}
		if p == nil {
			return ports.ErrNotFound
		}
		if (source == voice.SourceCamera && p.Camera) || (source == voice.SourceScreen && p.Screen) {
			out = p // idempotent: already granted
			return nil
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM media.media_sessions WHERE id = $1 FOR UPDATE`, p.SessionID); err != nil {
			return err
		}
		var used int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM media.media_publish_slots WHERE session_id = $1 AND source = $2`,
			p.SessionID, source).Scan(&used); err != nil {
			return err
		}
		if used >= limit {
			return ports.ErrSourceFull
		}
		if _, err := tx.Exec(ctx, `INSERT INTO media.media_publish_slots (participant_id, session_id, source, created_at)
			VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, p.ID, p.SessionID, source, now); err != nil {
			return err
		}
		out, err = reread(ctx, tx, p.ID)
		return err
	})
	return out, err
}

// ReleasePublish drops the caller's slot for source (idempotent).
func (st *Store) ReleasePublish(ctx context.Context, userID uuid.UUID, source string) (*ports.Participant, bool, error) {
	var out *ports.Participant
	released := false
	err := st.tx(ctx, func(tx pgx.Tx) error {
		p, err := activeParticipant(ctx, tx, userID)
		if err != nil || p == nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM media.media_publish_slots WHERE participant_id = $1 AND source = $2`, p.ID, source)
		if err != nil {
			return err
		}
		released = tag.RowsAffected() == 1
		out, err = reread(ctx, tx, p.ID)
		return err
	})
	return out, released, err
}

// ReleaseByIdentity drops a slot of the admission behind identity when the
// slot is older than the event (a newer reservation after a quick
// stop/start survives a late track_unpublished).
func (st *Store) ReleaseByIdentity(ctx context.Context, room, identity, source string, before time.Time) (*ports.Participant, error) {
	var out *ports.Participant
	err := st.tx(ctx, func(tx pgx.Tx) error {
		var pid uuid.UUID
		err := tx.QueryRow(ctx, `
			DELETE FROM media.media_publish_slots ps
			 USING media.media_participants p, media.media_sessions s
			 WHERE ps.participant_id = p.id AND s.id = p.session_id
			   AND s.provider_room_name = $1 AND p.provider_identity = $2 AND ps.source = $3
			   AND ps.created_at < $4
			RETURNING p.id`, room, identity, source, before).Scan(&pid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out, err = reread(ctx, tx, pid)
		return err
	})
	return out, err
}

// StopSource removes the target's slot in this session and audits it.
func (st *Store) StopSource(ctx context.Context, sessionID, actorID, targetID uuid.UUID, source, action string, now time.Time) (*ports.Participant, error) {
	var out *ports.Participant
	err := st.tx(ctx, func(tx pgx.Tx) error {
		var pid uuid.UUID
		err := tx.QueryRow(ctx, `
			DELETE FROM media.media_publish_slots ps
			 USING media.media_participants p
			 WHERE ps.participant_id = p.id AND p.session_id = $1 AND p.user_id = $2
			   AND p.state IN ('CONNECTING', 'CONNECTED') AND ps.source = $3
			RETURNING p.id`, sessionID, targetID, source).Scan(&pid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO media.media_moderation_actions (id, session_id, actor_user_id, target_user_id, action, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)`, uuid.Must(uuid.NewV7()), sessionID, actorID, targetID, action, now); err != nil {
			return err
		}
		out, err = reread(ctx, tx, pid)
		return err
	})
	return out, err
}

// ParticipantByIdentity is the active admission behind a LiveKit identity.
func (st *Store) ParticipantByIdentity(ctx context.Context, room, identity string) (*ports.Participant, error) {
	p, err := scanParticipant(st.Pool.QueryRow(ctx, `SELECT `+participantCols+participantFrom+`
		WHERE s.provider_room_name = $1 AND p.provider_identity = $2 AND p.state IN ('CONNECTING', 'CONNECTED')`, room, identity))
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// OldSlots lists slots older than olderThan, oldest first.
func (st *Store) OldSlots(ctx context.Context, olderThan time.Time, limit int) ([]ports.SlotRef, error) {
	rows, err := st.Pool.Query(ctx, `SELECT `+participantCols+`, ps.source, ps.created_at
		FROM media.media_publish_slots ps
		JOIN media.media_participants p ON p.id = ps.participant_id
		JOIN media.media_sessions s ON s.id = p.session_id
		WHERE ps.created_at < $1 ORDER BY ps.created_at LIMIT $2`, olderThan, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.SlotRef
	for rows.Next() {
		var r ports.SlotRef
		p := &r.Participant
		if err := rows.Scan(&p.ID, &p.SessionID, &p.ChannelID, &p.RoomName, &p.UserID, &p.Fence, &p.Identity, &p.State,
			&p.CanSpeak, &p.SelfMute, &p.SelfDeaf, &p.ServerMute, &p.ServerDeaf, &p.Camera, &p.Screen, &p.RoomActiveSince,
			&p.JoinedAt, &p.CreatedAt, &p.ContextType, &r.Source, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Occupancy counts active participants, cameras and screens per open room
// (uq_media_sessions_open + idx_media_participants_session_active).
func (st *Store) Occupancy(ctx context.Context, channelIDs []uuid.UUID, limit int) ([]ports.Occupancy, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	filter := channelIDs != nil
	if channelIDs == nil {
		channelIDs = []uuid.UUID{}
	}
	rows, err := st.Pool.Query(ctx, `
		SELECT s.context_id, COALESCE(s.community_id, '00000000-0000-0000-0000-000000000000'::uuid), s.user_limit,
		       COALESCE(s.active_since, s.opened_at),
		       count(DISTINCT p.id),
		       count(ps.participant_id) FILTER (WHERE ps.source = 'CAMERA'),
		       count(ps.participant_id) FILTER (WHERE ps.source = 'SCREEN')
		FROM media.media_sessions s
		JOIN media.media_participants p ON p.session_id = s.id AND p.state IN ('CONNECTING', 'CONNECTED')
		LEFT JOIN media.media_publish_slots ps ON ps.participant_id = p.id
		WHERE s.state = 'OPEN' AND s.context_type = $1 AND (NOT $2 OR s.context_id = ANY($3))
		GROUP BY s.id
		ORDER BY count(DISTINCT p.id) DESC, COALESCE(s.active_since, s.opened_at)
		LIMIT $4`, voice.ContextCommunityVoice, filter, channelIDs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Occupancy
	for rows.Next() {
		var o ports.Occupancy
		if err := rows.Scan(&o.ChannelID, &o.CommunityID, &o.UserLimit, &o.ActiveSince, &o.Participants, &o.Cameras, &o.Screens); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
