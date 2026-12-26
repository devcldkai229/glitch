package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var _ ports.StaffAdminStore = (*StaffRepo)(nil)

// ListStaff is a keyset page by id. Staff accounts are few; the roles and
// factors of the page come in two batched queries (no N+1).
func (r *StaffRepo) ListStaff(ctx context.Context, status, role string, after *uuid.UUID, limit int) ([]ports.StaffSummary, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT `+staffCols+` FROM identity.staff_accounts sa
		WHERE ($1 = '' OR sa.status = $1)
		  AND ($2 = '' OR EXISTS (SELECT 1 FROM identity.staff_role_assignments ra
		                         WHERE ra.staff_id = sa.id AND ra.role = $2 AND ra.revoked_at IS NULL
		                           AND (ra.expires_at IS NULL OR ra.expires_at > now())))
		  AND ($3::uuid IS NULL OR sa.id > $3)
		ORDER BY sa.id LIMIT $4`, status, role, after, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: staff: list: %w", err)
	}
	var accs []staff.Account
	for rows.Next() {
		a, err := scanStaff(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		accs = append(accs, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: staff: list: %w", err)
	}
	ids := make([]uuid.UUID, len(accs))
	for i, a := range accs {
		ids[i] = a.ID
	}
	roles, err := r.roleGrants(ctx, ids, true, 0)
	if err != nil {
		return nil, err
	}
	mfa, err := r.factorKinds(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]ports.StaffSummary, len(accs))
	for i, a := range accs {
		out[i] = ports.StaffSummary{Account: a, Roles: roles[a.ID], MFA: mfa[a.ID]}
	}
	return out, nil
}

// StaffDetail is one staff member with the role history (newest first).
func (r *StaffRepo) StaffDetail(ctx context.Context, id uuid.UUID) (ports.StaffSummary, error) {
	a, err := r.ByID(ctx, id)
	if err != nil {
		return ports.StaffSummary{}, err
	}
	roles, err := r.roleGrants(ctx, []uuid.UUID{id}, false, 100)
	if err != nil {
		return ports.StaffSummary{}, err
	}
	mfa, err := r.factorKinds(ctx, []uuid.UUID{id})
	if err != nil {
		return ports.StaffSummary{}, err
	}
	return ports.StaffSummary{Account: a, Roles: roles[id], MFA: mfa[id]}, nil
}

func (r *StaffRepo) roleGrants(ctx context.Context, ids []uuid.UUID, liveOnly bool, limit int) (map[uuid.UUID][]ports.RoleGrant, error) {
	out := map[uuid.UUID][]ports.RoleGrant{}
	if len(ids) == 0 {
		return out, nil
	}
	if limit <= 0 {
		limit = 10000
	}
	rows, err := r.db.Pool.Query(ctx, `SELECT staff_id, role, created_at, expires_at, revoked_at, granted_by
		FROM identity.staff_role_assignments
		WHERE staff_id = ANY($1) AND (NOT $2 OR revoked_at IS NULL)
		ORDER BY staff_id, created_at DESC LIMIT $3`, ids, liveOnly, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: staff: roles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sid uuid.UUID
		var g ports.RoleGrant
		if err := rows.Scan(&sid, &g.Role, &g.GrantedAt, &g.ExpiresAt, &g.RevokedAt, &g.GrantedBy); err != nil {
			return nil, fmt.Errorf("postgres: staff: roles: %w", err)
		}
		out[sid] = append(out[sid], g)
	}
	return out, rows.Err()
}

func (r *StaffRepo) factorKinds(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]string, error) {
	out := map[uuid.UUID][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.Pool.Query(ctx, `SELECT staff_id, kind FROM identity.staff_mfa_factors
		WHERE staff_id = ANY($1) AND revoked_at IS NULL AND confirmed_at IS NOT NULL ORDER BY staff_id, kind`, ids)
	if err != nil {
		return nil, fmt.Errorf("postgres: staff: factors: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sid uuid.UUID
		var kind string
		if err := rows.Scan(&sid, &kind); err != nil {
			return nil, fmt.Errorf("postgres: staff: factors: %w", err)
		}
		out[sid] = append(out[sid], kind)
	}
	return out, rows.Err()
}

// StaffSessions lists the sessions of a staff member, newest first.
func (r *StaffRepo) StaffSessions(ctx context.Context, id uuid.UUID, limit int) ([]staff.Session, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT `+sessionCols+` FROM identity.ops_sessions
		WHERE staff_id = $1 ORDER BY created_at DESC LIMIT $2`, id, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: staff: sessions: %w", err)
	}
	defer rows.Close()
	var out []staff.Session
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// adminLock serializes every change that can add or remove a live
// PLATFORM_ADMIN, with bootstrap (same advisory lock key).
func adminLock(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, bootstrapLock); err != nil {
		return fmt.Errorf("postgres: staff: admin lock: %w", err)
	}
	return nil
}

// requireActiveAdmin fails with ErrLastAdmin when no ACTIVE account holds a
// live PLATFORM_ADMIN assignment any more (checked inside the transaction).
func requireActiveAdmin(ctx context.Context, tx pgx.Tx, now time.Time) error {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM identity.staff_role_assignments ra
		JOIN identity.staff_accounts sa ON sa.id = ra.staff_id
		WHERE ra.role = 'PLATFORM_ADMIN' AND ra.revoked_at IS NULL AND (ra.expires_at IS NULL OR ra.expires_at > $1)
		  AND sa.status = 'ACTIVE'`, now).Scan(&n); err != nil {
		return fmt.Errorf("postgres: staff: count admins: %w", err)
	}
	if n == 0 {
		return ports.ErrLastAdmin
	}
	return nil
}

func revokeAllSessions(ctx context.Context, tx pgx.Tx, staffID uuid.UUID, reason string, now time.Time) (int, error) {
	tag, err := tx.Exec(ctx, `UPDATE identity.ops_sessions SET revoked_at = $2, revoke_reason = $3
		WHERE staff_id = $1 AND revoked_at IS NULL`, staffID, now, reason)
	if err != nil {
		return 0, fmt.Errorf("postgres: staff: revoke sessions: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// InviteStaff inserts an invited staff member under an approval.
func (r *StaffRepo) InviteStaff(ctx context.Context, in ports.Invite, by ports.ExecutedBy, now time.Time, audit staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if slices.Contains(in.Roles, "PLATFORM_ADMIN") {
			if err := adminLock(ctx, tx); err != nil {
				return err
			}
		}
		if err := insertInvite(ctx, tx, in, now); err != nil {
			return err
		}
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		return completeOwnApproval(ctx, tx, by, audit.ID, now)
	})
}

// ChangeRoles grants and revokes roles of one staff member.
func (r *StaffRepo) ChangeRoles(ctx context.Context, c ports.RoleChange, by ports.ExecutedBy, now time.Time, audit staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := adminLock(ctx, tx); err != nil {
			return err
		}
		var st string
		err := tx.QueryRow(ctx, `SELECT status FROM identity.staff_accounts WHERE id = $1 FOR UPDATE`, c.StaffID).Scan(&st)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrStaffNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: staff: roles: %w", err)
		}
		if staff.Status(st) == staff.StatusDisabled {
			return ports.ErrStaffConflict
		}
		// A re-grant ends the old assignment too, so the history keeps who
		// granted what, until when. The account lock serializes writers.
		if ended := slices.Concat(c.Revoke, c.Grant); len(ended) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE identity.staff_role_assignments SET revoked_at = $3, revoked_by = $4
				WHERE staff_id = $1 AND role = ANY($2) AND revoked_at IS NULL`, c.StaffID, ended, now, c.GrantedBy); err != nil {
				return fmt.Errorf("postgres: staff: revoke role: %w", err)
			}
		}
		for _, role := range c.Grant {
			if _, err := tx.Exec(ctx, `INSERT INTO identity.staff_role_assignments (id, staff_id, role, granted_by, approval_id, expires_at, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				uuid.Must(uuid.NewV7()), c.StaffID, role, c.GrantedBy, by.ApprovalID, c.ExpiresAt, now); err != nil {
				return fmt.Errorf("postgres: staff: grant role: %w", err)
			}
		}
		if slices.Contains(c.Revoke, "PLATFORM_ADMIN") {
			if err := requireActiveAdmin(ctx, tx, now); err != nil {
				return err
			}
		}
		if len(c.Revoke) > 0 {
			n, err := revokeAllSessions(ctx, tx, c.StaffID, staff.RevokeRoleRemoved, now)
			if err != nil {
				return err
			}
			audit.Details = mergeDetails(audit.Details, map[string]any{"sessions_revoked": n})
		}
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		return completeOwnApproval(ctx, tx, by, audit.ID, now)
	})
}

// SetStaffStatus moves a staff member's status.
func (r *StaffRepo) SetStaffStatus(ctx context.Context, id uuid.UUID, from, to staff.Status, by ports.ExecutedBy, now time.Time, audit staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := adminLock(ctx, tx); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE identity.staff_accounts SET status = $3, updated_at = $4, version = version + 1
			WHERE id = $1 AND status = $2`, id, string(from), string(to), now)
		if err != nil {
			return fmt.Errorf("postgres: staff: status: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrStaffConflict
		}
		if to == staff.StatusSuspended || to == staff.StatusDisabled {
			if err := requireActiveAdmin(ctx, tx, now); err != nil {
				return err
			}
			reason := staff.RevokeStaffSuspended
			if to == staff.StatusDisabled {
				reason = staff.RevokeStaffDisabled
			}
			if err := spendTickets(ctx, tx, id, now); err != nil {
				return err
			}
			n, err := revokeAllSessions(ctx, tx, id, reason, now)
			if err != nil {
				return err
			}
			audit.Details = mergeDetails(audit.Details, map[string]any{"sessions_revoked": n})
		}
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		return completeOwnApproval(ctx, tx, by, audit.ID, now)
	})
}

// EmergencyStop suspends an ACTIVE staff member, or withdraws an INVITED one,
// without an approval (identity-cli only; see staffsuspend.Store).
func (r *StaffRepo) EmergencyStop(ctx context.Context, id uuid.UUID, allowLast bool, now time.Time, audit staff.AuditEntry) (ports.EmergencyStop, error) {
	out := ports.EmergencyStop{StaffID: id}
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if err := adminLock(ctx, tx); err != nil {
			return err
		}
		var st string
		err := tx.QueryRow(ctx, `SELECT status FROM identity.staff_accounts WHERE id = $1 FOR UPDATE`, id).Scan(&st)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrStaffNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: staff: emergency stop: %w", err)
		}
		reason := staff.RevokeStaffSuspended
		switch staff.Status(st) {
		case staff.StatusActive:
			out.Status = staff.StatusSuspended
		case staff.StatusInvited:
			out.Status, reason = staff.StatusDisabled, staff.RevokeStaffDisabled
		default:
			return ports.ErrStaffConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.staff_accounts SET status = $2, updated_at = $3, version = version + 1
			WHERE id = $1`, id, string(out.Status), now); err != nil {
			return fmt.Errorf("postgres: staff: emergency stop: %w", err)
		}
		if !allowLast && staff.Status(st) == staff.StatusActive {
			if err := requireActiveAdmin(ctx, tx, now); err != nil {
				return err
			}
		}
		if err := spendTickets(ctx, tx, id, now); err != nil {
			return err
		}
		if out.SessionsRevoked, err = revokeAllSessions(ctx, tx, id, reason, now); err != nil {
			return err
		}
		// Requests of a compromised account must not wait for another admin to
		// approve them by mistake. Those it approved are already refused at
		// claim (the approver is rechecked).
		tag, err := tx.Exec(ctx, `UPDATE identity.ops_approvals SET status = 'CANCELLED', updated_at = $2, version = version + 1
			WHERE requester_id = $1 AND status = 'PENDING'`, id, now)
		if err != nil {
			return fmt.Errorf("postgres: staff: cancel approvals: %w", err)
		}
		out.ApprovalsCancelled = int(tag.RowsAffected())
		audit.Details = mergeDetails(audit.Details, map[string]any{
			"from": st, "to": string(out.Status), "sessions_revoked": out.SessionsRevoked, "approvals_cancelled": out.ApprovalsCancelled,
		})
		return insertAudit(ctx, tx, audit)
	})
	if err != nil {
		return ports.EmergencyStop{}, err
	}
	return out, nil
}

// ResetMFA removes the factors of a staff member and issues a ticket to
// enrol again.
func (r *StaffRepo) ResetMFA(ctx context.Context, id uuid.UUID, ticketHash []byte, expires time.Time, by ports.ExecutedBy, now time.Time, audit staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		var st string
		err := tx.QueryRow(ctx, `SELECT status FROM identity.staff_accounts WHERE id = $1 FOR UPDATE`, id).Scan(&st)
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.ErrStaffNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: staff: mfa reset: %w", err)
		}
		if s := staff.Status(st); s != staff.StatusActive && s != staff.StatusInvited {
			return ports.ErrStaffConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.staff_mfa_factors SET revoked_at = $2
			WHERE staff_id = $1 AND revoked_at IS NULL`, id, now); err != nil {
			return fmt.Errorf("postgres: staff: revoke factors: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.staff_recovery_codes SET used_at = $2
			WHERE staff_id = $1 AND used_at IS NULL`, id, now); err != nil {
			return fmt.Errorf("postgres: staff: void codes: %w", err)
		}
		if err := spendTickets(ctx, tx, id, now); err != nil {
			return err
		}
		n, err := revokeAllSessions(ctx, tx, id, staff.RevokeMFAReset, now)
		if err != nil {
			return err
		}
		if err := issueTicket(ctx, tx, staff.Ticket{ID: uuid.Must(uuid.NewV7()), StaffID: id, Purpose: staff.TicketInvite, ExpiresAt: expires}, ticketHash, now); err != nil {
			return err
		}
		audit.Details = mergeDetails(audit.Details, map[string]any{"sessions_revoked": n})
		if err := insertAudit(ctx, tx, audit); err != nil {
			return err
		}
		return completeOwnApproval(ctx, tx, by, audit.ID, now)
	})
}

// spendTickets voids every open ticket of a staff member.
func spendTickets(ctx context.Context, tx pgx.Tx, id uuid.UUID, now time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE identity.staff_tickets SET consumed_at = $2 WHERE staff_id = $1 AND consumed_at IS NULL`, id, now); err != nil {
		return fmt.Errorf("postgres: staff: void tickets: %w", err)
	}
	return nil
}

// RevokeStaffSessions ends one or every live session of a staff member.
func (r *StaffRepo) RevokeStaffSessions(ctx context.Context, id uuid.UUID, sid *uuid.UUID, now time.Time, audit staff.AuditEntry) (int, error) {
	n := 0
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE identity.ops_sessions SET revoked_at = $3, revoke_reason = 'ADMIN'
			WHERE staff_id = $1 AND revoked_at IS NULL AND ($2::uuid IS NULL OR id = $2)`, id, sid, now)
		if err != nil {
			return fmt.Errorf("postgres: staff: revoke sessions: %w", err)
		}
		n = int(tag.RowsAffected())
		audit.Details = mergeDetails(audit.Details, map[string]any{"sessions_revoked": n})
		return insertAudit(ctx, tx, audit)
	})
	return n, err
}
