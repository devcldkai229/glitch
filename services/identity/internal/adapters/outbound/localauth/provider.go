// Package localauth is Identity's own credential store and token issuer
// (GL-ADR-065): argon2id passwords, one-time email codes,
// RS256 access tokens and rotating refresh tokens. Nothing here calls an
// external identity provider.
package localauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Provider implements ports.CredentialProvider and ports.TokenSessions.
type Provider struct {
	Store      *Store
	Hasher     *Hasher
	Signer     *Signer
	Mail       ports.TransactionalEmail // nil → register/reset answer ErrAuthUnavailable
	RefreshTTL time.Duration            // default 30 days
	Now        func() time.Time
}

var (
	_ ports.CredentialProvider = (*Provider)(nil)
	_ ports.TokenSessions      = (*Provider)(nil)
)

func (p *Provider) now() time.Time {
	if p.Now != nil {
		return p.Now().UTC()
	}
	return time.Now().UTC()
}

func (p *Provider) refreshTTL() time.Duration {
	if p.RefreshTTL > 0 {
		return p.RefreshTTL
	}
	return 30 * 24 * time.Hour
}

func normalize(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// SignUp creates (or, while unverified, refreshes) an account and emails a code.
func (p *Provider) SignUp(ctx context.Context, email, password string) (ports.SignUpResult, error) {
	if p.Mail == nil {
		return ports.SignUpResult{}, ports.ErrAuthUnavailable
	}
	norm := normalize(email)
	hash, err := p.Hasher.Hash(ctx, password)
	if err != nil {
		return ports.SignUpResult{}, unavailable(ctx, "hash", err)
	}
	code, err := newCode()
	if err != nil {
		return ports.SignUpResult{}, unavailable(ctx, "code", err)
	}
	ticket, binding, err := newTicket()
	if err != nil {
		return ports.SignUpResult{}, unavailable(ctx, "ticket", err)
	}
	// Codes are hashed with the normalized email (known before the insert).
	id, taken, notify, err := p.Store.registerPending(ctx, strings.TrimSpace(email), norm, hash, codeHash(norm, purposeVerify, code), binding, p.now())
	if errors.Is(err, errThrottled) {
		return ports.SignUpResult{}, ports.ErrAuthRateLimited
	}
	if err != nil {
		return ports.SignUpResult{}, unavailable(ctx, "register", err)
	}
	if taken {
		// Same answer as a new registration, so register cannot tell which
		// emails have accounts. The owner gets a notice instead of a code (at
		// most one per hour), and the decoy ticket matches no code. A mail
		// failure here is logged, not returned: a 503 only for existing
		// accounts would reveal them.
		if notify {
			if err := p.Mail.SendNotice(ctx, norm, ports.EmailNoticeAccountExists); err != nil {
				mailFailures.Inc()
				obs.Logf(ctx, "auth: account-exists notice failed: %v", err)
			}
		}
		return ports.SignUpResult{UserConfirmed: false, VerificationTicket: ticket}, nil
	}
	if err := p.Mail.SendCode(ctx, norm, ports.EmailCodeVerify, code); err != nil {
		mailFailures.Inc()
		return ports.SignUpResult{}, unavailable(ctx, "mail", err)
	}
	return ports.SignUpResult{UserConfirmed: false, UserSub: id.String(), VerificationTicket: ticket}, nil
}

// ConfirmSignUp verifies the email with the emailed code and the ticket that
// SignUp returned to the registering client. A wrong ticket counts as a wrong
// code (same answer, same attempt budget).
func (p *Provider) ConfirmSignUp(ctx context.Context, email, code, ticket string) error {
	norm := normalize(email)
	a, err := p.Store.accountByEmail(ctx, norm)
	if err != nil && !errors.Is(err, errNoAccount) {
		return unavailable(ctx, "load account", err)
	}
	// Unknown, already verified and inactive accounts all answer "invalid
	// code", like a wrong code, so verify cannot be used to probe emails.
	if err != nil || a.VerifiedAt != nil || a.Status != "ACTIVE" {
		return ports.ErrInvalidCode
	}
	now := p.now()
	want := codeHash(norm, purposeVerify, strings.TrimSpace(code))
	err = p.Store.consumeCode(ctx, a.ID, purposeVerify, matchVerify(want, ticket), now, func(tx pgx.Tx) error {
		return markVerified(ctx, tx, a.ID, now)
	})
	return codeErr(ctx, err)
}

// ResendConfirmationCode emails a fresh verification code (at most once a
// minute). Unknown, verified and inactive accounts get the same silent success
// as a sent code, so resend cannot be used to probe emails.
func (p *Provider) ResendConfirmationCode(ctx context.Context, email string) error {
	if p.Mail == nil {
		return ports.ErrAuthUnavailable
	}
	norm := normalize(email)
	a, err := p.Store.accountByEmail(ctx, norm)
	if errors.Is(err, errNoAccount) {
		return nil
	}
	if err != nil {
		return unavailable(ctx, "load account", err)
	}
	if a.VerifiedAt != nil || a.Status != "ACTIVE" {
		return nil
	}
	return p.sendNewCode(ctx, a.ID, norm, purposeVerify, ports.EmailCodeVerify)
}

func (p *Provider) sendNewCode(ctx context.Context, id uuid.UUID, norm, purpose, mailPurpose string) error {
	code, err := newCode()
	if err != nil {
		return unavailable(ctx, "code", err)
	}
	if err := p.Store.issueCode(ctx, id, purpose, codeHash(norm, purpose, code), p.now()); err != nil {
		if errors.Is(err, errThrottled) {
			// Silent: a 429 here would only happen for real accounts.
			return nil
		}
		return unavailable(ctx, "issue code", err)
	}
	if err := p.Mail.SendCode(ctx, norm, mailPurpose, code); err != nil {
		mailFailures.Inc()
		return unavailable(ctx, "mail", err)
	}
	return nil
}

// InitiatePasswordAuth checks email+password and issues tokens.
func (p *Provider) InitiatePasswordAuth(ctx context.Context, email, password string) (ports.AuthTokens, error) {
	a, err := p.Store.accountByEmail(ctx, normalize(email))
	if errors.Is(err, errNoAccount) {
		p.Hasher.VerifyDummy(ctx, password)
		logins.WithLabelValues("invalid").Inc()
		return ports.AuthTokens{}, ports.ErrNotAuthorized
	}
	if err != nil {
		return ports.AuthTokens{}, unavailable(ctx, "load account", err)
	}
	now := p.now()
	source := sourceHash(auth.ClientIPFrom(ctx))
	allowed, err := p.Store.loginAllowed(ctx, a, source, now)
	if err != nil {
		return ports.AuthTokens{}, unavailable(ctx, "login gate", err)
	}
	if !allowed {
		// Same work and same answer as a wrong password: a distinct status
		// (or a fast reply) would tell an attacker that the email exists.
		p.Hasher.VerifyDummy(ctx, password)
		logins.WithLabelValues("locked").Inc()
		return ports.AuthTokens{}, ports.ErrNotAuthorized
	}
	if a.PasswordHash == nil || a.Status != "ACTIVE" {
		p.Hasher.VerifyDummy(ctx, password)
		logins.WithLabelValues("invalid").Inc()
		return ports.AuthTokens{}, ports.ErrNotAuthorized
	}
	ok, err := p.Hasher.Verify(ctx, password, *a.PasswordHash)
	if err != nil && !errors.Is(err, ErrBadHash) {
		return ports.AuthTokens{}, unavailable(ctx, "verify", err)
	}
	if !ok {
		if err := p.Store.loginFailed(ctx, a, source, now); err != nil {
			return ports.AuthTokens{}, unavailable(ctx, "count failure", err)
		}
		logins.WithLabelValues("invalid").Inc()
		return ports.AuthTokens{}, ports.ErrNotAuthorized
	}
	// Only after the password is right, so this does not reveal accounts.
	if a.VerifiedAt == nil {
		logins.WithLabelValues("unconfirmed").Inc()
		return ports.AuthTokens{}, ports.ErrUserNotConfirmed
	}
	if err := p.Store.loginSucceeded(ctx, a.ID, source); err != nil {
		return ports.AuthTokens{}, unavailable(ctx, "reset failures", err)
	}
	logins.WithLabelValues("ok").Inc()
	return p.IssueSession(ctx, a.ID, now)
}

// ErrAccountBlocked is returned by IssueSession when the profile is
// suspended, deactivated or deleted. It wraps ports.ErrNotAuthorized.
var ErrAccountBlocked = fmt.Errorf("%w: account blocked", ports.ErrNotAuthorized)

// IssueSession starts a new refresh family for accountID and returns tokens.
// authTime is the moment the user proved who they are (password, Google).
func (p *Provider) IssueSession(ctx context.Context, accountID uuid.UUID, authTime time.Time) (ports.AuthTokens, error) {
	now := p.now()
	blocked, err := p.Store.profileBlocked(ctx, nil, p.Signer.Issuer(), accountID)
	if err != nil {
		return ports.AuthTokens{}, unavailable(ctx, "profile status", err)
	}
	if blocked {
		logins.WithLabelValues("blocked").Inc()
		return ports.AuthTokens{}, ErrAccountBlocked
	}
	refresh, hash, err := newRefreshToken()
	if err != nil {
		return ports.AuthTokens{}, unavailable(ctx, "refresh", err)
	}
	family, err := p.Store.newFamily(ctx, accountID, hash, authTime, now, now.Add(p.refreshTTL()))
	if err != nil {
		return ports.AuthTokens{}, unavailable(ctx, "store refresh", err)
	}
	return p.tokens(accountID, family, authTime, now, refresh)
}

func (p *Provider) tokens(accountID, family uuid.UUID, authTime, now time.Time, refresh string) (ports.AuthTokens, error) {
	access, err := p.Signer.Sign(accountID.String(), family.String(), authTime, now)
	if err != nil {
		return ports.AuthTokens{}, ports.ErrAuthUnavailable
	}
	return ports.AuthTokens{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int32(p.Signer.AccessTTL() / time.Second),
		TokenType:    "Bearer",
	}, nil
}

// ForgotPassword emails a reset code. Unknown, disabled or throttled emails
// return nil, so the response never reveals whether an account exists.
func (p *Provider) ForgotPassword(ctx context.Context, email string) error {
	if p.Mail == nil {
		return ports.ErrAuthUnavailable
	}
	norm := normalize(email)
	a, err := p.Store.accountByEmail(ctx, norm)
	if errors.Is(err, errNoAccount) {
		return nil
	}
	if err != nil {
		return unavailable(ctx, "load account", err)
	}
	if a.Status != "ACTIVE" {
		return nil
	}
	err = p.sendNewCode(ctx, a.ID, norm, purposeReset, ports.EmailCodeReset)
	if errors.Is(err, ports.ErrAuthRateLimited) {
		return nil
	}
	return err
}

// ConfirmForgotPassword checks the reset code and sets newPassword. Every
// refresh token of the account is revoked; the email counts as verified.
func (p *Provider) ConfirmForgotPassword(ctx context.Context, email, code, newPassword string) error {
	norm := normalize(email)
	a, err := p.Store.accountByEmail(ctx, norm)
	if errors.Is(err, errNoAccount) {
		return ports.ErrInvalidCode
	}
	if err != nil {
		return unavailable(ctx, "load account", err)
	}
	if a.Status != "ACTIVE" {
		return ports.ErrInvalidCode
	}
	now := p.now()
	want := codeHash(norm, purposeReset, strings.TrimSpace(code))
	// The new password is hashed only after the code matched, so a wrong code
	// answers as fast for real accounts as for unknown ones.
	err = p.Store.consumeCode(ctx, a.ID, purposeReset, equalHash(want), now, func(tx pgx.Tx) error {
		hash, err := p.Hasher.Hash(ctx, newPassword)
		if err != nil {
			return fmt.Errorf("localauth: hash: %w", err)
		}
		return setPassword(ctx, tx, a.ID, hash, now)
	})
	return codeErr(ctx, err)
}

// Refresh rotates a refresh token (see Store.rotate for reuse detection).
func (p *Provider) Refresh(ctx context.Context, refreshToken string) (ports.AuthTokens, error) {
	old, ok := hashRefresh(refreshToken)
	if !ok {
		return ports.AuthTokens{}, ports.ErrInvalidRefresh
	}
	next, nextHash, err := newRefreshToken()
	if err != nil {
		return ports.AuthTokens{}, unavailable(ctx, "refresh", err)
	}
	now := p.now()
	accountID, family, authTime, err := p.Store.rotate(ctx, p.Signer.Issuer(), old, nextHash, now, p.refreshTTL())
	switch {
	case errors.Is(err, errRefreshUsed):
		refreshReuse.Inc()
		obs.Logf(ctx, "auth: refresh token reuse detected; family revoked")
		return ports.AuthTokens{}, ports.ErrInvalidRefresh
	case errors.Is(err, errRefreshBad):
		return ports.AuthTokens{}, ports.ErrInvalidRefresh
	case err != nil:
		return ports.AuthTokens{}, unavailable(ctx, "rotate", err)
	}
	return p.tokens(accountID, family, authTime, now, next)
}

// Revoke ends the refresh family of refreshToken.
func (p *Provider) Revoke(ctx context.Context, refreshToken string) error {
	h, ok := hashRefresh(refreshToken)
	if !ok {
		return nil
	}
	if err := p.Store.revokeFamily(ctx, h, p.now()); err != nil {
		return unavailable(ctx, "revoke", err)
	}
	return nil
}

func codeErr(ctx context.Context, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errCodeInvalid):
		return ports.ErrInvalidCode
	default:
		return unavailable(ctx, "consume code", err)
	}
}

func unavailable(ctx context.Context, op string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return ports.ErrAuthUnavailable
	}
	obs.Logf(ctx, "auth: %s: %v", op, err)
	return fmt.Errorf("%w: %s", ports.ErrAuthUnavailable, op)
}

// newCode returns a uniformly random 6-digit code.
func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// sourceHash identifies a login source (client IP) without storing the IP.
// An unknown IP is one shared source.
func sourceHash(ip string) []byte {
	if ip == "" {
		ip = "unknown"
	}
	sum := sha256.Sum256([]byte("glitch-login-source\x00" + ip))
	return sum[:]
}

// codeHash binds a code to its email and purpose.
func codeHash(norm, purpose, code string) []byte {
	sum := sha256.Sum256([]byte("glitch-auth-code\x00" + norm + "\x00" + purpose + "\x00" + code))
	return sum[:]
}

func equalHash(want []byte) func(stored, binding []byte) bool {
	return func(stored, _ []byte) bool { return subtle.ConstantTimeCompare(stored, want) == 1 }
}

// matchVerify accepts the code only with the registration's ticket. Codes
// issued before binding existed (NULL) need no ticket.
func matchVerify(want []byte, ticket string) func(stored, binding []byte) bool {
	got := ticketHash(ticket)
	return func(stored, binding []byte) bool {
		codeOK := subtle.ConstantTimeCompare(stored, want) == 1
		bindOK := binding == nil || subtle.ConstantTimeCompare(binding, got) == 1
		return codeOK && bindOK
	}
}

// Registration tickets: 32 random bytes, base64url; only SHA-256 is stored.
func newTicket() (ticket string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	ticket = base64.RawURLEncoding.EncodeToString(b)
	return ticket, ticketHash(ticket), nil
}

func ticketHash(ticket string) []byte {
	sum := sha256.Sum256([]byte("glitch-register-ticket\x00" + strings.TrimSpace(ticket)))
	return sum[:]
}

// Refresh tokens are 32 random bytes, base64url, prefixed so leaks are greppable.
const refreshPrefix = "glr_"

func newRefreshToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = refreshPrefix + base64.RawURLEncoding.EncodeToString(b)
	h, _ := hashRefresh(token)
	return token, h, nil
}

func hashRefresh(token string) ([]byte, bool) {
	token = strings.TrimSpace(token)
	if !strings.HasPrefix(token, refreshPrefix) || len(token) != len(refreshPrefix)+43 {
		return nil, false
	}
	sum := sha256.Sum256([]byte(token))
	return sum[:], true
}

var _ ports.ExternalAccounts = (*Provider)(nil)

// LinkGoogle implements ports.ExternalAccounts. Only Google-verified emails link.
func (p *Provider) LinkGoogle(ctx context.Context, id ports.GoogleIdentity, now time.Time) (uuid.UUID, error) {
	email := normalize(id.Email)
	if !id.EmailVerified || id.Subject == "" || email == "" || len(id.Subject) > 255 {
		return uuid.Nil, ports.ErrNotAuthorized
	}
	acct, err := p.Store.linkGoogle(ctx, id.Subject, email, now)
	if errors.Is(err, errNoAccount) {
		return uuid.Nil, ports.ErrNotAuthorized
	}
	if err != nil {
		return uuid.Nil, unavailable(ctx, "link google", err)
	}
	return acct, nil
}
