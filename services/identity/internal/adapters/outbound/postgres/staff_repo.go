package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// opsAuditRetention matches the trigger of migration 00016 (365 days).
const opsAuditRetention = 365

// StaffRepo is the staff realm (migrations 00015, 00016). pgx throughout:
// nearly every write is a guarded update whose row count decides the outcome,
// and each one writes its audit row in the same transaction.
type StaffRepo struct{ db *DB }

// NewStaffRepo wraps the shared pool.
func NewStaffRepo(db *DB) *StaffRepo { return &StaffRepo{db: db} }

var _ ports.StaffStore = (*StaffRepo)(nil)

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// inTx runs fn in a transaction, again when PostgreSQL chose it as a deadlock
// victim: staff flows lock accounts, factors and sessions in different orders.
// fn must be safe to run again.
func (r *StaffRepo) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	for attempt := 1; ; attempt++ {
		err := r.tryTx(ctx, fn)
		var pe *pgconn.PgError
		if attempt < 3 && errors.As(err, &pe) && pe.Code == "40P01" {
			continue
		}
		return err
	}
}

func (r *StaffRepo) tryTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.db.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("postgres: staff: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const staffCols = `id, email, display_name, status, password_hash, locked_until, linked_user_id, last_login_at, version`

func scanStaff(row pgx.Row) (staff.Account, error) {
	var a staff.Account
	var st string
	err := row.Scan(&a.ID, &a.Email, &a.DisplayName, &st, &a.PasswordHash, &a.LockedUntil, &a.LinkedUserID, &a.LastLoginAt, &a.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return staff.Account{}, ports.ErrStaffNotFound
	}
	if err != nil {
		return staff.Account{}, fmt.Errorf("postgres: staff: scan: %w", err)
	}
	a.Status = staff.Status(st)
	return a, nil
}

// ByEmail finds a staff member by normalized email.
func (r *StaffRepo) ByEmail(ctx context.Context, norm string) (staff.Account, error) {
	return scanStaff(r.db.Pool.QueryRow(ctx, `SELECT `+staffCols+` FROM identity.staff_accounts WHERE email_normalized = $1`, norm))
}

// ByID finds a staff member.
func (r *StaffRepo) ByID(ctx context.Context, id uuid.UUID) (staff.Account, error) {
	return scanStaff(r.db.Pool.QueryRow(ctx, `SELECT `+staffCols+` FROM identity.staff_accounts WHERE id = $1`, id))
}

// LoginAllowed mirrors localauth's user gate: a source is refused once it
// has staff.MaxSourceFailures in the window, or any failure in the window
// while the account is locked. Other sources may still try.
func (r *StaffRepo) LoginAllowed(ctx context.Context, acc staff.Account, source []byte, now time.Time) (bool, error) {
	var failures int
	var windowStart time.Time
	var lockedUntil *time.Time
	err := r.db.Pool.QueryRow(ctx, `SELECT failures, window_start, locked_until FROM identity.staff_login_failures
		WHERE staff_id = $1 AND source_hash = $2`, acc.ID, source).Scan(&failures, &windowStart, &lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("postgres: staff: login gate: %w", err)
	}
	if lockedUntil != nil && now.Before(*lockedUntil) {
		return false, nil
	}
	inWindow := now.Sub(windowStart) < staff.FailureWindow
	return !(acc.Locked(now) && inWindow && failures > 0), nil
}

// RecordFailure counts a wrong password or code for the source and the
// account and writes the audit row, in one transaction.
func (r *StaffRepo) RecordFailure(ctx context.Context, acc staff.Account, source []byte, now time.Time, audit staff.AuditEntry) error {
	limit := staff.MaxSourceFailures
	if acc.Locked(now) {
		limit = 1
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO identity.staff_login_failures AS f (staff_id, source_hash, failures, window_start, locked_until)
			VALUES ($1, $2, 1, $3, CASE WHEN 1 >= $4 THEN $5::timestamptz END)
			ON CONFLICT (staff_id, source_hash) DO UPDATE SET
			    failures     = CASE WHEN f.window_start < $6 THEN 1 ELSE f.failures + 1 END,
			    window_start = CASE WHEN f.window_start < $6 THEN $3 ELSE f.window_start END,
			    locked_until = CASE WHEN (CASE WHEN f.window_start < $6 THEN 1 ELSE f.failures + 1 END) >= $4
			                        THEN $5::timestamptz ELSE f.locked_until END`,
			acc.ID, source, now, limit, now.Add(staff.LockDuration), now.Add(-staff.FailureWindow)); err != nil {
			return fmt.Errorf("postgres: staff: source failure: %w", err)
		}
		var n int
		var start *time.Time
		err := tx.QueryRow(ctx, `SELECT failed_attempts, failure_window_start FROM identity.staff_accounts WHERE id = $1 FOR UPDATE`, acc.ID).Scan(&n, &start)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrStaffNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: staff: failure: %w", err)
		}
		if start == nil || now.Sub(*start) >= staff.FailureWindow {
			n, start = 0, &now
		}
		n++
		var locked *time.Time
		if n >= staff.MaxFailures {
			until := now.Add(staff.LockDuration)
			locked = &until
			n, start = 0, nil
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.staff_accounts
			SET failed_attempts = $2, failure_window_start = $3, locked_until = COALESCE($4, locked_until), updated_at = $5
			WHERE id = $1`, acc.ID, n, start, locked, now); err != nil {
			return fmt.Errorf("postgres: staff: failure: %w", err)
		}
		if locked != nil {
			audit.Details = mergeDetails(audit.Details, map[string]any{"locked": true})
		}
		return insertAudit(ctx, tx, audit)
	})
}

func mergeDetails(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// ActiveRoles lists the live roles of a staff member.
func (r *StaffRepo) ActiveRoles(ctx context.Context, id uuid.UUID, now time.Time) ([]string, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT role FROM identity.staff_role_assignments
		WHERE staff_id = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > $2) ORDER BY role`, id, now)
	if err != nil {
		return nil, fmt.Errorf("postgres: staff: roles: %w", err)
	}
	roles, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("postgres: staff: roles: %w", err)
	}
	return roles, nil
}

// IssueTicket voids the open tickets of the same purpose and inserts t.
func (r *StaffRepo) IssueTicket(ctx context.Context, t staff.Ticket, hash []byte, now time.Time) error {
	return r.inTx(ctx, func(tx pgx.Tx) error { return issueTicket(ctx, tx, t, hash, now) })
}

func issueTicket(ctx context.Context, tx pgx.Tx, t staff.Ticket, hash []byte, now time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE identity.staff_tickets SET consumed_at = $3
		WHERE staff_id = $1 AND purpose = $2 AND consumed_at IS NULL`, t.StaffID, t.Purpose, now); err != nil {
		return fmt.Errorf("postgres: staff: void tickets: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.staff_tickets (id, staff_id, purpose, ticket_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5)`, t.ID, t.StaffID, t.Purpose, hash, t.ExpiresAt); err != nil {
		return fmt.Errorf("postgres: staff: ticket: %w", err)
	}
	return nil
}

// Ticket finds an open, unexpired ticket.
func (r *StaffRepo) Ticket(ctx context.Context, purpose string, hash []byte, now time.Time) (staff.Ticket, error) {
	var t staff.Ticket
	err := r.db.Pool.QueryRow(ctx, `SELECT id, staff_id, purpose, attempts, expires_at FROM identity.staff_tickets
		WHERE ticket_hash = $1 AND purpose = $2 AND consumed_at IS NULL AND expires_at > $3`, hash, purpose, now).
		Scan(&t.ID, &t.StaffID, &t.Purpose, &t.Attempts, &t.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return staff.Ticket{}, ports.ErrStaffNotFound
	}
	if err != nil {
		return staff.Ticket{}, fmt.Errorf("postgres: staff: ticket: %w", err)
	}
	return t, nil
}

// ReserveTicketGuess counts a guess before the code is checked.
func (r *StaffRepo) ReserveTicketGuess(ctx context.Context, purpose string, hash []byte, now time.Time) (staff.Ticket, error) {
	var t staff.Ticket
	err := r.db.Pool.QueryRow(ctx, `UPDATE identity.staff_tickets SET attempts = attempts + 1
		WHERE ticket_hash = $1 AND purpose = $2 AND consumed_at IS NULL AND expires_at > $3 AND attempts < $4
		RETURNING id, staff_id, purpose, attempts, expires_at`, hash, purpose, now, staff.MaxTicketGuesses).
		Scan(&t.ID, &t.StaffID, &t.Purpose, &t.Attempts, &t.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return staff.Ticket{}, ports.ErrStaffNotFound
	}
	if err != nil {
		return staff.Ticket{}, fmt.Errorf("postgres: staff: reserve guess: %w", err)
	}
	return t, nil
}

const factorCols = `id, staff_id, kind, secret_ciphertext, last_step, confirmed_at`

func scanFactor(row pgx.Row) (staff.Factor, error) {
	var f staff.Factor
	err := row.Scan(&f.ID, &f.StaffID, &f.Kind, &f.Sealed, &f.LastStep, &f.ConfirmedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return staff.Factor{}, ports.ErrStaffNotFound
	}
	if err != nil {
		return staff.Factor{}, fmt.Errorf("postgres: staff: factor: %w", err)
	}
	return f, nil
}

// TOTPFactor is the confirmed TOTP factor of a staff member.
func (r *StaffRepo) TOTPFactor(ctx context.Context, staffID uuid.UUID) (staff.Factor, error) {
	return scanFactor(r.db.Pool.QueryRow(ctx, `SELECT `+factorCols+` FROM identity.staff_mfa_factors
		WHERE staff_id = $1 AND kind = 'TOTP' AND revoked_at IS NULL AND confirmed_at IS NOT NULL`, staffID))
}

// PendingFactor is the unconfirmed TOTP factor of an enrolment.
func (r *StaffRepo) PendingFactor(ctx context.Context, staffID uuid.UUID) (staff.Factor, error) {
	return scanFactor(r.db.Pool.QueryRow(ctx, `SELECT `+factorCols+` FROM identity.staff_mfa_factors
		WHERE staff_id = $1 AND kind = 'TOTP' AND revoked_at IS NULL AND confirmed_at IS NULL`, staffID))
}

// HasRecoveryCode reports whether an unused code with this MAC exists.
func (r *StaffRepo) HasRecoveryCode(ctx context.Context, staffID uuid.UUID, hash []byte) (bool, error) {
	var ok bool
	err := r.db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM identity.staff_recovery_codes
		WHERE staff_id = $1 AND code_hash = $2 AND used_at IS NULL)`, staffID, hash).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("postgres: staff: recovery: %w", err)
	}
	return ok, nil
}

// consumeTicket spends an open ticket of purpose within its guesses and
// returns its staff member.
func consumeTicket(ctx context.Context, tx pgx.Tx, id uuid.UUID, purpose string, now time.Time) (uuid.UUID, error) {
	var staffID uuid.UUID
	err := tx.QueryRow(ctx, `UPDATE identity.staff_tickets SET consumed_at = $2
		WHERE id = $1 AND purpose = $3 AND consumed_at IS NULL AND expires_at > $2 AND attempts <= $4
		RETURNING staff_id`, id, now, purpose, staff.MaxTicketGuesses).Scan(&staffID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ports.ErrStaffConflict
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("postgres: staff: consume ticket: %w", err)
	}
	return staffID, nil
}

// applyProof accepts the TOTP step or spends the recovery code of staffID.
func applyProof(ctx context.Context, tx pgx.Tx, staffID uuid.UUID, p ports.Proof, now time.Time) error {
	if p.RecoveryHash != nil {
		tag, err := tx.Exec(ctx, `UPDATE identity.staff_recovery_codes SET used_at = $3
			WHERE staff_id = $1 AND code_hash = $2 AND used_at IS NULL`, staffID, p.RecoveryHash, now)
		if err != nil {
			return fmt.Errorf("postgres: staff: recovery: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrStaffConflict
		}
		return nil
	}
	if p.FactorID == nil || p.Step == nil {
		return ports.ErrStaffConflict
	}
	return acceptStep(ctx, tx, staffID, *p.FactorID, *p.Step, now)
}

// acceptStep records a TOTP step; a step at or below last_step is a replay.
func acceptStep(ctx context.Context, tx pgx.Tx, staffID, factorID uuid.UUID, step int64, now time.Time) error {
	tag, err := tx.Exec(ctx, `UPDATE identity.staff_mfa_factors SET last_step = $2, last_used_at = $3
		WHERE id = $1 AND staff_id = $4 AND revoked_at IS NULL AND confirmed_at IS NOT NULL
		  AND (last_step IS NULL OR last_step < $2)`, factorID, step, now, staffID)
	if err != nil {
		return fmt.Errorf("postgres: staff: totp step: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ports.ErrStaffConflict
	}
	return nil
}

// StartSession turns a verified MFA ticket into an ops session.
func (r *StaffRepo) StartSession(ctx context.Context, ticketID uuid.UUID, p ports.Proof, s ports.NewSession, source []byte, audit staff.AuditEntry) error {
	ss := s.Session
	return r.inTx(ctx, func(tx pgx.Tx) error {
		owner, err := consumeTicket(ctx, tx, ticketID, staff.TicketMFALogin, ss.CreatedAt)
		if err != nil {
			return err
		}
		if owner != ss.StaffID {
			return ports.ErrStaffConflict
		}
		if err := applyProof(ctx, tx, ss.StaffID, p, ss.CreatedAt); err != nil {
			return err
		}
		// Guarded: a staff member suspended since the password step gets no session.
		tag, err := tx.Exec(ctx, `UPDATE identity.staff_accounts
			SET failed_attempts = 0, failure_window_start = NULL, locked_until = NULL, last_login_at = $2, updated_at = $2
			WHERE id = $1 AND status = 'ACTIVE'`, ss.StaffID, ss.CreatedAt)
		if err != nil {
			return fmt.Errorf("postgres: staff: login: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrStaffConflict
		}
		if _, err := tx.Exec(ctx, `DELETE FROM identity.staff_login_failures WHERE staff_id = $1 AND source_hash = $2`,
			ss.StaffID, source); err != nil {
			return fmt.Errorf("postgres: staff: clear source failures: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO identity.ops_sessions
			(id, staff_id, handle_hash, created_at, last_seen_at, expires_at, mfa_at, auth_time, amr, ip_hash, ua_hash)
			VALUES ($1, $2, $3, $4, $4, $5, $6, $7, $8, $9, $10)`,
			ss.ID, ss.StaffID, s.HandleHash, ss.CreatedAt, ss.ExpiresAt, ss.MFAAt, ss.AuthTime, ss.AMR, s.IPHash, s.UAHash); err != nil {
			return fmt.Errorf("postgres: staff: session: %w", err)
		}
		return insertAudit(ctx, tx, audit)
	})
}

const sessionCols = `id, staff_id, created_at, last_seen_at, expires_at, mfa_at, auth_time, amr, revoked_at, COALESCE(revoke_reason, '')`

func scanSession(row pgx.Row) (staff.Session, error) {
	var s staff.Session
	err := row.Scan(&s.ID, &s.StaffID, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &s.MFAAt, &s.AuthTime, &s.AMR, &s.RevokedAt, &s.RevokeReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return staff.Session{}, ports.ErrStaffNotFound
	}
	if err != nil {
		return staff.Session{}, fmt.Errorf("postgres: staff: session: %w", err)
	}
	return s, nil
}

// SessionByHandle finds a session by the SHA-256 of its handle.
func (r *StaffRepo) SessionByHandle(ctx context.Context, hash []byte) (staff.Session, error) {
	return scanSession(r.db.Pool.QueryRow(ctx, `SELECT `+sessionCols+` FROM identity.ops_sessions WHERE handle_hash = $1`, hash))
}

// SessionByID finds a session.
func (r *StaffRepo) SessionByID(ctx context.Context, id uuid.UUID) (staff.Session, error) {
	return scanSession(r.db.Pool.QueryRow(ctx, `SELECT `+sessionCols+` FROM identity.ops_sessions WHERE id = $1`, id))
}

// TouchSession moves last_seen_at, at most once per staff.TouchEvery.
func (r *StaffRepo) TouchSession(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE identity.ops_sessions SET last_seen_at = $2
		WHERE id = $1 AND revoked_at IS NULL AND last_seen_at < $3`, id, now, now.Add(-staff.TouchEvery))
	if err != nil {
		return fmt.Errorf("postgres: staff: touch: %w", err)
	}
	return nil
}

// ReserveStepUp counts a step-up guess before the code is checked.
func (r *StaffRepo) ReserveStepUp(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE identity.ops_sessions SET stepup_failures = stepup_failures + 1
		WHERE id = $1 AND revoked_at IS NULL AND stepup_failures < $2`, sessionID, staff.MaxStepUpFailures)
	if err != nil {
		return false, fmt.Errorf("postgres: staff: reserve step-up: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// StepUp refreshes mfa_at of a live session and clears its step-up guesses.
func (r *StaffRepo) StepUp(ctx context.Context, sessionID uuid.UUID, p ports.Proof, now time.Time, audit staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		var staffID uuid.UUID
		err := tx.QueryRow(ctx, `UPDATE identity.ops_sessions SET mfa_at = $2, last_seen_at = $2, stepup_failures = 0
			WHERE id = $1 AND revoked_at IS NULL RETURNING staff_id`, sessionID, now).Scan(&staffID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrStaffConflict
		}
		if err != nil {
			return fmt.Errorf("postgres: staff: step-up: %w", err)
		}
		if err := applyProof(ctx, tx, staffID, p, now); err != nil {
			return err
		}
		return insertAudit(ctx, tx, audit)
	})
}

// StepUpMiss revokes a session whose step-up guesses are used up.
func (r *StaffRepo) StepUpMiss(ctx context.Context, sessionID uuid.UUID, now time.Time) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE identity.ops_sessions SET revoked_at = $2, revoke_reason = $3
		WHERE id = $1 AND revoked_at IS NULL AND stepup_failures >= $4`, sessionID, now, staff.RevokeMFAFailed, staff.MaxStepUpFailures)
	if err != nil {
		return false, fmt.Errorf("postgres: staff: step-up miss: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// RevokeSession revokes one session (idempotent).
func (r *StaffRepo) RevokeSession(ctx context.Context, id uuid.UUID, reason string, now time.Time, audit *staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE identity.ops_sessions SET revoked_at = $2, revoke_reason = $3
			WHERE id = $1 AND revoked_at IS NULL`, id, now, reason)
		if err != nil {
			return fmt.Errorf("postgres: staff: revoke: %w", err)
		}
		if tag.RowsAffected() == 0 || audit == nil {
			return nil
		}
		return insertAudit(ctx, tx, *audit)
	})
}

// AcceptInvite redeems an INVITE ticket: it sets the password of an invited
// account, or starts again after an MFA reset (the password is kept when
// e.PasswordHash is nil: a restart, whose password the caller checked) and
// starts enrolment. The invitation stays open until ConfirmEnrolment.
func (r *StaffRepo) AcceptInvite(ctx context.Context, inviteTicketID uuid.UUID, e ports.Enrolment, now time.Time, audit staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		var one int
		err := tx.QueryRow(ctx, `SELECT 1 FROM identity.staff_tickets
			WHERE id = $1 AND staff_id = $2 AND purpose = 'INVITE' AND consumed_at IS NULL AND expires_at > $3 FOR UPDATE`,
			inviteTicketID, e.StaffID, now).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrStaffConflict
		}
		if err != nil {
			return fmt.Errorf("postgres: staff: invite ticket: %w", err)
		}
		tag, err := tx.Exec(ctx, `UPDATE identity.staff_accounts
			SET password_hash = COALESCE($2, password_hash),
			    password_changed_at = CASE WHEN $2::text IS NULL THEN password_changed_at ELSE $3 END,
			    updated_at = $3, version = version + 1
			WHERE id = $1 AND (status = 'INVITED' OR (status = 'ACTIVE' AND $2::text IS NULL))
			  AND ($2::text IS NOT NULL OR password_hash IS NOT NULL)`, e.StaffID, e.PasswordHash, now)
		if err != nil {
			return fmt.Errorf("postgres: staff: accept invite: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrStaffConflict
		}
		if err := startEnrolment(ctx, tx, e, now); err != nil {
			return err
		}
		return insertAudit(ctx, tx, audit)
	})
}

func startEnrolment(ctx context.Context, tx pgx.Tx, e ports.Enrolment, now time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE identity.staff_mfa_factors SET revoked_at = $2
		WHERE staff_id = $1 AND kind = 'TOTP' AND revoked_at IS NULL AND confirmed_at IS NULL`, e.StaffID, now); err != nil {
		return fmt.Errorf("postgres: staff: void pending factor: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.staff_mfa_factors (id, staff_id, kind, secret_ciphertext, label, created_at)
		VALUES ($1, $2, 'TOTP', $3, 'authenticator', $4)`, e.Factor.ID, e.StaffID, e.Factor.Sealed, now); err != nil {
		if isUnique(err) {
			return ports.ErrStaffConflict // a confirmed factor exists: reset MFA first
		}
		return fmt.Errorf("postgres: staff: factor: %w", err)
	}
	return issueTicket(ctx, tx, staff.Ticket{ID: uuid.Must(uuid.NewV7()), StaffID: e.StaffID, Purpose: staff.TicketEnrol, ExpiresAt: e.ExpiresAt}, e.TicketHash, now)
}

// ConfirmEnrolment confirms the factor, replaces recovery codes and activates the account.
func (r *StaffRepo) ConfirmEnrolment(ctx context.Context, ticketID, factorID uuid.UUID, step int64, recovery [][]byte, now time.Time, audit staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		staffID, err := consumeTicket(ctx, tx, ticketID, staff.TicketEnrol, now)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE identity.staff_mfa_factors SET confirmed_at = $2, last_step = $3, last_used_at = $2
			WHERE id = $1 AND staff_id = $4 AND confirmed_at IS NULL AND revoked_at IS NULL`, factorID, now, step, staffID)
		if err == nil && tag.RowsAffected() != 1 {
			return ports.ErrStaffConflict
		}
		if err != nil {
			return fmt.Errorf("postgres: staff: confirm factor: %w", err)
		}
		// The invitation is spent once the account is enrolled.
		if _, err := tx.Exec(ctx, `UPDATE identity.staff_tickets SET consumed_at = $2
			WHERE staff_id = $1 AND purpose = 'INVITE' AND consumed_at IS NULL`, staffID, now); err != nil {
			return fmt.Errorf("postgres: staff: spend invite: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.staff_recovery_codes SET used_at = $2 WHERE staff_id = $1 AND used_at IS NULL`, staffID, now); err != nil {
			return fmt.Errorf("postgres: staff: void codes: %w", err)
		}
		for _, h := range recovery {
			if _, err := tx.Exec(ctx, `INSERT INTO identity.staff_recovery_codes (id, staff_id, code_hash, created_at) VALUES ($1, $2, $3, $4)`,
				uuid.Must(uuid.NewV7()), staffID, h, now); err != nil {
				return fmt.Errorf("postgres: staff: recovery code: %w", err)
			}
		}
		tag, err = tx.Exec(ctx, `UPDATE identity.staff_accounts SET status = 'ACTIVE', updated_at = $2, version = version + 1
			WHERE id = $1 AND status IN ('INVITED', 'ACTIVE') AND password_hash IS NOT NULL`, staffID, now)
		if err != nil {
			return fmt.Errorf("postgres: staff: activate: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrStaffConflict
		}
		return insertAudit(ctx, tx, audit)
	})
}

// bootstrapLock serializes bootstraps (pg_advisory_xact_lock key).
const bootstrapLock = 0x0b5_0001

// Bootstrap creates an invited PLATFORM_ADMIN while fewer than max live ones exist.
func (r *StaffRepo) Bootstrap(ctx context.Context, in ports.Invite, max int, now time.Time, audit staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, bootstrapLock); err != nil {
			return fmt.Errorf("postgres: staff: bootstrap lock: %w", err)
		}
		var n int
		// A live admin is an unrevoked assignment of an ACTIVE account, or of an
		// INVITED one whose invitation is still open: repeated bootstraps cannot
		// mint unlimited invitations, and lapsed invitations do not close
		// bootstrap for good. Other paths that grant PLATFORM_ADMIN must take
		// the same advisory lock.
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM identity.staff_role_assignments ra
			JOIN identity.staff_accounts sa ON sa.id = ra.staff_id
			WHERE ra.role = 'PLATFORM_ADMIN' AND ra.revoked_at IS NULL AND (ra.expires_at IS NULL OR ra.expires_at > $1)
			  AND (sa.status = 'ACTIVE' OR (sa.status = 'INVITED' AND EXISTS (
			      SELECT 1 FROM identity.staff_tickets t
			      WHERE t.staff_id = sa.id AND t.purpose = 'INVITE' AND t.consumed_at IS NULL AND t.expires_at > $1)))`, now).Scan(&n); err != nil {
			return fmt.Errorf("postgres: staff: count admins: %w", err)
		}
		if n >= max {
			return ports.ErrBootstrapClosed
		}
		if err := insertInvite(ctx, tx, in, now); err != nil {
			return err
		}
		return insertAudit(ctx, tx, audit)
	})
}

func insertInvite(ctx context.Context, tx pgx.Tx, in ports.Invite, now time.Time) error {
	a := in.Account
	if _, err := tx.Exec(ctx, `INSERT INTO identity.staff_accounts (id, email, email_normalized, display_name, status, linked_user_id)
		VALUES ($1, $2, $3, $4, 'INVITED', $5)`, a.ID, in.Email, in.EmailNorm, a.DisplayName, a.LinkedUserID); err != nil {
		if isUnique(err) {
			return ports.ErrStaffConflict // email or linked user account already has a staff account
		}
		return fmt.Errorf("postgres: staff: invite: %w", err)
	}
	for _, role := range in.Roles {
		if _, err := tx.Exec(ctx, `INSERT INTO identity.staff_role_assignments (id, staff_id, role, granted_by, approval_id)
			VALUES ($1, $2, $3, $4, $5)`, uuid.Must(uuid.NewV7()), a.ID, role, in.GrantedBy, in.ApprovalID); err != nil {
			return fmt.Errorf("postgres: staff: role: %w", err)
		}
	}
	return issueTicket(ctx, tx, staff.Ticket{ID: uuid.Must(uuid.NewV7()), StaffID: a.ID, Purpose: staff.TicketInvite, ExpiresAt: in.ExpiresAt}, in.TicketHash, now)
}

// AppendAudit writes one audit row on its own (DENIED and FAILED outcomes).
func (r *StaffRepo) AppendAudit(ctx context.Context, e staff.AuditEntry) error {
	return insertAudit(ctx, r.db.Pool, e)
}

// ExpireAudit deletes up to batch rows older than the retention.
func (r *StaffRepo) ExpireAudit(ctx context.Context, batch int) (int64, error) {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM identity.ops_audit WHERE id IN (
		SELECT id FROM identity.ops_audit WHERE at < now() - make_interval(days => $2) ORDER BY at LIMIT $1)`, batch, opsAuditRetention)
	if err != nil {
		return 0, fmt.Errorf("postgres: staff: expire audit: %w", err)
	}
	return tag.RowsAffected(), nil
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func insertAudit(ctx context.Context, q execer, e staff.AuditEntry) error {
	details := []byte("{}")
	if len(e.Details) > 0 {
		b, err := json.Marshal(e.Details)
		if err != nil {
			return fmt.Errorf("postgres: staff: audit details: %w", err)
		}
		details = b
	}
	_, err := q.Exec(ctx, `INSERT INTO identity.ops_audit
		(id, actor_type, actor_id, ops_session_id, action, target_type, target_id, reason_code, reason_note,
		 case_id, approval_id, idempotency_key, request_id, correlation_id, policy_version, outcome, denied_reason, details)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		e.ID, e.ActorType, e.ActorID, e.OpsSessionID, e.Action, e.TargetType, nullStr(e.TargetID), nullStr(e.ReasonCode),
		nullStr(e.ReasonNote), e.CaseID, e.ApprovalID, nullStr(e.IdempotencyKey), nullStr(clip(e.RequestID, 64)),
		nullStr(clip(e.CorrelationID, 64)), e.PolicyVersion, e.Outcome, nullStr(e.DeniedReason), details)
	if err != nil {
		return fmt.Errorf("postgres: staff: audit: %w", err)
	}
	return nil
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
