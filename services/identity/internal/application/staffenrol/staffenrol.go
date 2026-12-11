// Package staffenrol turns an invitation into an ACTIVE staff account:
// accept the invite with a password, then confirm a TOTP factor and receive
// recovery codes once (contracts/ops/ops-auth.md, routes 6 and 7).
package staffenrol

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/totp"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

// TOTPIssuer is the issuer shown in authenticator apps.
const TOTPIssuer = "GLITCH Ops"

// Errors mapped by the HTTP adapter.
var (
	ErrInvalidTicket = errors.New("staffenrol: invalid ticket")   // 401
	ErrWeakPassword  = errors.New("staffenrol: weak password")    // 400
	ErrInvalidCode   = errors.New("staffenrol: invalid code")     // 401
	ErrConflict      = errors.New("staffenrol: account conflict") // 409
)

// Service holds the ports.
type Service struct {
	Store  ports.StaffStore
	Hasher ports.PasswordHasher
	Sealer ports.SecretSealer
	Now    func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Accepted is the result of accepting an invitation. TOTPURI holds the
// secret: show it once, never log it.
type Accepted struct {
	EnrolmentTicket string
	TOTPURI         string
}

// AcceptInvite sets the password of an invited account and starts TOTP
// enrolment. The invitation stays open until enrolment is confirmed, so an
// invitee whose enrolment ticket lapsed can start again; that restart must
// give the password already set, so a leaked invitation alone cannot take
// over the account. Each try counts against the invitation's guesses.
func (s *Service) AcceptInvite(ctx context.Context, inviteToken, password string) (Accepted, error) {
	if inviteToken == "" || len(inviteToken) > 128 {
		return Accepted{}, ErrInvalidTicket
	}
	if !register.ValidatePassword(password) {
		return Accepted{}, ErrWeakPassword
	}
	now := s.now()
	t, err := s.Store.ReserveTicketGuess(ctx, staff.TicketInvite, staff.HashOpaque(staff.TicketInvite, inviteToken), now)
	if errors.Is(err, ports.ErrStaffNotFound) {
		return Accepted{}, ErrInvalidTicket
	}
	if err != nil {
		return Accepted{}, fmt.Errorf("staffenrol: ticket: %w", err)
	}
	acc, err := s.Store.ByID(ctx, t.StaffID)
	if err != nil {
		return Accepted{}, fmt.Errorf("staffenrol: staff: %w", err)
	}
	// An ACTIVE account holds an open ticket only after an MFA reset; its
	// password is always set, so the branch below always checks it.
	if acc.Status != staff.StatusInvited && (acc.Status != staff.StatusActive || acc.PasswordHash == nil) {
		return Accepted{}, ErrConflict
	}
	var newHash *string
	restart := acc.PasswordHash != nil
	if restart {
		ok, err := s.Hasher.Verify(ctx, password, *acc.PasswordHash)
		if err != nil {
			return Accepted{}, fmt.Errorf("staffenrol: verify: %w", err)
		}
		if !ok {
			return Accepted{}, ErrInvalidTicket
		}
	} else {
		hash, err := s.Hasher.Hash(ctx, password)
		if err != nil {
			return Accepted{}, fmt.Errorf("staffenrol: hash: %w", err)
		}
		newHash = &hash
	}
	secret, err := totp.NewSecret()
	if err != nil {
		return Accepted{}, err
	}
	factorID := uuid.Must(uuid.NewV7())
	sealed, err := s.Sealer.Seal(secret, staff.FactorAAD(factorID.String()))
	if err != nil {
		return Accepted{}, fmt.Errorf("staffenrol: seal: %w", err)
	}
	ticket, err := staff.NewOpaque()
	if err != nil {
		return Accepted{}, err
	}
	e := staff.OperatorEntry(acc.ID, staff.ActionInviteAccept, "staff", acc.ID.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.Details = map[string]any{"restart": restart}
	err = s.Store.AcceptInvite(ctx, t.ID, ports.Enrolment{
		StaffID: acc.ID, PasswordHash: newHash,
		Factor:     staff.Factor{ID: factorID, StaffID: acc.ID, Kind: "TOTP", Sealed: sealed},
		TicketHash: staff.HashOpaque(staff.TicketEnrol, ticket), ExpiresAt: now.Add(staff.EnrolTicketTTL),
	}, now, e)
	if errors.Is(err, ports.ErrStaffConflict) {
		return Accepted{}, ErrConflict
	}
	if err != nil {
		return Accepted{}, fmt.Errorf("staffenrol: accept: %w", err)
	}
	return Accepted{EnrolmentTicket: ticket, TOTPURI: totp.URI(TOTPIssuer, acc.Email, secret)}, nil
}

// Enrol confirms the pending TOTP factor with its first code, activates the
// account and returns fresh recovery codes (shown once, stored as hashes).
func (s *Service) Enrol(ctx context.Context, enrolmentTicket, code string) ([]string, error) {
	if enrolmentTicket == "" || len(enrolmentTicket) > 128 {
		return nil, ErrInvalidTicket
	}
	now := s.now()
	// Counted before the code is checked (staff.MaxTicketGuesses per ticket).
	t, err := s.Store.ReserveTicketGuess(ctx, staff.TicketEnrol, staff.HashOpaque(staff.TicketEnrol, enrolmentTicket), now)
	if errors.Is(err, ports.ErrStaffNotFound) {
		return nil, ErrInvalidTicket
	}
	if err != nil {
		return nil, fmt.Errorf("staffenrol: ticket: %w", err)
	}
	f, err := s.Store.PendingFactor(ctx, t.StaffID)
	if errors.Is(err, ports.ErrStaffNotFound) {
		return nil, ErrInvalidTicket
	}
	if err != nil {
		return nil, fmt.Errorf("staffenrol: factor: %w", err)
	}
	secret, err := s.Sealer.Open(f.Sealed, staff.FactorAAD(f.ID.String()))
	if err != nil {
		return nil, fmt.Errorf("staffenrol: open factor: %w", err)
	}
	step, ok := totp.Verify(secret, code, now, nil)
	if !ok {
		return nil, ErrInvalidCode
	}
	codes, err := staff.NewRecoveryCodes(staff.RecoveryCodes)
	if err != nil {
		return nil, err
	}
	hashes := make([][]byte, len(codes))
	for i, c := range codes {
		hashes[i] = s.Sealer.MAC(staff.RecoveryCodeMessage(t.StaffID.String(), c))
	}
	e := staff.OperatorEntry(t.StaffID, staff.ActionEnrol, "staff", t.StaffID.String(), staff.OutcomeSucceeded, opsauth.PolicyVersion)
	e.Details = map[string]any{"factor": "TOTP"}
	err = s.Store.ConfirmEnrolment(ctx, t.ID, f.ID, step, hashes, now, e)
	if errors.Is(err, ports.ErrStaffConflict) {
		return nil, ErrConflict
	}
	if err != nil {
		return nil, fmt.Errorf("staffenrol: confirm: %w", err)
	}
	return codes, nil
}
