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
	maxCodeAttempts  = 5
	codeTTL          = 15 * time.Minute
	codeResendGap    = 60 * time.Second
	maxFailedLogins  = 10
	lockDuration     = 15 * time.Minute
	refreshRaceGrace = 30 * time.Second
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
// retries sign-up). taken=true when a verified account already owns the email.
// binding is SHA-256 of the registration ticket: only this registration's
// client can verify the new code, so a second registrant (who may be an
// attacker) cannot have the inbox owner verify the attacker's password.
// Re-registering inside codeResendGap is refused (errThrottled) before the
// password changes, so register cannot be used to mail-bomb an address.
func (s *Store) registerPending(ctx context.Context, email, norm, hash string, codeHash, binding []byte, now time.Time) (id uuid.UUID, taken bool, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := scanAccount(tx.QueryRow(ctx,
			`SELECT `+accountCols+` FROM identity.auth_accounts WHERE email_normalized = $1 FOR UPDATE`, norm))
		switch {
		case err == nil && a.VerifiedAt != nil:
			taken = true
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
	return id, taken, err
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

// throttleCode refuses a new code while the newest open one is younger than codeResendGap.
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

// loginFailed counts a wrong password; the 10th failure locks the account for 15 minutes.
func (s *Store) loginFailed(ctx context.Context, accountID uuid.UUID, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE identity.auth_accounts SET
		locked_until  = CASE WHEN failed_logins + 1 >= $2 THEN $3::timestamptz ELSE locked_until END,
		failed_logins = CASE WHEN failed_logins + 1 >= $2 THEN 0 ELSE failed_logins + 1 END
		WHERE id = $1`, accountID, maxFailedLogins, now.Add(lockDuration))
	return err
}

func (s *Store) loginSucceeded(ctx context.Context, accountID uuid.UUID) error {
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

func (s *Store) newFamily(ctx context.Context, accountID uuid.UUID, hash []byte, authTime, now, expires time.Time) error {
	family, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return insertRefresh(ctx, s.pool, accountID, family, hash, authTime, now, expires)
}

// rotate exchanges oldHash for newHash. Reusing a token that was rotated more
// than refreshRaceGrace ago revokes the whole family (errRefreshUsed). Inside
// the grace window (two BFF requests refreshing at once) a sibling token is
// issued instead, so a legitimate race does not sign the user out.
func (s *Store) rotate(ctx context.Context, oldHash, newHash []byte, now time.Time, ttl time.Duration) (accountID uuid.UUID, authTime time.Time, err error) {
	reused := false
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var id, family uuid.UUID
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
		if revoked != nil || !now.Before(expires) || status != "ACTIVE" {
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
		}
		return insertRefresh(ctx, tx, accountID, family, newHash, authTime, now, now.Add(ttl))
	})
	if err == nil && reused {
		return uuid.Nil, time.Time{}, errRefreshUsed
	}
	return accountID, authTime, err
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
