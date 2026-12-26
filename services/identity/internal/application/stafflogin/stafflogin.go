// Package stafflogin signs staff in (password, then TOTP or a recovery
// code), issues ops tokens from a server-side session, refreshes MFA for
// step-up and ends sessions (contracts/ops/ops-auth.md).
package stafflogin

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/totp"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// Errors mapped by the HTTP adapter.
var (
	// ErrInvalidCredentials: the same answer for an unknown email, a wrong
	// password, a wrong code, an inactive account and a refused source (401).
	// A lock has no answer of its own: a distinct status would tell a guesser
	// that the email exists, or that a password was right.
	ErrInvalidCredentials = errors.New("stafflogin: invalid credentials")
	// ErrMFANotEnrolled: right password, no confirmed MFA factor (403).
	ErrMFANotEnrolled = errors.New("stafflogin: mfa not enrolled")
	// ErrSessionInactive: revoked, idle, expired, or the staff is not ACTIVE (401).
	ErrSessionInactive = errors.New("stafflogin: session inactive")
	// ErrInvalidInput: malformed request (400).
	ErrInvalidInput = errors.New("stafflogin: invalid input")
)

// Service holds the ports of the staff sign-in.
type Service struct {
	Store  ports.StaffStore
	Hasher ports.PasswordHasher
	Sealer ports.SecretSealer
	Tokens ports.OpsTokenSigner
	// Metrics is optional; nil disables counting.
	Metrics func(result string)
	Now     func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) count(result string) {
	if s.Metrics != nil {
		s.Metrics(result)
	}
}

// Client describes where a request comes from; only hashes are stored.
// IPHash is also the source of the failure limits (nil: one shared source).
type Client struct {
	IPHash []byte
	UAHash []byte
}

// unknownSource is the source of requests whose client IP is unknown.
var unknownSource = staff.HashOpaque("source", "unknown")

func (c Client) source() []byte {
	if len(c.IPHash) == 32 {
		return c.IPHash
	}
	return unknownSource
}

// LoginResult is the first step of a login.
type LoginResult struct {
	MFATicket string
	Factors   []string
	ExpiresIn time.Duration
}

// Login checks email and password and issues an MFA ticket.
func (s *Service) Login(ctx context.Context, email, password string, c Client) (LoginResult, error) {
	if email == "" || password == "" || len(email) > 256 || len(password) > 256 {
		return LoginResult{}, ErrInvalidInput
	}
	now := s.now()
	acc, err := s.Store.ByEmail(ctx, staff.NormalizeEmail(email))
	if errors.Is(err, ports.ErrStaffNotFound) {
		s.Hasher.VerifyDummy(ctx, password)
		s.count("invalid")
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, fmt.Errorf("stafflogin: login: %w", err)
	}
	allowed, err := s.Store.LoginAllowed(ctx, acc, c.source(), now)
	if err != nil {
		return LoginResult{}, fmt.Errorf("stafflogin: login gate: %w", err)
	}
	if !allowed {
		// Same work and same answer as a wrong password.
		s.Hasher.VerifyDummy(ctx, password)
		s.count("locked")
		return LoginResult{}, ErrInvalidCredentials
	}
	if acc.PasswordHash == nil || !acc.CanSignIn() {
		s.Hasher.VerifyDummy(ctx, password)
		s.count("inactive")
		return LoginResult{}, ErrInvalidCredentials
	}
	ok, err := s.Hasher.Verify(ctx, password, *acc.PasswordHash)
	if err != nil {
		return LoginResult{}, fmt.Errorf("stafflogin: verify: %w", err)
	}
	if !ok {
		s.count("invalid")
		if err := s.fail(ctx, acc, "password", c, nil, now); err != nil {
			return LoginResult{}, err
		}
		return LoginResult{}, ErrInvalidCredentials
	}
	if _, err := s.Store.TOTPFactor(ctx, acc.ID); errors.Is(err, ports.ErrStaffNotFound) {
		s.count("mfa_missing")
		return LoginResult{}, ErrMFANotEnrolled
	} else if err != nil {
		return LoginResult{}, fmt.Errorf("stafflogin: factor: %w", err)
	}
	ticket, err := staff.NewOpaque()
	if err != nil {
		return LoginResult{}, err
	}
	t := staff.Ticket{ID: uuid.Must(uuid.NewV7()), StaffID: acc.ID, Purpose: staff.TicketMFALogin, ExpiresAt: now.Add(staff.MFATicketTTL)}
	if err := s.Store.IssueTicket(ctx, t, staff.HashOpaque(staff.TicketMFALogin, ticket), now); err != nil {
		return LoginResult{}, fmt.Errorf("stafflogin: ticket: %w", err)
	}
	s.count("password_ok")
	return LoginResult{MFATicket: ticket, Factors: []string{"TOTP"}, ExpiresIn: staff.MFATicketTTL}, nil
}

// fail counts a wrong password or code and writes its FAILED audit row. The
// actor of a failed sign-in is the staff member targeted, not an
// authenticated caller; details.source is a short prefix of the source hash.
func (s *Service) fail(ctx context.Context, acc staff.Account, step string, c Client, sessionID *uuid.UUID, now time.Time) error {
	e := staff.OperatorEntry(acc.ID, staff.ActionLogin, "staff", acc.ID.String(), staff.OutcomeFailed, opsauth.PolicyVersion)
	if step == "step_up" {
		e = staff.OperatorEntry(acc.ID, staff.ActionStepUp, "ops_session", sessionID.String(), staff.OutcomeFailed, opsauth.PolicyVersion)
		e.OpsSessionID = sessionID
	}
	e.Details = map[string]any{"step": step, "source": hex.EncodeToString(c.source()[:6])}
	if err := s.Store.RecordFailure(ctx, acc, c.source(), now, e); err != nil {
		return fmt.Errorf("stafflogin: record failure: %w", err)
	}
	return nil
}

// SessionResult is a new ops session.
type SessionResult struct {
	Handle      string
	ExpiresAt   time.Time
	StaffID     uuid.UUID
	DisplayName string
	Roles       []string
}

// VerifyTOTP finishes a login with a TOTP code.
func (s *Service) VerifyTOTP(ctx context.Context, ticket, code string, c Client) (SessionResult, error) {
	return s.finish(ctx, ticket, code, false, c)
}

// VerifyRecovery finishes a login with a recovery code (spent).
func (s *Service) VerifyRecovery(ctx context.Context, ticket, code string, c Client) (SessionResult, error) {
	return s.finish(ctx, ticket, code, true, c)
}

func (s *Service) finish(ctx context.Context, ticket, code string, recovery bool, c Client) (SessionResult, error) {
	if ticket == "" || code == "" || len(ticket) > 128 || len(code) > 32 {
		return SessionResult{}, ErrInvalidInput
	}
	now := s.now()
	// The guess is counted before the code is checked, so parallel requests
	// get at most staff.MaxTicketGuesses tries at one ticket.
	t, err := s.Store.ReserveTicketGuess(ctx, staff.TicketMFALogin, staff.HashOpaque(staff.TicketMFALogin, ticket), now)
	if errors.Is(err, ports.ErrStaffNotFound) {
		s.count("invalid")
		return SessionResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return SessionResult{}, fmt.Errorf("stafflogin: ticket: %w", err)
	}
	acc, err := s.Store.ByID(ctx, t.StaffID)
	if err != nil {
		return SessionResult{}, fmt.Errorf("stafflogin: staff: %w", err)
	}
	if !acc.CanSignIn() {
		s.count("inactive")
		return SessionResult{}, ErrInvalidCredentials
	}
	allowed, err := s.Store.LoginAllowed(ctx, acc, c.source(), now)
	if err != nil {
		return SessionResult{}, fmt.Errorf("stafflogin: login gate: %w", err)
	}
	if !allowed {
		s.count("locked")
		return SessionResult{}, ErrInvalidCredentials
	}
	amr := []string{staff.AMRPassword, staff.AMROTP}
	var proof ports.Proof
	if recovery {
		proof, err = s.checkRecovery(ctx, acc.ID, code)
		amr = []string{staff.AMRPassword, staff.AMRRecovery}
	} else {
		proof, err = s.checkTOTP(ctx, acc.ID, code, now)
	}
	if errors.Is(err, errWrongCode) {
		s.count("invalid")
		step := "totp"
		if recovery {
			step = "recovery"
		}
		if err := s.fail(ctx, acc, step, c, nil, now); err != nil {
			return SessionResult{}, err
		}
		return SessionResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return SessionResult{}, err
	}
	handle, err := staff.NewOpaque()
	if err != nil {
		return SessionResult{}, err
	}
	sess := staff.Session{
		ID: uuid.Must(uuid.NewV7()), StaffID: acc.ID, CreatedAt: now, LastSeenAt: now,
		ExpiresAt: now.Add(staff.SessionAbsolute), MFAAt: now, AuthTime: now, AMR: amr,
	}
	e := staff.OperatorEntry(acc.ID, staff.ActionLogin, "staff", acc.ID.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.OpsSessionID = &sess.ID
	e.Details = map[string]any{"amr": amr}
	err = s.Store.StartSession(ctx, t.ID, proof, ports.NewSession{
		Session: sess, HandleHash: staff.HashOpaque("session", handle), IPHash: c.IPHash, UAHash: c.UAHash,
	}, c.source(), e)
	if errors.Is(err, ports.ErrStaffConflict) {
		// The ticket raced, the code was just used, or the staff member was
		// suspended meanwhile. A recovery code is not spent in that case.
		s.count("invalid")
		return SessionResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return SessionResult{}, fmt.Errorf("stafflogin: session: %w", err)
	}
	roles, err := s.Store.ActiveRoles(ctx, acc.ID, now)
	if err != nil {
		return SessionResult{}, fmt.Errorf("stafflogin: roles: %w", err)
	}
	s.count("ok")
	return SessionResult{Handle: handle, ExpiresAt: sess.ExpiresAt, StaffID: acc.ID, DisplayName: acc.DisplayName, Roles: roles}, nil
}

// errWrongCode: the second factor does not match (counted as a failure).
var errWrongCode = errors.New("stafflogin: wrong code")

func (s *Service) checkRecovery(ctx context.Context, staffID uuid.UUID, code string) (ports.Proof, error) {
	h := s.Sealer.MAC(staff.RecoveryCodeMessage(staffID.String(), code))
	ok, err := s.Store.HasRecoveryCode(ctx, staffID, h)
	if err != nil {
		return ports.Proof{}, fmt.Errorf("stafflogin: recovery: %w", err)
	}
	if !ok {
		return ports.Proof{}, errWrongCode
	}
	return ports.Proof{RecoveryHash: h}, nil
}

func (s *Service) checkTOTP(ctx context.Context, staffID uuid.UUID, code string, now time.Time) (ports.Proof, error) {
	f, err := s.Store.TOTPFactor(ctx, staffID)
	if errors.Is(err, ports.ErrStaffNotFound) {
		return ports.Proof{}, errWrongCode
	}
	if err != nil {
		return ports.Proof{}, fmt.Errorf("stafflogin: factor: %w", err)
	}
	secret, err := s.Sealer.Open(f.Sealed, staff.FactorAAD(f.ID.String()))
	if err != nil {
		return ports.Proof{}, fmt.Errorf("stafflogin: open factor: %w", err)
	}
	step, ok := totp.Verify(secret, code, now, f.LastStep)
	if !ok {
		return ports.Proof{}, errWrongCode
	}
	return ports.Proof{FactorID: &f.ID, Step: &step}, nil
}

// active loads a live session and its ACTIVE staff member.
func (s *Service) active(ctx context.Context, handle string, now time.Time) (staff.Session, staff.Account, error) {
	if handle == "" || len(handle) > 128 {
		return staff.Session{}, staff.Account{}, ErrSessionInactive
	}
	sess, err := s.Store.SessionByHandle(ctx, staff.HashOpaque("session", handle))
	if errors.Is(err, ports.ErrStaffNotFound) {
		return staff.Session{}, staff.Account{}, ErrSessionInactive
	}
	if err != nil {
		return staff.Session{}, staff.Account{}, fmt.Errorf("stafflogin: session: %w", err)
	}
	if !sess.Active(now) {
		return staff.Session{}, staff.Account{}, ErrSessionInactive
	}
	acc, err := s.Store.ByID(ctx, sess.StaffID)
	if err != nil {
		return staff.Session{}, staff.Account{}, fmt.Errorf("stafflogin: staff: %w", err)
	}
	if acc.Status != staff.StatusActive {
		return staff.Session{}, staff.Account{}, ErrSessionInactive
	}
	return sess, acc, nil
}

// TokenResult is an ops token.
type TokenResult struct {
	AccessToken string
	ExpiresIn   time.Duration
}

// Token issues a 5-minute ops token for a live session, with the roles live now.
func (s *Service) Token(ctx context.Context, handle string) (TokenResult, error) {
	now := s.now()
	sess, acc, err := s.active(ctx, handle, now)
	if err != nil {
		return TokenResult{}, err
	}
	roles, err := s.Store.ActiveRoles(ctx, acc.ID, now)
	if err != nil {
		return TokenResult{}, fmt.Errorf("stafflogin: roles: %w", err)
	}
	if err := s.Store.TouchSession(ctx, sess.ID, now); err != nil {
		return TokenResult{}, err
	}
	tok, err := s.Tokens.SignOps(ports.OpsTokenClaims{
		StaffID: acc.ID.String(), SessionID: sess.ID.String(), Roles: roles, PermVer: opsauth.PolicyVersion,
		AuthTime: sess.AuthTime, MFAAt: sess.MFAAt, AMR: sess.AMR,
	}, now)
	if err != nil {
		return TokenResult{}, fmt.Errorf("stafflogin: sign: %w", err)
	}
	return TokenResult{AccessToken: tok, ExpiresIn: staff.TokenTTL}, nil
}

// StepUp refreshes the MFA time of a session with a TOTP or recovery code.
// Each guess is reserved on the session first; after staff.MaxStepUpFailures
// wrong codes the session is revoked and the operator signs in again.
func (s *Service) StepUp(ctx context.Context, handle, code string, c Client) (time.Time, error) {
	if code == "" || len(code) > 32 {
		return time.Time{}, ErrInvalidInput
	}
	now := s.now()
	sess, acc, err := s.active(ctx, handle, now)
	if err != nil {
		return time.Time{}, err
	}
	allowed, err := s.Store.LoginAllowed(ctx, acc, c.source(), now)
	if err != nil {
		return time.Time{}, fmt.Errorf("stafflogin: login gate: %w", err)
	}
	if !allowed {
		s.count("stepup_invalid")
		return time.Time{}, ErrInvalidCredentials
	}
	reserved, err := s.Store.ReserveStepUp(ctx, sess.ID)
	if err != nil {
		return time.Time{}, err
	}
	if !reserved {
		s.count("stepup_invalid")
		return time.Time{}, ErrSessionInactive
	}
	var proof ports.Proof
	method := staff.AMROTP
	if len(code) == totp.Digits {
		proof, err = s.checkTOTP(ctx, acc.ID, code, now)
	} else {
		proof, err = s.checkRecovery(ctx, acc.ID, code)
		method = staff.AMRRecovery
	}
	if errors.Is(err, errWrongCode) {
		s.count("stepup_invalid")
		if err := s.fail(ctx, acc, "step_up", c, &sess.ID, now); err != nil {
			return time.Time{}, err
		}
		if _, err := s.Store.StepUpMiss(ctx, sess.ID, now); err != nil {
			return time.Time{}, err
		}
		return time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return time.Time{}, err
	}
	e := staff.OperatorEntry(acc.ID, staff.ActionStepUp, "ops_session", sess.ID.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.OpsSessionID = &sess.ID
	e.Details = map[string]any{"method": method}
	if err := s.Store.StepUp(ctx, sess.ID, proof, now, e); errors.Is(err, ports.ErrStaffConflict) {
		s.count("stepup_invalid")
		return time.Time{}, ErrInvalidCredentials
	} else if err != nil {
		return time.Time{}, fmt.Errorf("stafflogin: step-up: %w", err)
	}
	s.count("stepup_ok")
	return now, nil
}

// Logout revokes the session of handle. Unknown or ended sessions are fine.
func (s *Service) Logout(ctx context.Context, handle string) error {
	if handle == "" || len(handle) > 128 {
		return nil
	}
	sess, err := s.Store.SessionByHandle(ctx, staff.HashOpaque("session", handle))
	if errors.Is(err, ports.ErrStaffNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stafflogin: session: %w", err)
	}
	e := staff.OperatorEntry(sess.StaffID, staff.ActionLogout, "ops_session", sess.ID.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.OpsSessionID = &sess.ID
	return s.Store.RevokeSession(ctx, sess.ID, staff.RevokeLogout, s.now(), &e)
}
