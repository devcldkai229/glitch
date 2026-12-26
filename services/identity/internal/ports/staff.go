package ports

import (
	"context"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/google/uuid"
)

// ErrStaffNotFound and ErrStaffConflict are the sentinels of StaffStore.
var (
	ErrStaffNotFound = errors.New("ports: staff not found")
	ErrStaffConflict = errors.New("ports: staff conflict")
	// ErrBootstrapClosed: bootstrap refused, enough active admins exist.
	ErrBootstrapClosed = errors.New("ports: bootstrap closed")
)

// NewSession is what StaffStore.CreateSession inserts.
type NewSession struct {
	Session    staff.Session
	HandleHash []byte
	IPHash     []byte
	UAHash     []byte
}

// Invite is what StaffStore.CreateInvite and Bootstrap insert.
type Invite struct {
	Account    staff.Account
	Email      string
	EmailNorm  string
	Roles      []string
	GrantedBy  *uuid.UUID
	ApprovalID *uuid.UUID
	TicketHash []byte
	ExpiresAt  time.Time
}

// Enrolment is the result of accepting an invite or resetting MFA: a new,
// unconfirmed TOTP factor and an ENROL ticket.
type Enrolment struct {
	StaffID      uuid.UUID
	PasswordHash *string // set when accepting an invite
	Factor       staff.Factor
	TicketHash   []byte
	ExpiresAt    time.Time
}

// Proof is the second factor of a login or step-up, checked by the
// application and applied by the store in the same transaction as its
// effect: the TOTP step is accepted only above last_step, the recovery code
// is spent only if the session is created. Exactly one of the two is set.
type Proof struct {
	FactorID     *uuid.UUID
	Step         *int64
	RecoveryHash []byte
}

// StaffStore is the persistence of the staff realm (identity.staff_*,
// identity.ops_sessions, identity.ops_audit). Every mutating method writes
// the audit entries it is given in the same transaction.
//
// Guess limits are reserved before a secret is checked (ReserveTicketGuess,
// ReserveStepUp), so parallel requests cannot try more codes than the limit.
type StaffStore interface {
	ByEmail(ctx context.Context, emailNorm string) (staff.Account, error)
	ByID(ctx context.Context, id uuid.UUID) (staff.Account, error)
	// LoginAllowed says whether source may try a password or code for the
	// staff member now: false once the source has staff.MaxSourceFailures in
	// the window, or any failure while the account is locked.
	LoginAllowed(ctx context.Context, acc staff.Account, source []byte, now time.Time) (bool, error)
	// RecordFailure counts a wrong password or code for the source and the
	// account (locked after staff.MaxFailures in staff.FailureWindow) and
	// writes the FAILED audit row, in one transaction.
	RecordFailure(ctx context.Context, acc staff.Account, source []byte, now time.Time, audit staff.AuditEntry) error
	ActiveRoles(ctx context.Context, id uuid.UUID, now time.Time) ([]string, error)

	// IssueTicket voids the open tickets of the purpose and inserts one.
	IssueTicket(ctx context.Context, t staff.Ticket, hash []byte, now time.Time) error
	// Ticket finds an open, unexpired ticket by hash (no guess is counted).
	Ticket(ctx context.Context, purpose string, hash []byte, now time.Time) (staff.Ticket, error)
	// ReserveTicketGuess counts one guess at an open ticket before the code is
	// checked; ErrStaffNotFound when the ticket is unknown, spent, expired or
	// out of guesses (staff.MaxTicketGuesses).
	ReserveTicketGuess(ctx context.Context, purpose string, hash []byte, now time.Time) (staff.Ticket, error)

	TOTPFactor(ctx context.Context, staffID uuid.UUID) (staff.Factor, error)
	// HasRecoveryCode reports whether an unused code with this MAC exists.
	HasRecoveryCode(ctx context.Context, staffID uuid.UUID, hash []byte) (bool, error)

	// StartSession consumes the MFA ticket (within its guesses), applies the
	// proof, refuses a staff member who is no longer ACTIVE, clears the
	// failures of the account and of source, and inserts the session, in one
	// transaction. ErrStaffConflict when any guard fails.
	StartSession(ctx context.Context, ticketID uuid.UUID, p Proof, s NewSession, source []byte, audit staff.AuditEntry) error
	SessionByHandle(ctx context.Context, hash []byte) (staff.Session, error)
	SessionByID(ctx context.Context, id uuid.UUID) (staff.Session, error)
	TouchSession(ctx context.Context, id uuid.UUID, now time.Time) error
	// ReserveStepUp counts one step-up guess on a live session; false when the
	// session ended or has staff.MaxStepUpFailures pending or failed guesses.
	ReserveStepUp(ctx context.Context, sessionID uuid.UUID) (bool, error)
	// StepUp applies the proof, sets mfa_at and clears the step-up guesses.
	StepUp(ctx context.Context, sessionID uuid.UUID, p Proof, now time.Time, audit staff.AuditEntry) error
	// StepUpMiss revokes the session (MFA_FAILED) once its guesses are used
	// up; it reports whether it did.
	StepUpMiss(ctx context.Context, sessionID uuid.UUID, now time.Time) (bool, error)
	RevokeSession(ctx context.Context, id uuid.UUID, reason string, now time.Time, audit *staff.AuditEntry) error

	// AcceptInvite checks the INVITE ticket (spent by ConfirmEnrolment), sets
	// the password when e.PasswordHash is set, stores the unconfirmed factor,
	// issues the ENROL ticket and writes audit.
	AcceptInvite(ctx context.Context, inviteTicketID uuid.UUID, e Enrolment, now time.Time, audit staff.AuditEntry) error
	// ConfirmEnrolment consumes the ENROL ticket (within its guesses),
	// confirms the factor of the same staff member at step, replaces the
	// recovery codes and activates an INVITED account.
	ConfirmEnrolment(ctx context.Context, ticketID uuid.UUID, factorID uuid.UUID, step int64, recovery [][]byte, now time.Time, audit staff.AuditEntry) error
	// PendingFactor is the unconfirmed TOTP factor of an enrolment.
	PendingFactor(ctx context.Context, staffID uuid.UUID) (staff.Factor, error)

	// Bootstrap creates an INVITED PLATFORM_ADMIN while fewer than max admins
	// are live: an ACTIVE account, or an INVITED one whose invitation is still
	// open at now (serialized by an advisory lock).
	Bootstrap(ctx context.Context, in Invite, max int, now time.Time, audit staff.AuditEntry) error

	AppendAudit(ctx context.Context, e staff.AuditEntry) error
	ExpireAudit(ctx context.Context, batch int) (int64, error)
}

// OpsTokenSigner signs ops tokens (localauth.Signer.SignOps on the ops signer).
type OpsTokenSigner interface {
	SignOps(c OpsTokenClaims, now time.Time) (string, error)
}

// OpsTokenClaims mirrors localauth.OpsClaims so application code does not
// import the adapter.
type OpsTokenClaims struct {
	StaffID   string
	SessionID string
	Roles     []string
	PermVer   int
	AuthTime  time.Time
	MFAAt     time.Time
	AMR       []string
}

// PasswordHasher is localauth.Hasher.
type PasswordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, password, encoded string) (bool, error)
	VerifyDummy(ctx context.Context, password string)
}

// SecretSealer seals TOTP secrets bound to their row and MACs recovery
// codes (secretbox.Box).
type SecretSealer interface {
	Seal(plain, aad []byte) ([]byte, error)
	Open(sealed, aad []byte) ([]byte, error)
	MAC(msg []byte) []byte
}
