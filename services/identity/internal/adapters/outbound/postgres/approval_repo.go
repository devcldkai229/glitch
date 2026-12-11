package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var _ ports.ApprovalStore = (*StaffRepo)(nil)

const approvalCols = `id, domain, action, target_ref, params_hash, params_summary, requester_id, reason_code,
	COALESCE(reason_note, ''), case_id, status, approver_id, COALESCE(decision_note, ''), decided_at, claimed_at,
	COALESCE(executing_service, ''), completed_at, audit_id, created_at, expires_at, version`

func scanApproval(row pgx.Row) (staff.Approval, error) {
	var a staff.Approval
	var st string
	var summary []byte
	err := row.Scan(&a.ID, &a.Domain, &a.Action, &a.TargetRef, &a.ParamsHash, &summary, &a.RequesterID, &a.ReasonCode,
		&a.ReasonNote, &a.CaseID, &st, &a.ApproverID, &a.DecisionNote, &a.DecidedAt, &a.ClaimedAt,
		&a.ExecutingService, &a.CompletedAt, &a.AuditID, &a.CreatedAt, &a.ExpiresAt, &a.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return staff.Approval{}, ports.ErrStaffNotFound
	}
	if err != nil {
		return staff.Approval{}, fmt.Errorf("postgres: approval: scan: %w", err)
	}
	a.Status = staff.ApprovalStatus(st)
	if len(summary) > 0 {
		_ = json.Unmarshal(summary, &a.Summary)
	}
	return a, nil
}

// CreateApproval inserts a PENDING approval.
func (r *StaffRepo) CreateApproval(ctx context.Context, a staff.Approval, audit staff.AuditEntry) error {
	summary, err := json.Marshal(a.Summary)
	if err != nil {
		return fmt.Errorf("postgres: approval: summary: %w", err)
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO identity.ops_approvals
			(id, domain, action, target_ref, params_hash, params_summary, requester_id, reason_code, reason_note, case_id,
			 status, created_at, expires_at, updated_at)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'PENDING', $11, $12, $11
			WHERE (SELECT count(*) FROM identity.ops_approvals WHERE requester_id = $7 AND status = 'PENDING') < $13`,
			a.ID, a.Domain, a.Action, a.TargetRef, a.ParamsHash, summary, a.RequesterID, a.ReasonCode,
			nullStr(a.ReasonNote), a.CaseID, a.CreatedAt, a.ExpiresAt, staff.MaxOpenApprovals)
		if err != nil {
			return fmt.Errorf("postgres: approval: insert: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrTooManyApprovals
		}
		return insertAudit(ctx, tx, audit)
	})
}

// ApprovalByID loads one approval.
func (r *StaffRepo) ApprovalByID(ctx context.Context, id uuid.UUID) (staff.Approval, error) {
	return scanApproval(r.db.Pool.QueryRow(ctx, `SELECT `+approvalCols+` FROM identity.ops_approvals WHERE id = $1`, id))
}

// ListApprovals is a keyset page, newest first. The visibility predicate is
// an OR (all, the actions the caller approves, or the caller's own requests); the table
// is small, so this is a hypothesis to check with EXPLAIN once it grows.
func (r *StaffRepo) ListApprovals(ctx context.Context, f ports.ApprovalFilter) ([]staff.Approval, error) {
	if f.Actions == nil {
		f.Actions = []string{}
	}
	rows, err := r.db.Pool.Query(ctx, `SELECT `+approvalCols+` FROM identity.ops_approvals
		WHERE ($1 OR action = ANY($2) OR requester_id = $3)
		  AND (NOT $4 OR requester_id = $3)
		  AND ($5 = '' OR domain = $5)
		  AND ($6 = '' OR status = $6)
		  AND ($7::uuid IS NULL OR id < $7)
		ORDER BY id DESC LIMIT $8`, f.All, f.Actions, f.Viewer, f.Mine, f.Domain, f.Status, f.Before, f.Limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: approval: list: %w", err)
	}
	defer rows.Close()
	var out []staff.Approval
	for rows.Next() {
		a, err := scanApproval(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DecideApproval approves or rejects a pending approval.
func (r *StaffRepo) DecideApproval(ctx context.Context, id uuid.UUID, version int64, approver uuid.UUID, approve bool, note string, now time.Time, audit staff.AuditEntry) error {
	to := staff.ApprovalRejected
	if approve {
		to = staff.ApprovalApproved
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE identity.ops_approvals
			SET status = $4, approver_id = $3, decision_note = $5, decided_at = $6, updated_at = $6, version = version + 1
			WHERE id = $1 AND version = $2 AND status = 'PENDING' AND expires_at > $6 AND requester_id <> $3`,
			id, version, approver, string(to), nullStr(note), now)
		if err != nil {
			return fmt.Errorf("postgres: approval: decide: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrApprovalState
		}
		return insertAudit(ctx, tx, audit)
	})
}

// CancelApproval cancels a pending approval of its requester.
func (r *StaffRepo) CancelApproval(ctx context.Context, id, requester uuid.UUID, now time.Time, audit staff.AuditEntry) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE identity.ops_approvals SET status = 'CANCELLED', updated_at = $3, version = version + 1
			WHERE id = $1 AND requester_id = $2 AND status = 'PENDING'`, id, requester, now)
		if err != nil {
			return fmt.Errorf("postgres: approval: cancel: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return ports.ErrApprovalState
		}
		return insertAudit(ctx, tx, audit)
	})
}

// ClaimApproval moves APPROVED to EXECUTING for exactly the operation
// approved. A refusal is audited (DENIED) and committed too.
func (r *StaffRepo) ClaimApproval(ctx context.Context, id uuid.UUID, c ports.ClaimRequest, now time.Time, audit staff.AuditEntry) (staff.Approval, ports.ClaimDetail, error) {
	var out staff.Approval
	var detail ports.ClaimDetail
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		detail = ""
		audit := audit // a retry starts from the caller's entry
		a, err := scanApproval(tx.QueryRow(ctx, `SELECT `+approvalCols+` FROM identity.ops_approvals WHERE id = $1 FOR UPDATE`, id))
		if errors.Is(err, ports.ErrStaffNotFound) {
			detail = ports.ClaimMismatch
			return nil
		}
		if err != nil {
			return err
		}
		switch {
		case staff.ServiceOf(a.Domain) != c.Service || a.Action != c.Action || a.TargetRef != c.TargetRef ||
			a.ParamsHash != c.ParamsHash || a.RequesterID != c.RequesterID:
			detail = ports.ClaimMismatch
		case a.Status == staff.ApprovalExecuting || a.Status == staff.ApprovalExecuted || a.Status == staff.ApprovalExecutionFailed:
			detail = ports.ClaimUsed
		case a.Status == staff.ApprovalExpired || (a.Status == staff.ApprovalApproved && !now.Before(a.ExpiresAt)):
			detail = ports.ClaimExpired
		case a.Status != staff.ApprovalApproved:
			detail = ports.ClaimNotApproved
		default:
			ok, err := approverStillMay(ctx, tx, a, c.MayApprove, now)
			if err != nil {
				return err
			}
			if !ok {
				detail = ports.ClaimNotApproved
			}
		}
		if detail != "" {
			audit.Outcome, audit.DeniedReason = staff.OutcomeDenied, "approval_"+string(detail)
			return insertAudit(ctx, tx, audit)
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.ops_approvals
			SET status = 'EXECUTING', claimed_at = $2, executing_service = $3, updated_at = $2, version = version + 1
			WHERE id = $1`, id, now, c.Service); err != nil {
			return fmt.Errorf("postgres: approval: claim: %w", err)
		}
		a.Status, a.ClaimedAt, a.ExecutingService = staff.ApprovalExecuting, &now, c.Service
		out = a
		return insertAudit(ctx, tx, audit)
	})
	return out, detail, err
}

// approverStillMay rechecks the approver when the approval is used: ACTIVE,
// with live roles that may approve it. FOR SHARE waits for a concurrent
// suspension or role change of the approver.
func approverStillMay(ctx context.Context, tx pgx.Tx, a staff.Approval, may func(staff.Approval, []string) bool, now time.Time) (bool, error) {
	if a.ApproverID == nil || may == nil {
		return false, nil
	}
	var st string
	if err := tx.QueryRow(ctx, `SELECT status FROM identity.staff_accounts WHERE id = $1 FOR SHARE`, *a.ApproverID).Scan(&st); err != nil {
		return false, fmt.Errorf("postgres: approval: approver: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT role FROM identity.staff_role_assignments
		WHERE staff_id = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > $2)`, *a.ApproverID, now)
	if err != nil {
		return false, fmt.Errorf("postgres: approval: approver roles: %w", err)
	}
	roles, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, fmt.Errorf("postgres: approval: approver roles: %w", err)
	}
	return staff.Status(st) == staff.StatusActive && may(a, roles), nil
}

// CompleteApproval ends an EXECUTING approval; repeating the same outcome
// and audit id is a no-op.
func (r *StaffRepo) CompleteApproval(ctx context.Context, id uuid.UUID, service string, executed bool, auditID uuid.UUID, now time.Time, audit staff.AuditEntry) error {
	to := staff.ApprovalExecutionFailed
	if executed {
		to = staff.ApprovalExecuted
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		a, err := scanApproval(tx.QueryRow(ctx, `SELECT `+approvalCols+` FROM identity.ops_approvals WHERE id = $1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		var aid *uuid.UUID
		if auditID != uuid.Nil {
			aid = &auditID
		}
		sameAudit := (a.AuditID == nil && aid == nil) || (a.AuditID != nil && aid != nil && *a.AuditID == *aid)
		if a.Status == to && a.ExecutingService == service && sameAudit {
			return nil
		}
		if a.Status != staff.ApprovalExecuting || a.ExecutingService != service {
			return ports.ErrApprovalState
		}
		if _, err := tx.Exec(ctx, `UPDATE identity.ops_approvals
			SET status = $2, completed_at = $3, audit_id = $4, updated_at = $3, version = version + 1 WHERE id = $1`,
			id, string(to), now, aid); err != nil {
			return fmt.Errorf("postgres: approval: complete: %w", err)
		}
		return insertAudit(ctx, tx, audit)
	})
}

// completeOwnApproval marks an approval Identity executes in tx as EXECUTED,
// with its audit row, in the same transaction as the change.
func completeOwnApproval(ctx context.Context, tx pgx.Tx, by ports.ExecutedBy, auditID uuid.UUID, now time.Time) error {
	var requester uuid.UUID
	err := tx.QueryRow(ctx, `UPDATE identity.ops_approvals
		SET status = 'EXECUTED', completed_at = $2, audit_id = $3, updated_at = $2, version = version + 1
		WHERE id = $1 AND status = 'EXECUTING' AND executing_service = 'identity' RETURNING requester_id`,
		by.ApprovalID, now, auditID).Scan(&requester)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrApprovalState
	}
	if err != nil {
		return fmt.Errorf("postgres: approval: complete: %w", err)
	}
	e := staff.OperatorEntry(requester, staff.ActionApprovalComplete, "approval", by.ApprovalID.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.ApprovalID = &by.ApprovalID
	e.Details = map[string]any{"outcome": string(staff.ApprovalExecuted), "audit_id": auditID.String()}
	return insertAudit(ctx, tx, e)
}

// ExpireApprovals expires open approvals past their deadline.
func (r *StaffRepo) ExpireApprovals(ctx context.Context, now time.Time, limit int) (int, error) {
	n := 0
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE identity.ops_approvals SET status = 'EXPIRED', updated_at = $1, version = version + 1
			WHERE id IN (SELECT id FROM identity.ops_approvals
			             WHERE status IN ('PENDING', 'APPROVED') AND expires_at <= $1
			             ORDER BY expires_at LIMIT $2 FOR UPDATE SKIP LOCKED)
			RETURNING id`, now, limit)
		if err != nil {
			return fmt.Errorf("postgres: approval: expire: %w", err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return fmt.Errorf("postgres: approval: expire: %w", err)
		}
		for _, id := range ids {
			e := staff.SystemEntry(staff.ActionApprovalExpire, "approval", id.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
			e.ApprovalID = &id
			if err := insertAudit(ctx, tx, e); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	return n, err
}

// PendingByDomain feeds ops_approvals_pending{domain}.
func (r *StaffRepo) PendingByDomain(ctx context.Context) ([]ports.DomainPending, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT domain, count(*), min(created_at) FROM identity.ops_approvals
		WHERE status = 'PENDING' GROUP BY domain`)
	if err != nil {
		return nil, fmt.Errorf("postgres: approval: pending: %w", err)
	}
	defer rows.Close()
	var out []ports.DomainPending
	for rows.Next() {
		var d ports.DomainPending
		if err := rows.Scan(&d.Domain, &d.Count, &d.Oldest); err != nil {
			return nil, fmt.Errorf("postgres: approval: pending: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// StaleExecuting lists claims older than before.
func (r *StaffRepo) StaleExecuting(ctx context.Context, before time.Time, limit int) ([]staff.Approval, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT `+approvalCols+` FROM identity.ops_approvals
		WHERE status = 'EXECUTING' AND claimed_at < $1 ORDER BY claimed_at LIMIT $2`, before, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: approval: stale: %w", err)
	}
	defer rows.Close()
	var out []staff.Approval
	for rows.Next() {
		a, err := scanApproval(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LocalExecution finds the audit row of a change Identity executed under an
// approval (the lifecycle rows of the approval itself do not count).
func (r *StaffRepo) LocalExecution(ctx context.Context, approvalID uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.Pool.QueryRow(ctx, `SELECT id FROM identity.ops_audit
		WHERE approval_id = $1 AND outcome = 'SUCCEEDED' AND action NOT LIKE 'governance.approval.%' LIMIT 1`, approvalID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: approval: local execution: %w", err)
	}
	return &id, nil
}
