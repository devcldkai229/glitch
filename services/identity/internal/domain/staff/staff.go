// Package staff is the staff realm of Identity (GL-ADR-068): operator
// accounts, ops sessions and the governance rules that bind them. Staff are
// not users; nothing here touches user_profiles except the optional link that
// stops an operator from acting on their own user account.
package staff

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Status of a staff account (chk_staff_accounts_status).
type Status string

// Staff statuses. DISABLED is final.
const (
	StatusInvited   Status = "INVITED"
	StatusActive    Status = "ACTIVE"
	StatusSuspended Status = "SUSPENDED"
	StatusDisabled  Status = "DISABLED"
)

// Lifetimes and limits (contracts/ops/ops-auth.md).
const (
	SessionIdle      = 30 * time.Minute
	SessionAbsolute  = 10 * time.Hour
	TokenTTL         = 5 * time.Minute
	MFATicketTTL     = 5 * time.Minute
	InviteTTL        = 72 * time.Hour
	MFAResetTTL      = 24 * time.Hour
	EnrolTicketTTL   = 30 * time.Minute
	MaxFailures      = 5
	FailureWindow    = 15 * time.Minute
	LockDuration     = 15 * time.Minute
	RecoveryCodes    = 10
	MaxTicketGuesses = 5
	// MaxStepUpFailures wrong step-up codes revoke the session.
	MaxStepUpFailures = 5
	// MaxSourceFailures wrong passwords or codes from one source in the window
	// refuse that source; while the account is locked, one failure does.
	MaxSourceFailures = 5
	// TouchEvery bounds writes of last_seen_at to one a minute per session.
	TouchEvery = time.Minute
)

// Ticket purposes (chk_staff_tickets_purpose).
const (
	TicketMFALogin = "MFA_LOGIN"
	TicketInvite   = "INVITE"
	TicketEnrol    = "ENROL"
)

// Session revoke reasons (chk_ops_sessions_revoke_reason).
const (
	RevokeLogout          = "LOGOUT"
	RevokeAdmin           = "ADMIN"
	RevokeRoleRemoved     = "ROLE_REMOVED"
	RevokeStaffSuspended  = "STAFF_SUSPENDED"
	RevokeStaffDisabled   = "STAFF_DISABLED"
	RevokePasswordChanged = "PASSWORD_CHANGED"
	RevokeMFAReset        = "MFA_RESET"
	RevokeMFAFailed       = "MFA_FAILED"
)

// Authentication method references.
const (
	AMRPassword = "pwd"
	AMROTP      = "otp"
	AMRRecovery = "rcv"
)

// Errors shared by the staff use cases.
var (
	ErrNotFound  = errors.New("staff: not found")
	ErrConflict  = errors.New("staff: conflict")
	ErrForbidden = errors.New("staff: forbidden")
)

// Account is a staff member.
type Account struct {
	ID           uuid.UUID
	Email        string
	DisplayName  string
	Status       Status
	PasswordHash *string
	LockedUntil  *time.Time
	LinkedUserID *uuid.UUID
	LastLoginAt  *time.Time
	Version      int64
}

// Locked reports whether sign-in is paused for the account.
func (a Account) Locked(now time.Time) bool {
	return a.LockedUntil != nil && now.Before(*a.LockedUntil)
}

// CanSignIn reports whether the account may start a login.
func (a Account) CanSignIn() bool { return a.Status == StatusActive && a.PasswordHash != nil }

// Session is a server-side ops session.
type Session struct {
	ID           uuid.UUID
	StaffID      uuid.UUID
	CreatedAt    time.Time
	LastSeenAt   time.Time
	ExpiresAt    time.Time
	MFAAt        time.Time
	AuthTime     time.Time
	AMR          []string
	RevokedAt    *time.Time
	RevokeReason string
}

// Active reports whether the session may still be used at now: not revoked,
// not past its absolute expiry, not idle for SessionIdle.
func (s Session) Active(now time.Time) bool {
	return s.RevokedAt == nil && now.Before(s.ExpiresAt) && now.Sub(s.LastSeenAt) < SessionIdle
}

// Factor is an MFA factor.
type Factor struct {
	ID          uuid.UUID
	StaffID     uuid.UUID
	Kind        string
	Sealed      []byte
	LastStep    *int64
	ConfirmedAt *time.Time
}

// Ticket is a one-time ticket (hash only).
type Ticket struct {
	ID        uuid.UUID
	StaffID   uuid.UUID
	Purpose   string
	Attempts  int
	ExpiresAt time.Time
}

// Audit outcome values (chk_ops_audit_outcome).
const (
	OutcomeSucceeded = "SUCCEEDED"
	OutcomeDenied    = "DENIED"
	OutcomeFailed    = "FAILED"
)

// Audit actions of the staff realm that are not catalogue permissions.
const (
	ActionLogin  = "identity.staff.login"
	ActionMFA    = "identity.staff.mfa_verify"
	ActionStepUp = "identity.staff.step_up"
	ActionLogout = "identity.staff.logout"
	ActionEnrol  = "identity.staff.enrol"
	// ActionInviteAccept: the password of an invitation was set (or checked
	// again when an expired enrolment is restarted).
	ActionInviteAccept = "identity.staff.invite_accept"
	ActionBootstrap    = "identity.role.assign"
)

// AuditEntry is one identity.ops_audit row.
type AuditEntry struct {
	ID             uuid.UUID
	ActorType      string // OPERATOR or SYSTEM
	ActorID        *uuid.UUID
	OpsSessionID   *uuid.UUID
	Action         string
	TargetType     string
	TargetID       string
	ReasonCode     string
	ReasonNote     string
	CaseID         *uuid.UUID
	ApprovalID     *uuid.UUID
	IdempotencyKey string
	RequestID      string
	CorrelationID  string
	PolicyVersion  int
	Outcome        string
	DeniedReason   string
	Details        map[string]any
}

// OperatorEntry starts an audit entry for staff member id.
func OperatorEntry(id uuid.UUID, action, targetType, targetID, outcome string, policy int) AuditEntry {
	actor := id
	return AuditEntry{
		ID: uuid.Must(uuid.NewV7()), ActorType: "OPERATOR", ActorID: &actor, Action: action,
		TargetType: targetType, TargetID: targetID, Outcome: outcome, PolicyVersion: policy,
	}
}

// SystemEntry starts an audit entry without an operator (bootstrap, expiry).
func SystemEntry(action, targetType, targetID, outcome string, policy int) AuditEntry {
	return AuditEntry{
		ID: uuid.Must(uuid.NewV7()), ActorType: "SYSTEM", Action: action,
		TargetType: targetType, TargetID: targetID, Outcome: outcome, PolicyVersion: policy,
	}
}
