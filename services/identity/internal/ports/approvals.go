package ports

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/google/uuid"
)

// Sentinels of ApprovalStore and StaffAdminStore.
var (
	// ErrApprovalState: the approval is not in the state the operation needs
	// (or its version moved).
	ErrTooManyApprovals = errors.New("ports: too many open approvals")
	ErrApprovalState    = errors.New("ports: approval state")
	// ErrLastAdmin: the change would leave no ACTIVE PLATFORM_ADMIN.
	ErrLastAdmin = errors.New("ports: last platform admin")
)

// ClaimDetail says why a claim was refused; never more specific than this.
type ClaimDetail string

// Claim refusals (contracts/ops/ops-approvals.md, route 6).
const (
	ClaimMismatch    ClaimDetail = "mismatch"
	ClaimNotApproved ClaimDetail = "not_approved"
	ClaimUsed        ClaimDetail = "used"
	ClaimExpired     ClaimDetail = "expired"
)

// ClaimRequest is what an executing service presents.
type ClaimRequest struct {
	Service     string
	Action      string
	TargetRef   string
	ParamsHash  string
	RequesterID uuid.UUID
	// MayApprove reports whether roles, live now, may approve the approval.
	// The approver is checked again when the approval is used.
	MayApprove func(a staff.Approval, roles []string) bool
}

// ApprovalFilter selects approvals the caller may see: every approval when
// All, else those of Actions and those requested by Viewer.
type ApprovalFilter struct {
	All     bool
	Actions []string
	Viewer  uuid.UUID
	Mine    bool   // only those requested by Viewer
	Domain  string // optional
	Status  string // optional
	Before  *uuid.UUID
	Limit   int
}

// DomainPending is one row of the pending gauge.
type DomainPending struct {
	Domain string
	Count  int
	Oldest time.Time
}

// ApprovalStore is the persistence of identity.ops_approvals. Every write
// writes its audit rows in the same transaction.
type ApprovalStore interface {
	// CreateApproval inserts a PENDING approval; ErrTooManyApprovals when the
	// requester already has staff.MaxOpenApprovals pending.
	CreateApproval(ctx context.Context, a staff.Approval, audit staff.AuditEntry) error
	ApprovalByID(ctx context.Context, id uuid.UUID) (staff.Approval, error)
	ListApprovals(ctx context.Context, f ApprovalFilter) ([]staff.Approval, error)
	// DecideApproval moves PENDING to APPROVED or REJECTED, guarded on
	// version and expiry; ErrApprovalState otherwise.
	DecideApproval(ctx context.Context, id uuid.UUID, version int64, approver uuid.UUID, approve bool, note string, now time.Time, audit staff.AuditEntry) error
	// CancelApproval moves a PENDING approval of requester to CANCELLED.
	CancelApproval(ctx context.Context, id, requester uuid.UUID, now time.Time, audit staff.AuditEntry) error
	// ClaimApproval moves APPROVED to EXECUTING when every field matches; the
	// detail explains a refusal (ok false).
	ClaimApproval(ctx context.Context, id uuid.UUID, c ClaimRequest, now time.Time, audit staff.AuditEntry) (staff.Approval, ClaimDetail, error)
	// CompleteApproval ends an EXECUTING approval of service. The same
	// outcome and audit id again is a no-op; anything else ErrApprovalState.
	CompleteApproval(ctx context.Context, id uuid.UUID, service string, executed bool, auditID uuid.UUID, now time.Time, audit staff.AuditEntry) error
	// ExpireApprovals expires PENDING and APPROVED approvals past expires_at
	// (each with a SYSTEM audit row) and returns how many.
	ExpireApprovals(ctx context.Context, now time.Time, limit int) (int, error)
	PendingByDomain(ctx context.Context) ([]DomainPending, error)
	// StaleExecuting lists claims older than before, oldest first.
	StaleExecuting(ctx context.Context, before time.Time, limit int) ([]staff.Approval, error)
	// LocalExecution finds the SUCCEEDED identity.ops_audit row of an
	// approval executed by Identity itself.
	LocalExecution(ctx context.Context, approvalID uuid.UUID) (*uuid.UUID, error)
}

// StaffSummary is one row of the staff list.
type StaffSummary struct {
	Account staff.Account
	Roles   []RoleGrant
	MFA     []string
}

// RoleGrant is one role assignment.
type RoleGrant struct {
	Role      string
	GrantedAt time.Time
	ExpiresAt *time.Time
	RevokedAt *time.Time
	GrantedBy *uuid.UUID
}

// ExecutedBy ties a staff change to the approval it executes; Identity
// completes the approval in the same transaction as the change.
type ExecutedBy struct {
	ApprovalID uuid.UUID
}

// EmergencyStop is the result of an owner-run staff suspension.
type EmergencyStop struct {
	StaffID            uuid.UUID
	Status             staff.Status
	SessionsRevoked    int
	ApprovalsCancelled int
}

// RoleChange is a grant/revoke on one staff member.
type RoleChange struct {
	StaffID   uuid.UUID
	Grant     []string
	Revoke    []string
	ExpiresAt *time.Time
	GrantedBy uuid.UUID
}

// StaffAdminStore is the persistence of staff administration.
type StaffAdminStore interface {
	ListStaff(ctx context.Context, status, role string, after *uuid.UUID, limit int) ([]StaffSummary, error)
	StaffDetail(ctx context.Context, id uuid.UUID) (StaffSummary, error)
	StaffSessions(ctx context.Context, id uuid.UUID, limit int) ([]staff.Session, error)

	// InviteStaff inserts an INVITED staff member with roles.
	InviteStaff(ctx context.Context, in Invite, by ExecutedBy, now time.Time, audit staff.AuditEntry) error
	// ChangeRoles applies grants and revokes; a revoke ends every session of
	// the staff member. ErrLastAdmin when no ACTIVE PLATFORM_ADMIN would remain.
	ChangeRoles(ctx context.Context, c RoleChange, by ExecutedBy, now time.Time, audit staff.AuditEntry) error
	// SetStaffStatus moves the status (guarded on from); SUSPENDED and
	// DISABLED end every session. ErrLastAdmin as for ChangeRoles.
	SetStaffStatus(ctx context.Context, id uuid.UUID, from, to staff.Status, by ExecutedBy, now time.Time, audit staff.AuditEntry) error
	// ResetMFA revokes factors, recovery codes and open tickets, ends every
	// session and issues an INVITE ticket (an ACTIVE account redeems it with
	// its current password). It also re-issues a lapsed invitation.
	ResetMFA(ctx context.Context, id uuid.UUID, ticketHash []byte, expires time.Time, by ExecutedBy, now time.Time, audit staff.AuditEntry) error
	// RevokeStaffSessions ends one session (sid) or all of them; it returns
	// how many were live.
	RevokeStaffSessions(ctx context.Context, id uuid.UUID, sid *uuid.UUID, now time.Time, audit staff.AuditEntry) (int, error)
}
