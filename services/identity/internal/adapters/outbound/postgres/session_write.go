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
// Revoking a session also revokes the refresh-token family recorded with it
// (refresh_family_id, from the access token's sid claim), in the same
// statement, so a stolen refresh token stops working when the device is
// signed out (security review 2026-12-06). auth_refresh_tokens lives in the
// same identity schema; idx_auth_refresh_family serves the family predicate.

// RegisterSession inserts the audit row once per hash (a replayed sign-in
// response is a no-op).
func (r *SessionRepo) RegisterSession(ctx context.Context, userID uuid.UUID, hash []byte, family *uuid.UUID, deviceLabel *string, now time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO identity.user_sessions_audit (id, user_id, session_hash, device_label, refresh_family_id, started_at, last_active_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $6, $5, $5, $5, $5)
		ON CONFLICT (session_hash) DO NOTHING`, uuid.Must(uuid.NewV7()), userID, hash, deviceLabel, now, family)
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
	var n int64
	err := r.db.Pool.QueryRow(ctx, `
		WITH s AS (
		    UPDATE identity.user_sessions_audit
		       SET revoked_at = $3, revocation_reason = $4, updated_at = $3, version = version + 1
		     WHERE id = $2 AND user_id = $1 AND revoked_at IS NULL
		    RETURNING refresh_family_id
		), t AS (
		    UPDATE identity.auth_refresh_tokens SET revoked_at = $3, revoke_reason = 'LOGOUT'
		     WHERE revoked_at IS NULL AND family_id IN (SELECT refresh_family_id FROM s WHERE refresh_family_id IS NOT NULL)
		)
		SELECT count(*) FROM s`, userID, id, now, reason).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("postgres: revoke session: %w", err)
	}
	return n == 1, nil
}

// RevokeSessionByHash revokes the caller's current session (sign-out).
func (r *SessionRepo) RevokeSessionByHash(ctx context.Context, userID uuid.UUID, hash []byte, reason string, now time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `
		WITH s AS (
		    UPDATE identity.user_sessions_audit
		       SET revoked_at = $3, revocation_reason = $4, updated_at = $3, version = version + 1
		     WHERE session_hash = $2 AND user_id = $1 AND revoked_at IS NULL
		    RETURNING refresh_family_id
		)
		UPDATE identity.auth_refresh_tokens SET revoked_at = $3, revoke_reason = 'LOGOUT'
		 WHERE revoked_at IS NULL AND family_id IN (SELECT refresh_family_id FROM s WHERE refresh_family_id IS NOT NULL)`,
		userID, hash, now, reason)
	if err != nil {
		return fmt.Errorf("postgres: revoke session by hash: %w", err)
	}
	return nil
}

// RevokeOtherSessions revokes every active session of the user except keep
// (idx_user_sessions_audit_user_started serves the user_id predicate) and
// their refresh families. With account and keepFamily known it also revokes
// every other live refresh family of the account, including ones that never
// registered a device session (idx_auth_refresh_account_live).
func (r *SessionRepo) RevokeOtherSessions(ctx context.Context, userID uuid.UUID, keep []byte, account, keepFamily *uuid.UUID, now time.Time) (int64, error) {
	var n int64
	err := r.db.Pool.QueryRow(ctx, `
		WITH s AS (
		    UPDATE identity.user_sessions_audit
		       SET revoked_at = $3, revocation_reason = 'signed_out_elsewhere', updated_at = $3, version = version + 1
		     WHERE user_id = $1 AND revoked_at IS NULL AND session_hash <> $2
		    RETURNING refresh_family_id
		), t AS (
		    UPDATE identity.auth_refresh_tokens SET revoked_at = $3, revoke_reason = 'LOGOUT'
		     WHERE revoked_at IS NULL
		       AND (family_id IN (SELECT refresh_family_id FROM s WHERE refresh_family_id IS NOT NULL)
		            OR ($5::uuid IS NOT NULL AND account_id = $4::uuid AND family_id <> $5::uuid))
		)
		SELECT count(*) FROM s`, userID, keep, now, account, keepFamily).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: revoke other sessions: %w", err)
	}
	return n, nil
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
