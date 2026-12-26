package integration_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/localauth"
	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// codeMail captures codes instead of sending mail.
type codeMail struct {
	mu      sync.Mutex
	codes   map[string]string // email|purpose → last code (or "notice")
	sent    int
	notices int
}

func (m *codeMail) SendNotice(_ context.Context, to, notice string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.codes == nil {
		m.codes = map[string]string{}
	}
	m.codes[to+"|"+notice] = "notice"
	m.notices++
	return nil
}
func (m *codeMail) SendCode(_ context.Context, to, purpose, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.codes == nil {
		m.codes = map[string]string{}
	}
	m.codes[to+"|"+purpose] = code
	m.sent++
	return nil
}
func (m *codeMail) has(to, purpose string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.codes[to+"|"+purpose]
	return c, ok
}

func (m *codeMail) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sent
}

func (m *codeMail) code(to, purpose string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.codes[to+"|"+purpose]
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newProvider(t *testing.T) (*localauth.Provider, *codeMail, *clock, *localauth.Signer) {
	t.Helper()
	e := newAuthEnv(t)
	return e.p, e.mail, e.clk, e.signer
}

// authEnv is a migrated database with a local auth provider on it.
type authEnv struct {
	p      *localauth.Provider
	mail   *codeMail
	clk    *clock
	signer *localauth.Signer
	db     *pgadapter.DB
	pg     *pgadapter.ProfileRepo
}

func newAuthEnv(t *testing.T) authEnv {
	t.Helper()
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, pg := migrateAndRepo(t, dsn)
	db, err := pgadapter.Open(context.Background(), pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	path := filepath.Join(t.TempDir(), "signer")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	signer, err := localauth.NewSigner(localauth.SignerConfig{Issuer: "https://auth.glitch.local", ClientID: "glitch-web", KeyFile: path})
	if err != nil {
		t.Fatal(err)
	}
	hasher, err := localauth.NewHasher(2)
	if err != nil {
		t.Fatal(err)
	}
	mail := &codeMail{}
	clk := &clock{t: time.Now().UTC().Truncate(time.Microsecond)}
	p := &localauth.Provider{Store: localauth.NewStore(db.Pool), Hasher: hasher, Signer: signer, Mail: mail, Now: clk.now}
	return authEnv{p: p, mail: mail, clk: clk, signer: signer, db: db, pg: pg}
}

func TestLocalAuthRegisterVerifyLoginRefresh(t *testing.T) {
	p, mail, clk, signer := newProvider(t)
	ctx := context.Background()
	const email, pw = "ana@example.com", "Correct-Horse-9"

	up, err := p.SignUp(ctx, "Ana@Example.com ", pw)
	ticket := up.VerificationTicket
	if err != nil || up.UserSub == "" || up.UserConfirmed {
		t.Fatalf("signup: %+v %v", up, err)
	}
	// Right password but unverified → unconfirmed; wrong password → not authorized.
	if _, err := p.InitiatePasswordAuth(ctx, email, pw); !errors.Is(err, ports.ErrUserNotConfirmed) {
		t.Fatalf("unverified login: %v", err)
	}
	if _, err := p.InitiatePasswordAuth(ctx, email, "nope-nope-nope"); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := p.ConfirmSignUp(ctx, email, "000000x", ticket); !errors.Is(err, ports.ErrInvalidCode) {
		t.Fatalf("bad code: %v", err)
	}
	if err := p.ConfirmSignUp(ctx, email, mail.code(email, ports.EmailCodeVerify), "wrong-ticket"); !errors.Is(err, ports.ErrInvalidCode) {
		t.Fatalf("right code, wrong ticket: %v", err)
	}
	if err := p.ConfirmSignUp(ctx, email, mail.code(email, ports.EmailCodeVerify), ticket); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	// No enumeration: verified, unknown and wrong-code all answer "invalid code".
	if err := p.ConfirmSignUp(ctx, email, "123456", ticket); !errors.Is(err, ports.ErrInvalidCode) {
		t.Fatalf("second confirm: %v", err)
	}
	if err := p.ConfirmSignUp(ctx, "ghost@example.com", "123456", ticket); !errors.Is(err, ports.ErrInvalidCode) {
		t.Fatalf("confirm unknown: %v", err)
	}
	// Registering a taken email answers like a new account and mails the owner a notice.
	dup, err := p.SignUp(ctx, email, "Someone-Else-123")
	if err != nil || dup.VerificationTicket == "" || dup.UserSub != "" {
		t.Fatalf("duplicate signup: %+v %v", dup, err)
	}
	if _, ok := mail.has(email, ports.EmailNoticeAccountExists); !ok {
		t.Fatal("owner must get an account-exists notice")
	}
	if _, err := p.InitiatePasswordAuth(ctx, email, "Someone-Else-123"); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("duplicate signup must not change the password: %v", err)
	}
	if _, err := p.InitiatePasswordAuth(ctx, "ghost@example.com", pw); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("unknown email: %v", err)
	}

	tok, err := p.InitiatePasswordAuth(ctx, email, pw)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	v := &auth.KeySetVerifier{Issuer: "https://auth.glitch.local", ClientID: "glitch-web", Key: signer.PublicKey}
	c, err := v.Verify(ctx, tok.AccessToken)
	if err != nil || c.Subject != up.UserSub {
		t.Fatalf("access token: %+v %v", c, err)
	}

	// Rotation: a fresh token works; two refreshes inside the race grace both work.
	r1, err := p.Refresh(ctx, tok.RefreshToken)
	if err != nil || r1.RefreshToken == tok.RefreshToken {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := p.Refresh(ctx, tok.RefreshToken); err != nil {
		t.Fatalf("refresh race inside grace must succeed: %v", err)
	}
	// Reuse after the grace window revokes the whole family, including r1.
	clk.add(time.Minute)
	if _, err := p.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("reuse: %v", err)
	}
	if _, err := p.Refresh(ctx, r1.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("family must be revoked after reuse: %v", err)
	}

	// Logout ends the family.
	tok2, _ := p.InitiatePasswordAuth(ctx, email, pw)
	if err := p.Revoke(ctx, tok2.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Refresh(ctx, tok2.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("after logout: %v", err)
	}
	if _, err := p.Refresh(ctx, "glr_not-a-real-token"); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("garbage refresh: %v", err)
	}

	// Expired refresh token.
	tok3, _ := p.InitiatePasswordAuth(ctx, email, pw)
	clk.add(31 * 24 * time.Hour)
	if _, err := p.Refresh(ctx, tok3.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("expired refresh: %v", err)
	}
}

func TestLocalAuthPasswordResetAndLockout(t *testing.T) {
	p, mail, clk, _ := newProvider(t)
	ctx := context.Background()
	const email, pw, pw2 = "bo@example.com", "First-Pass-123", "Second-Pass-456"
	up, err := p.SignUp(ctx, email, pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ConfirmSignUp(ctx, email, mail.code(email, ports.EmailCodeVerify), up.VerificationTicket); err != nil {
		t.Fatal(err)
	}
	live, err := p.InitiatePasswordAuth(ctx, email, pw)
	if err != nil {
		t.Fatal(err)
	}

	// Unknown email: same success, no mail.
	before := mail.sent
	if err := p.ForgotPassword(ctx, "nobody@example.com"); err != nil || mail.sent != before {
		t.Fatalf("unknown forgot: err=%v sent=%d", err, mail.sent-before)
	}
	if err := p.ForgotPassword(ctx, email); err != nil {
		t.Fatal(err)
	}
	// Five wrong codes kill the code, even the right one afterwards.
	right := mail.code(email, ports.EmailCodeReset)
	for i := 0; i < 5; i++ {
		if err := p.ConfirmForgotPassword(ctx, email, "999999", pw2); !errors.Is(err, ports.ErrInvalidCode) {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}
	if err := p.ConfirmForgotPassword(ctx, email, right, pw2); !errors.Is(err, ports.ErrInvalidCode) {
		t.Fatalf("code must be dead after 5 attempts: %v", err)
	}
	// A new code is throttled for a minute (silently, no enumeration).
	sent := mail.sent
	if err := p.ForgotPassword(ctx, email); err != nil || mail.sent != sent {
		t.Fatalf("throttled forgot: err=%v", err)
	}
	clk.add(61 * time.Second)
	if err := p.ForgotPassword(ctx, email); err != nil {
		t.Fatal(err)
	}
	if err := p.ConfirmForgotPassword(ctx, email, mail.code(email, ports.EmailCodeReset), pw2); err != nil {
		t.Fatalf("reset: %v", err)
	}
	// Password change revokes existing sessions; old password no longer works.
	if _, err := p.Refresh(ctx, live.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("session after reset: %v", err)
	}
	if _, err := p.InitiatePasswordAuth(ctx, email, pw); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("old password: %v", err)
	}
	if _, err := p.InitiatePasswordAuth(ctx, email, pw2); err != nil {
		t.Fatalf("new password: %v", err)
	}

	// Ten wrong passwords lock the account for 15 minutes, even for the right
	// one. While locked the answer equals a wrong password or an unknown email
	// (no account enumeration through a distinct status).
	for i := 0; i < 10; i++ {
		_, _ = p.InitiatePasswordAuth(ctx, email, "wrong-wrong-wrong")
	}
	if _, err := p.InitiatePasswordAuth(ctx, email, pw2); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("locked: %v", err)
	}
	if _, err := p.InitiatePasswordAuth(ctx, "nobody@example.com", pw2); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("unknown email: %v", err)
	}
	clk.add(16 * time.Minute)
	if _, err := p.InitiatePasswordAuth(ctx, email, pw2); err != nil {
		t.Fatalf("after lock expiry: %v", err)
	}

	// Resend: unknown and verified answer like a sent code, and nothing is mailed.
	sentBefore := mail.count()
	if err := p.ResendConfirmationCode(ctx, "nobody@example.com"); err != nil {
		t.Fatalf("resend unknown: %v", err)
	}
	if err := p.ResendConfirmationCode(ctx, email); err != nil {
		t.Fatalf("resend verified: %v", err)
	}
	if mail.count() != sentBefore {
		t.Fatal("resend for unknown or verified accounts must not send mail")
	}
}

func TestLocalAuthResendThrottle(t *testing.T) {
	p, mail, clk, _ := newProvider(t)
	ctx := context.Background()
	if _, err := p.SignUp(ctx, "cy@example.com", "Third-Pass-789"); err != nil {
		t.Fatal(err)
	}
	sent := mail.count()
	// Throttled resends succeed silently (a 429 would reveal the account) but send nothing.
	if err := p.ResendConfirmationCode(ctx, "cy@example.com"); err != nil || mail.count() != sent {
		t.Fatalf("immediate resend: %v (sent %d -> %d)", err, sent, mail.count())
	}
	clk.add(61 * time.Second)
	if err := p.ResendConfirmationCode(ctx, "cy@example.com"); err != nil || mail.count() != sent+1 {
		t.Fatalf("resend after a minute: %v", err)
	}
}

// A second registration of an unverified email (possibly an attacker with
// their own password) must not let the inbox owner verify that password, and
// cannot be repeated faster than the resend gap.
func TestLocalAuthReRegistrationCannotTakeOverVerification(t *testing.T) {
	p, mail, clk, _ := newProvider(t)
	ctx := context.Background()
	const email, ownerPW, attackerPW = "dee@example.com", "Owner-Pass-1234", "Attacker-Pass-99"
	owner, err := p.SignUp(ctx, email, ownerPW)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.SignUp(ctx, email, attackerPW); !errors.Is(err, ports.ErrAuthRateLimited) {
		t.Fatalf("re-register inside the resend gap: %v", err)
	}
	clk.add(61 * time.Second)
	attacker, err := p.SignUp(ctx, email, attackerPW)
	if err != nil {
		t.Fatal(err)
	}
	newest := mail.code(email, ports.EmailCodeVerify)
	// The owner types the newest emailed code into their own (older) page.
	if err := p.ConfirmSignUp(ctx, email, newest, owner.VerificationTicket); !errors.Is(err, ports.ErrInvalidCode) {
		t.Fatalf("old ticket must not verify the newer registration: %v", err)
	}
	// The attacker has the ticket but not the inbox.
	if err := p.ConfirmSignUp(ctx, email, "000000", attacker.VerificationTicket); !errors.Is(err, ports.ErrInvalidCode) {
		t.Fatalf("attacker without the code: %v", err)
	}
	if _, err := p.InitiatePasswordAuth(ctx, email, attackerPW); !errors.Is(err, ports.ErrUserNotConfirmed) {
		t.Fatalf("attacker password must stay unverified: %v", err)
	}
	// A resend keeps the binding of the registration it belongs to.
	clk.add(61 * time.Second)
	if err := p.ResendConfirmationCode(ctx, email); err != nil {
		t.Fatal(err)
	}
	if err := p.ConfirmSignUp(ctx, email, mail.code(email, ports.EmailCodeVerify), owner.VerificationTicket); !errors.Is(err, ports.ErrInvalidCode) {
		t.Fatalf("resent code with the old ticket: %v", err)
	}
}

func TestLocalAuthLinkGoogle(t *testing.T) {
	p, mail, _, _ := newProvider(t)
	ctx := context.Background()
	now := time.Now().UTC()

	// New Google user → new verified account without password; same subject → same account.
	a1, err := p.LinkGoogle(ctx, ports.GoogleIdentity{Subject: "g-1", Email: "new@example.com", EmailVerified: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	again, err := p.LinkGoogle(ctx, ports.GoogleIdentity{Subject: "g-1", Email: "new@example.com", EmailVerified: true}, now)
	if err != nil || again != a1 {
		t.Fatalf("relink: %v %v", again, err)
	}
	if _, err := p.InitiatePasswordAuth(ctx, "new@example.com", "anything-at-all"); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("google-only account must have no password: %v", err)
	}

	// Verified password account with the same email → linked, password kept.
	const email, pw = "both@example.com", "Both-Pass-1234"
	up, _ := p.SignUp(ctx, email, pw)
	_ = p.ConfirmSignUp(ctx, email, mail.code(email, ports.EmailCodeVerify), up.VerificationTicket)
	a2, err := p.LinkGoogle(ctx, ports.GoogleIdentity{Subject: "g-2", Email: email, EmailVerified: true}, now)
	if err != nil || a2.String() != up.UserSub {
		t.Fatalf("link existing: %v %v", a2, err)
	}
	if _, err := p.InitiatePasswordAuth(ctx, email, pw); err != nil {
		t.Fatalf("verified password must survive linking: %v", err)
	}

	// Pre-hijack: a stranger registered the victim's email but never verified.
	// Google sign-in by the real owner claims it and wipes the stranger's password.
	const victim, strangerPW = "victim@example.com", "Stranger-Pass-1"
	if _, err := p.SignUp(ctx, victim, strangerPW); err != nil {
		t.Fatal(err)
	}
	if _, err := p.LinkGoogle(ctx, ports.GoogleIdentity{Subject: "g-3", Email: victim, EmailVerified: true}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := p.InitiatePasswordAuth(ctx, victim, strangerPW); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("stranger password must be gone: %v", err)
	}

	// Unverified Google email never links.
	if _, err := p.LinkGoogle(ctx, ports.GoogleIdentity{Subject: "g-4", Email: email, EmailVerified: false}, now); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("unverified google email: %v", err)
	}
}

// Expired refresh tokens and codes are deleted after the grace period; live
// sessions are untouched.
func TestLocalAuthPurgeExpired(t *testing.T) {
	p, mail, clk, _ := newProvider(t)
	ctx := context.Background()
	const email, pw = "eve@example.com", "Purge-Pass-1234"
	up, err := p.SignUp(ctx, email, pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ConfirmSignUp(ctx, email, mail.code(email, ports.EmailCodeVerify), up.VerificationTicket); err != nil {
		t.Fatal(err)
	}
	old, err := p.InitiatePasswordAuth(ctx, email, pw)
	if err != nil {
		t.Fatal(err)
	}
	purger := &localauth.Purger{Store: p.Store, Now: clk.now, Batch: 1}
	if r, c, err := purger.Once(ctx); err != nil || r != 0 || c != 0 {
		t.Fatalf("nothing is expired yet: %d %d %v", r, c, err)
	}
	clk.add(31*24*time.Hour + 25*time.Hour) // past the refresh TTL and the grace period
	live, err := p.InitiatePasswordAuth(ctx, email, pw)
	if err != nil {
		t.Fatal(err)
	}
	r, c, err := purger.Once(ctx)
	if err != nil || r < 1 || c < 1 {
		t.Fatalf("purge: refresh=%d codes=%d err=%v", r, c, err)
	}
	if _, err := p.Refresh(ctx, old.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("purged token: %v", err)
	}
	if _, err := p.Refresh(ctx, live.RefreshToken); err != nil {
		t.Fatalf("live session must survive the purge: %v", err)
	}
}
