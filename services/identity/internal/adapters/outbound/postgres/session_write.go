package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Session write lifecycle (SESSIONS.md): the BFF mints an opaque app session
// id per sign-in and only its SHA-256 reaches Identity. Every statement is
// scoped to the caller's user_id, so a client can only affect its own rows.

// RegisterSession inserts the audit row once per hash (a replayed sign-in
// response is a no-op).
func (r *SessionRepo) RegisterSession(ctx context.Context, userID uuid.UUID, hash []byte, deviceLabel *string, now time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO identity.user_sessions_audit (id, user_id, session_hash, device_label, started_at, last_active_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5, $5, $5)
		ON CONFLICT (session_hash) DO NOTHING`, uuid.Must(uuid.NewV7()), userID, hash, deviceLabel, now)
	if err != nil {
		return fmt.Errorf("postgres: register session: %w", err)
	}
	return nil
}

// TouchSession reports whether the session was revoked and refreshes
// last_active_at at most every minGap (one indexed UPDATE on the hash).
// found=false: no row (sessions signed in before tracking existed).
func (r *SessionRepo) TouchSession(ctx context.Context, userID uuid.UUID, hash []byte, now time.Time, minGap time.Duration) (revoked, found bool, err error) {
	var revokedAt *time.Time
	err = r.db.Pool.QueryRow(ctx, `
		WITH upd AS (
		    UPDATE identity.user_sessions_audit
		       SET last_active_at = $3, updated_at = $3
		     WHERE session_hash = $2 AND user_id = $1 AND revoked_at IS NULL
		       AND (last_active_at IS NULL OR last_active_at < $3::timestamptz - make_interval(secs => $4::float8))
		    RETURNING 1
		)
		SELECT revoked_at FROM identity.user_sessions_audit WHERE session_hash = $2 AND user_id = $1`,
		userID, hash, now, minGap.Seconds()).Scan(&revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, false, nil
		}
		return false, false, fmt.Errorf("postgres: touch session: %w", err)
	}
	return revokedAt != nil, true, nil
}

// RevokeSession revokes one of the user's sessions; false when unknown or already revoked.
func (r *SessionRepo) RevokeSession(ctx context.Context, userID, id uuid.UUID, reason string, now time.Time) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE identity.user_sessions_audit
		   SET revoked_at = $3, revocation_reason = $4, updated_at = $3, version = version + 1
		 WHERE id = $2 AND user_id = $1 AND revoked_at IS NULL`, userID, id, now, reason)
	if err != nil {
		return false, fmt.Errorf("postgres: revoke session: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// RevokeSessionByHash revokes the caller's current session (sign-out).
func (r *SessionRepo) RevokeSessionByHash(ctx context.Context, userID uuid.UUID, hash []byte, reason string, now time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `
		UPDATE identity.user_sessions_audit
		   SET revoked_at = $3, revocation_reason = $4, updated_at = $3, version = version + 1
		 WHERE session_hash = $2 AND user_id = $1 AND revoked_at IS NULL`, userID, hash, now, reason)
	return err
}

// RevokeOtherSessions revokes every active session of the user except keep
// (idx_user_sessions_audit_user_started serves the user_id predicate).
func (r *SessionRepo) RevokeOtherSessions(ctx context.Context, userID uuid.UUID, keep []byte, now time.Time) (int64, error) {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE identity.user_sessions_audit
		   SET revoked_at = $3, revocation_reason = 'signed_out_elsewhere', updated_at = $3, version = version + 1
		 WHERE user_id = $1 AND revoked_at IS NULL AND session_hash <> $2`, userID, keep, now)
	if err != nil {
		return 0, fmt.Errorf("postgres: revoke other sessions: %w", err)
	}
	return tag.RowsAffected(), nil
}

// CurrentSessionID maps the caller's hash to its row id (for "this device").
func (r *SessionRepo) CurrentSessionID(ctx context.Context, userID uuid.UUID, hash []byte) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.Pool.QueryRow(ctx, `SELECT id FROM identity.user_sessions_audit WHERE session_hash = $2 AND user_id = $1`, userID, hash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil
	}
	return id, err
}
