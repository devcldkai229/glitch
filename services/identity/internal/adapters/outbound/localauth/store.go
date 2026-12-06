package localauth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store is the SQL side of local auth (identity.auth_* tables). It uses pgx
// because every write here is a guarded update or a SELECT … FOR UPDATE.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps the shared Identity pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var (
	errNoAccount   = errors.New("localauth: no account")
	errCodeInvalid = errors.New("localauth: code invalid")
	errThrottled   = errors.New("localauth: throttled")
	errRefreshBad  = errors.New("localauth: refresh invalid")
	errRefreshUsed = errors.New("localauth: refresh reused")
)

// Code purposes (chk_auth_codes_purpose).
const (
	purposeVerify = "VERIFY_EMAIL"
	purposeReset  = "RESET_PASSWORD"
)

const (
	maxCodeAttempts = 5
	codeTTL         = 15 * time.Minute
	codeResendGap   = 60 * time.Second
	// Wrong passwords: a source (client IP) is locked after maxSourceFailures
	// in a lockDuration window; the account after maxAccountFailures. While
	// the account is locked, a source that already failed in the window is
	// refused and a fresh source keeps one try, so the owner is not locked
	// out by someone who only knows the email.
	maxSourceFailures  = 10
	maxAccountFailures = 50
	lockDuration       = 15 * time.Minute
	refreshRaceGrace   = 30 * time.Second
	// maxCodesPerDay caps codes per account and purpose over 24 hours. With
	// maxCodeAttempts that bounds guessing a 6-digit code to 25 tries a day,
	// even for someone who resends every minute.
	maxCodesPerDay = 5
	// noticeGap throttles the "account already exists" mail per address.
	noticeGap = time.Hour
	// maxFamilyAge is the absolute lifetime of a refresh family, counted from
	// the sign-in (auth_time). Rotation never extends it.
	maxFamilyAge = 90 * 24 * time.Hour
)

type account struct {
	ID           uuid.UUID
	Email        string
	PasswordHash *string
	VerifiedAt   *time.Time
	Status       string
	LockedUntil  *time.Time
}

const accountCols = `id, email, password_hash, email_verified_at, status, locked_until`

func scanAccount(row pgx.Row) (account, error) {
	var a account
	err := row.Scan(&a.ID, &a.Email, &a.PasswordHash, &a.VerifiedAt, &a.Status, &a.LockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return account{}, errNoAccount
	}
	return a, err
}

func (s *Store) accountByEmail(ctx context.Context, norm string) (account, error) {
	return scanAccount(s.pool.QueryRow(ctx,
		`SELECT `+accountCols+` FROM identity.auth_accounts WHERE email_normalized = $1`, norm))
}

func (s *Store) accountByID(ctx context.Context, id uuid.UUID) (account, error) {
	return scanAccount(s.pool.QueryRow(ctx,
		`SELECT `+accountCols+` FROM identity.auth_accounts WHERE id = $1`, id))
}

func (s *Store) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("localauth: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// registerPending creates an unverified account with a VERIFY_EMAIL code, or
// for an existing unverified account replaces its password and code (the user
// retries sign-up). taken=true when a verified account already owns the email;
// notify=true then means the owner should get an "account exists" notice
// (at most one per noticeGap, so register cannot mail-bomb the owner).
// binding is SHA-256 of the registration ticket: only this registration's
// client can verify the new code, so a second registrant (who may be an
// attacker) cannot have the inbox owner verify the attacker's password.
// Re-registering inside codeResendGap is refused (errThrottled) before the
// password changes, so register cannot be used to mail-bomb an address.
func (s *Store) registerPending(ctx context.Context, email, norm, hash string, codeHash, binding []byte, now time.Time) (id uuid.UUID, taken, notify bool, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := scanAccount(tx.QueryRow(ctx,
			`SELECT `+accountCols+` FROM identity.auth_accounts WHERE email_normalized = $1 FOR UPDATE`, norm))
		switch {
		case err == nil && a.VerifiedAt != nil:
			taken = true
			tag, err := tx.Exec(ctx, `UPDATE identity.auth_accounts SET notice_sent_at = $2
				WHERE id = $1 AND (notice_sent_at IS NULL OR notice_sent_at < $3)`, a.ID, now, now.Add(-noticeGap))
			if err != nil {
				return fmt.Errorf("localauth: notice throttle: %w", err)
			}
			notify = tag.RowsAffected() == 1
			return nil
		case err == nil:
			id = a.ID
			if err := throttleCode(ctx, tx, id, purposeVerify, now); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE identity.auth_accounts
				SET password_hash = $2, password_changed_at = $3, updated_at = $3, version = version + 1
				WHERE id = $1`, id, hash, now); err != nil {
				return fmt.Errorf("localauth: update pending: %w", err)
			}
		case errors.Is(err, errNoAccount):
			id, err = uuid.NewV7()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO identity.auth_accounts
				(id, email, email_normalized, password_hash, password_changed_at, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $5, $5)`, id, email, norm, hash, now); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					taken = true // concurrent registration won the race
					return nil
				}
				return fmt.Errorf("localauth: insert account: %w", err)
			}
		default:
			return fmt.Errorf("localauth: lock account: %w", err)
		}
		return insertCode(ctx, tx, id, purposeVerify, codeHash, binding, now, false)
	})
	return id, taken, notify, err
}

// issueCode stores a new code for an existing account. It refuses (errThrottled)
// when the previous open code is younger than codeResendGap. A resent
// verification code keeps the registration binding of the code it replaces.
func (s *Store) issueCode(ctx context.Context, accountID uuid.UUID, purpose string, codeHash []byte, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		// Serialize code issue per account.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM identity.auth_accounts WHERE id = $1 FOR UPDATE`, accountID); err != nil {
			return fmt.Errorf("localauth: lock account: %w", err)
		}
		var binding []byte
		if purpose == purposeVerify {
			err := tx.QueryRow(ctx, `SELECT binding_hash FROM identity.auth_email_codes
				WHERE account_id = $1 AND purpose = $2 ORDER BY created_at DESC LIMIT 1`, accountID, purpose).Scan(&binding)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("localauth: code binding: %w", err)
			}
		}
		return insertCode(ctx, tx, accountID, purpose, codeHash, binding, now, true)
	})
}

// throttleCode refuses a new code while the newest open one is younger than
// codeResendGap, or when maxCodesPerDay codes were issued in the last 24h.
// idx_auth_codes_open (account_id, purpose, created_at DESC) serves both.
func throttleCode(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, purpose string, now time.Time) error {
	var last time.Time
	err := tx.QueryRow(ctx, `SELECT created_at FROM identity.auth_email_codes
		WHERE account_id = $1 AND purpose = $2 AND consumed_at IS NULL
		ORDER BY created_at DESC LIMIT 1`, accountID, purpose).Scan(&last)
	if err == nil && now.Sub(last) < codeResendGap {
		return errThrottled
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("localauth: last code: %w", err)
	}
	var recent int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM identity.auth_email_codes
		WHERE account_id = $1 AND purpose = $2 AND created_at > $3`,
		accountID, purpose, now.Add(-24*time.Hour)).Scan(&recent); err != nil {
		return fmt.Errorf("localauth: count codes: %w", err)
	}
	if recent >= maxCodesPerDay {
		return errThrottled
	}
	return nil
}

func insertCode(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, purpose string, codeHash, binding []byte, now time.Time, throttle bool) error {
	if throttle {
		if err := throttleCode(ctx, tx, accountID, purpose, now); err != nil {
			return err
		}
	}
	// Only the newest code is valid.
	if _, err := tx.Exec(ctx, `UPDATE identity.auth_email_codes SET consumed_at = $3
		WHERE account_id = $1 AND purpose = $2 AND consumed_at IS NULL`, accountID, purpose, now); err != nil {
		return fmt.Errorf("localauth: retire codes: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.auth_email_codes
		(id, account_id, purpose, code_hash, binding_hash, created_at, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		id, accountID, purpose, codeHash, binding, now, now.Add(codeTTL)); err != nil {
		return fmt.Errorf("localauth: insert code: %w", err)
	}
	return nil
}

// consumeCode checks the newest open code with match(code hash, binding
// hash). A wrong code counts an attempt (committed); after maxCodeAttempts
// the code is dead. On success onOK runs in the same transaction.
func (s *Store) consumeCode(ctx context.Context, accountID uuid.UUID, purpose string, match func(stored, binding []byte) bool, now time.Time, onOK func(pgx.Tx) error) error {
	wrong := false
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var id uuid.UUID
		var stored, binding []byte
		var attempts int
		var expires time.Time
		err := tx.QueryRow(ctx, `SELECT id, code_hash, binding_hash, attempts, expires_at FROM identity.auth_email_codes
			WHERE account_id = $1 AND purpose = $2 AND consumed_at IS NULL
			ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, accountID, purpose).Scan(&id, &stored, &binding, &attempts, &expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCodeInvalid
		}
		if err != nil {
			return fmt.Errorf("localauth: load code: %w", err)
		}
		if !now.Before(expires) || attempts >= maxCodeAttempts {
			return errCodeInvalid
		}
		if !match(stored, binding) {
			wrong = true
			_, err := tx.Exec(ctx, `UPDATE identity.auth_email_codes SET attempts = attempts + 1 WHERE id = $1`, id)
			return err // commit the attempt
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.auth_email_codes SET consumed_at = $2 WHERE id = $1`, id, now); err != nil {
			return fmt.Errorf("localauth: consume code: %w", err)
		}
		return onOK(tx)
	})
	if err == nil && wrong {
		return errCodeInvalid
	}
	return err
}

func markVerified(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, now time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE identity.auth_accounts
		SET email_verified_at = COALESCE(email_verified_at, $2), updated_at = $2, version = version + 1
		WHERE id = $1`, accountID, now)
	return err
}

// setPassword replaces the hash, clears the lockout and revokes every live refresh token.
func setPassword(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, hash string, now time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE identity.auth_accounts
		SET password_hash = $2, password_changed_at = $3, failed_logins = 0, locked_until = NULL,
		    email_verified_at = COALESCE(email_verified_at, $3), updated_at = $3, version = version + 1
		WHERE id = $1`, accountID, hash, now); err != nil {
		return fmt.Errorf("localauth: set password: %w", err)
	}
	return revokeAccount(ctx, tx, accountID, "PASSWORD_CHANGED", now)
}

func revokeAccount(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, reason string, now time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE identity.auth_refresh_tokens SET revoked_at = $2, revoke_reason = $3
		WHERE account_id = $1 AND revoked_at IS NULL`, accountID, now, reason)
	if err != nil {
		return fmt.Errorf("localauth: revoke account tokens: %w", err)
	}
	return nil
}

func accountLocked(a account, now time.Time) bool {
	return a.LockedUntil != nil && now.Before(*a.LockedUntil)
}

// loginAllowed says whether source may try a password for a now. The
// primary key (account_id, source_hash) serves the lookup.
func (s *Store) loginAllowed(ctx context.Context, a account, source []byte, now time.Time) (bool, error) {
	var failures int
	var windowStart time.Time
	var lockedUntil *time.Time
	err := s.pool.QueryRow(ctx, `SELECT failures, window_start, locked_until FROM identity.auth_login_failures
		WHERE account_id = $1 AND source_hash = $2`, a.ID, source).Scan(&failures, &windowStart, &lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("localauth: login failures: %w", err)
	}
	if lockedUntil != nil && now.Before(*lockedUntil) {
		return false, nil
	}
	inWindow := now.Sub(windowStart) < lockDuration
	if accountLocked(a, now) && inWindow && failures > 0 {
		return false, nil
	}
	return true, nil
}

// loginFailed counts a wrong password for the source and the account. The
// source is locked after maxSourceFailures in the window (after one failure
// while the account is locked); the account after maxAccountFailures.
func (s *Store) loginFailed(ctx context.Context, a account, source []byte, now time.Time) error {
	limit := maxSourceFailures
	if accountLocked(a, now) {
		limit = 1
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO identity.auth_login_failures AS f (account_id, source_hash, failures, window_start, locked_until)
			VALUES ($1, $2, 1, $3, CASE WHEN 1 >= $4 THEN $5::timestamptz END)
			ON CONFLICT (account_id, source_hash) DO UPDATE SET
			    failures     = CASE WHEN f.window_start < $6 THEN 1 ELSE f.failures + 1 END,
			    window_start = CASE WHEN f.window_start < $6 THEN $3 ELSE f.window_start END,
			    locked_until = CASE WHEN (CASE WHEN f.window_start < $6 THEN 1 ELSE f.failures + 1 END) >= $4
			                        THEN $5::timestamptz ELSE f.locked_until END`,
			a.ID, source, now, limit, now.Add(lockDuration), now.Add(-lockDuration)); err != nil {
			return fmt.Errorf("localauth: count source failure: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.auth_accounts SET
			locked_until  = CASE WHEN failed_logins + 1 >= $2 THEN $3::timestamptz ELSE locked_until END,
			failed_logins = CASE WHEN failed_logins + 1 >= $2 THEN 0 ELSE failed_logins + 1 END
			WHERE id = $1`, a.ID, maxAccountFailures, now.Add(lockDuration)); err != nil {
			return fmt.Errorf("localauth: count account failure: %w", err)
		}
		return nil
	})
}

// loginSucceeded clears the account counter and this source's failures.
func (s *Store) loginSucceeded(ctx context.Context, accountID uuid.UUID, source []byte) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM identity.auth_login_failures WHERE account_id = $1 AND source_hash = $2`,
		accountID, source); err != nil {
		return fmt.Errorf("localauth: clear source failures: %w", err)
	}
	_, err := s.pool.Exec(ctx, `UPDATE identity.auth_accounts SET failed_logins = 0, locked_until = NULL
		WHERE id = $1 AND (failed_logins > 0 OR locked_until IS NOT NULL)`, accountID)
	return err
}

type queryer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func insertRefresh(ctx context.Context, q queryer, accountID, family uuid.UUID, hash []byte, authTime, now, expires time.Time) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO identity.auth_refresh_tokens
		(id, account_id, family_id, token_hash, auth_time, issued_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, accountID, family, hash, authTime, now, expires)
	if err != nil {
		return fmt.Errorf("localauth: insert refresh: %w", err)
	}
	return nil
}

func (s *Store) newFamily(ctx context.Context, accountID uuid.UUID, hash []byte, authTime, now, expires time.Time) (uuid.UUID, error) {
	family, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	return family, insertRefresh(ctx, s.pool, accountID, family, hash, authTime, now, expires)
}

// profileBlocked reports whether the account's profile (issuer, subject =
// account id) is suspended, deactivated or deleted. Such accounts get no new
// tokens. uq_user_profiles_oidc (oidc_issuer, oidc_subject) serves the lookup.
func (s *Store) profileBlocked(ctx context.Context, q pgx.Tx, issuer string, accountID uuid.UUID) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM identity.user_profiles
		WHERE oidc_issuer = $1 AND oidc_subject = $2 AND status IN ('SUSPENDED', 'DEACTIVATED', 'DELETED'))`
	var blocked bool
	var err error
	if q != nil {
		err = q.QueryRow(ctx, query, issuer, accountID.String()).Scan(&blocked)
	} else {
		err = s.pool.QueryRow(ctx, query, issuer, accountID.String()).Scan(&blocked)
	}
	if err != nil {
		return false, fmt.Errorf("localauth: profile status: %w", err)
	}
	return blocked, nil
}

// rotate exchanges oldHash for newHash. Reusing a token that was rotated more
// than refreshRaceGrace ago revokes the whole family (errRefreshUsed). Inside
// the grace window (two BFF requests refreshing at once) one sibling token is
// issued instead, so a legitimate race does not sign the user out; a second
// sibling is refused. A family older than maxFamilyAge, or one whose profile
// is suspended, deactivated or deleted, no longer rotates.
func (s *Store) rotate(ctx context.Context, issuer string, oldHash, newHash []byte, now time.Time, ttl time.Duration) (accountID, family uuid.UUID, authTime time.Time, err error) {
	reused := false
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var id uuid.UUID
		var expires time.Time
		var rotated, revoked *time.Time
		var status string
		err := tx.QueryRow(ctx, `SELECT r.id, r.account_id, r.family_id, r.auth_time, r.expires_at, r.rotated_at, r.revoked_at, a.status
			FROM identity.auth_refresh_tokens r JOIN identity.auth_accounts a ON a.id = r.account_id
			WHERE r.token_hash = $1 FOR UPDATE OF r`, oldHash).
			Scan(&id, &accountID, &family, &authTime, &expires, &rotated, &revoked, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRefreshBad
		}
		if err != nil {
			return fmt.Errorf("localauth: load refresh: %w", err)
		}
		if revoked != nil || !now.Before(expires) || status != "ACTIVE" || now.Sub(authTime) > maxFamilyAge {
			return errRefreshBad
		}
		blocked, err := s.profileBlocked(ctx, tx, issuer, accountID)
		if err != nil {
			return err
		}
		if blocked {
			return errRefreshBad
		}
		if rotated != nil && now.Sub(*rotated) > refreshRaceGrace {
			reused = true
			_, err := tx.Exec(ctx, `UPDATE identity.auth_refresh_tokens SET revoked_at = $2, revoke_reason = 'REUSE'
				WHERE family_id = $1 AND revoked_at IS NULL`, family, now)
			return err // commit the revocation
		}
		if rotated == nil {
			if _, err := tx.Exec(ctx, `UPDATE identity.auth_refresh_tokens SET rotated_at = $2 WHERE id = $1`, id, now); err != nil {
				return fmt.Errorf("localauth: mark rotated: %w", err)
			}
		} else {
			// Inside the grace window: the successor exists; allow one sibling only.
			var issued int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM identity.auth_refresh_tokens
				WHERE family_id = $1 AND issued_at >= $2 AND id <> $3`, family, *rotated, id).Scan(&issued); err != nil {
				return fmt.Errorf("localauth: count siblings: %w", err)
			}
			if issued >= 2 {
				return errRefreshBad
			}
		}
		expiresAt := now.Add(ttl)
		if limit := authTime.Add(maxFamilyAge); expiresAt.After(limit) {
			expiresAt = limit
		}
		return insertRefresh(ctx, tx, accountID, family, newHash, authTime, now, expiresAt)
	})
	if err == nil && reused {
		return uuid.Nil, uuid.Nil, time.Time{}, errRefreshUsed
	}
	return accountID, family, authTime, err
}

// revokeFamily ends the family of hash. Unknown hashes are a no-op.
func (s *Store) revokeFamily(ctx context.Context, hash []byte, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE identity.auth_refresh_tokens SET revoked_at = $2, revoke_reason = 'LOGOUT'
		WHERE family_id = (SELECT family_id FROM identity.auth_refresh_tokens WHERE token_hash = $1)
		  AND revoked_at IS NULL`, hash, now)
	return err
}

// linkGoogle returns the account linked to the Google subject. Otherwise it
// links the account owning the same (Google-verified) email, or creates one.
// Linking an account whose email was never verified clears its password: a
// stranger who registered that email first must not keep a way in.
func (s *Store) linkGoogle(ctx context.Context, sub, email string, now time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `SELECT a.id, a.status FROM identity.auth_external_identities e
			JOIN identity.auth_accounts a ON a.id = e.account_id
			WHERE e.provider = 'google' AND e.provider_subject = $1`, sub).Scan(&id, &status)
		if err == nil {
			if status != "ACTIVE" {
				return errNoAccount
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("localauth: find link: %w", err)
		}
		a, err := scanAccount(tx.QueryRow(ctx,
			`SELECT `+accountCols+` FROM identity.auth_accounts WHERE email_normalized = $1 FOR UPDATE`, email))
		switch {
		case err == nil:
			if a.Status != "ACTIVE" {
				return errNoAccount
			}
			id = a.ID
			if a.VerifiedAt == nil {
				if _, err := tx.Exec(ctx, `UPDATE identity.auth_accounts
					SET password_hash = NULL, email_verified_at = $2, updated_at = $2, version = version + 1
					WHERE id = $1`, id, now); err != nil {
					return fmt.Errorf("localauth: claim unverified: %w", err)
				}
				if err := revokeAccount(ctx, tx, id, "PASSWORD_CHANGED", now); err != nil {
					return err
				}
			}
		case errors.Is(err, errNoAccount):
			id, err = uuid.NewV7()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO identity.auth_accounts
				(id, email, email_normalized, email_verified_at, created_at, updated_at)
				VALUES ($1, $2, $2, $3, $3, $3)`, id, email, now); err != nil {
				return fmt.Errorf("localauth: create google account: %w", err)
			}
		default:
			return fmt.Errorf("localauth: lock account: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO identity.auth_external_identities
			(provider, provider_subject, account_id, email, created_at) VALUES ('google', $1, $2, $3, $4)`,
			sub, id, email, now); err != nil {
			return fmt.Errorf("localauth: link google: %w", err)
		}
		return nil
	})
	return id, err
}
