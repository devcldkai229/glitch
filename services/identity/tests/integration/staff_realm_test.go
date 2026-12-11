package integration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base32"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/localauth"
	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/opsintrospect"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffbootstrap"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffenrol"
	"github.com/devcldkai229/glitch/services/identity/internal/application/stafflogin"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffsuspend"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/staff"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/secretbox"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/totp"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/google/uuid"
)

const opsIssuer = "https://auth.glitch.local/ops"

type staffEnv struct {
	db        *pgadapter.DB
	repo      *pgadapter.StaffRepo
	clk       *clock
	signer    *localauth.Signer
	login     *stafflogin.Service
	enrol     *staffenrol.Service
	boot      *staffbootstrap.Handler
	introspec *opsintrospect.Handler
	box       *secretbox.Box
}

// Client IPs of the tests (hashes, as the HTTP adapter passes them).
var (
	src1 = stafflogin.Client{IPHash: bytes.Repeat([]byte{1}, 32)}
	src2 = stafflogin.Client{IPHash: bytes.Repeat([]byte{2}, 32)}
	src3 = stafflogin.Client{IPHash: bytes.Repeat([]byte{3}, 32)}
)

func newStaffEnv(t *testing.T) staffEnv {
	t.Helper()
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateAndRepo(t, dsn)
	db, err := pgadapter.Open(context.Background(), pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	path := filepath.Join(t.TempDir(), "ops-signer")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	signer, err := localauth.NewSigner(localauth.SignerConfig{Issuer: opsIssuer, ClientID: opsauth.Audience, AccessTTL: 5 * time.Minute, KeyFile: path})
	if err != nil {
		t.Fatal(err)
	}
	mfaKey := make([]byte, 32)
	_, _ = rand.Read(mfaKey)
	box, err := secretbox.New(mfaKey)
	if err != nil {
		t.Fatal(err)
	}
	hasher, err := localauth.NewHasher(2)
	if err != nil {
		t.Fatal(err)
	}
	clk := &clock{t: time.Now().UTC().Truncate(time.Second)}
	repo := pgadapter.NewStaffRepo(db)
	return staffEnv{
		db: db, repo: repo, clk: clk, signer: signer,
		login:     &stafflogin.Service{Store: repo, Hasher: hasher, Sealer: box, Tokens: signer.OpsTokens(), Now: clk.now},
		enrol:     &staffenrol.Service{Store: repo, Hasher: hasher, Sealer: box, Now: clk.now},
		boot:      &staffbootstrap.Handler{Store: repo, Now: clk.now},
		introspec: &opsintrospect.Handler{Store: repo, Now: clk.now},
		box:       box,
	}
}

func totpSecret(t *testing.T, uri string) []byte {
	t.Helper()
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	s, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(u.Query().Get("secret"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// enrolStaff bootstraps, accepts and enrols one admin; it returns the TOTP secret and recovery codes.
func enrolStaff(t *testing.T, e staffEnv, email string) ([]byte, []string) {
	t.Helper()
	ctx := context.Background()
	boot, err := e.boot.Handle(ctx, staffbootstrap.Input{Email: email, DisplayName: "Admin " + email[:1]})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	acc, err := e.enrol.AcceptInvite(ctx, boot.InviteToken, "Correct-Horse-9x")
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	secret := totpSecret(t, acc.TOTPURI)
	codes, err := e.enrol.Enrol(ctx, acc.EnrolmentTicket, totp.Code(secret, totp.StepAt(e.clk.now())))
	if err != nil {
		t.Fatalf("enrol: %v", err)
	}
	return secret, codes
}

func TestStaffRealmEndToEnd(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	const pw = "Correct-Horse-9x"

	// Bootstrap: an invited admin cannot sign in; a weak password is refused.
	boot, err := e.boot.Handle(ctx, staffbootstrap.Input{Email: "Ana@Ops.Example", DisplayName: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.login.Login(ctx, "ana@ops.example", pw, src1); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatalf("invited login: %v", err)
	}
	if _, err := e.enrol.AcceptInvite(ctx, boot.InviteToken, "short"); !errors.Is(err, staffenrol.ErrWeakPassword) {
		t.Fatalf("weak password: %v", err)
	}
	acc, err := e.enrol.AcceptInvite(ctx, boot.InviteToken, pw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(acc.TOTPURI, "otpauth://totp/") {
		t.Fatalf("uri %q", acc.TOTPURI)
	}
	secret := totpSecret(t, acc.TOTPURI)
	if _, err := e.enrol.Enrol(ctx, acc.EnrolmentTicket, totp.Code(secret, totp.StepAt(e.clk.now())+5)); !errors.Is(err, staffenrol.ErrInvalidCode) {
		t.Fatalf("wrong enrol code: %v", err)
	}
	enrolStep := totp.StepAt(e.clk.now())
	codes, err := e.enrol.Enrol(ctx, acc.EnrolmentTicket, totp.Code(secret, enrolStep))
	if err != nil || len(codes) != 10 {
		t.Fatalf("enrol: %v %d", err, len(codes))
	}
	if _, err := e.enrol.AcceptInvite(ctx, boot.InviteToken, pw); !errors.Is(err, staffenrol.ErrInvalidTicket) {
		t.Fatalf("invite reused after enrolment: %v", err)
	}

	// Login: wrong password, then right; the enrolment code cannot be replayed.
	if _, err := e.login.Login(ctx, "ana@ops.example", "Wrong-Horse-9x", src1); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := e.login.Login(ctx, "nobody@ops.example", pw, src1); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatalf("unknown email: %v", err)
	}
	lr, err := e.login.Login(ctx, " ANA@ops.example", pw, src1)
	if err != nil || lr.MFATicket == "" {
		t.Fatalf("login: %v", err)
	}
	if _, err := e.login.VerifyTOTP(ctx, lr.MFATicket, totp.Code(secret, enrolStep), stafflogin.Client{}); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatalf("replayed code: %v", err)
	}
	e.clk.add(30 * time.Second)
	sess, err := e.login.VerifyTOTP(ctx, lr.MFATicket, totp.Code(secret, totp.StepAt(e.clk.now())), stafflogin.Client{IPHash: bytes.Repeat([]byte{1}, 32)})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(sess.Roles) != 1 || sess.Roles[0] != "PLATFORM_ADMIN" {
		t.Fatalf("roles %v", sess.Roles)
	}

	// Token: verified by opsauth with the published JWKS; refused by the user verifier.
	tok, err := e.login.Token(ctx, sess.Handle)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := opsauth.ParseJWKS(bytes.NewReader(e.signer.JWKS()))
	if err != nil {
		t.Fatal(err)
	}
	v := &opsauth.Verifier{Issuer: opsIssuer, Now: e.clk.now, Keys: func(_ context.Context, kid string) (*rsa.PublicKey, error) {
		if k, ok := keys[kid]; ok {
			return k, nil
		}
		return nil, opsauth.ErrInvalidToken
	}}
	claims, err := v.Verify(ctx, tok.AccessToken)
	if err != nil {
		t.Fatalf("opsauth verify: %v", err)
	}
	if claims.StaffID != sess.StaffID || claims.PermVer != opsauth.PolicyVersion || claims.AMR[1] != "otp" {
		t.Fatalf("claims %+v", claims)
	}
	userV := &auth.KeySetVerifier{Issuer: opsIssuer, ClientID: opsauth.Audience, Key: e.signer.PublicKey}
	if _, err := userV.Verify(ctx, tok.AccessToken); err == nil {
		t.Fatal("a user verifier accepted an ops token")
	}

	// Introspection: current roles decide.
	in := opsauth.IntrospectRequest{SessionID: claims.SessionID, StaffID: claims.StaffID, Permission: "identity.role.assign"}
	if d, err := e.introspec.Handle(ctx, in); err != nil || !d.Active || !d.Allowed {
		t.Fatalf("introspect allowed: %+v %v", d, err)
	}
	in.Permission = "payment.refund.retry"
	if d, _ := e.introspec.Handle(ctx, in); d.Allowed || d.DeniedReason != opsauth.DeniedPermission {
		t.Fatalf("admin has no payment rights: %+v", d)
	}
	in.StaffID = uuid.New()
	if d, _ := e.introspec.Handle(ctx, in); d.Active || d.DeniedReason != opsauth.DeniedSubjectMismatch {
		t.Fatalf("sub mismatch: %+v", d)
	}
	if _, err := e.introspec.Handle(ctx, opsauth.IntrospectRequest{SessionID: claims.SessionID, StaffID: claims.StaffID, Permission: "payment.refund.typo"}); !errors.Is(err, opsintrospect.ErrUnknownPermission) {
		t.Fatalf("unknown permission: %v", err)
	}

	// Step-up: a used step is refused, the next one accepted.
	if _, err := e.login.StepUp(ctx, sess.Handle, totp.Code(secret, totp.StepAt(e.clk.now())), src1); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatalf("step-up replay: %v", err)
	}
	e.clk.add(30 * time.Second)
	if _, err := e.login.StepUp(ctx, sess.Handle, totp.Code(secret, totp.StepAt(e.clk.now())), src1); err != nil {
		t.Fatalf("step-up: %v", err)
	}

	// Recovery code: works once.
	lr2, err := e.login.Login(ctx, "ana@ops.example", pw, src1)
	if err != nil {
		t.Fatal(err)
	}
	sess2, err := e.login.VerifyRecovery(ctx, lr2.MFATicket, strings.ToLower(codes[0]), stafflogin.Client{})
	if err != nil {
		t.Fatalf("recovery: %v", err)
	}
	lr3, _ := e.login.Login(ctx, "ana@ops.example", pw, src1)
	if _, err := e.login.VerifyRecovery(ctx, lr3.MFATicket, codes[0], stafflogin.Client{}); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatalf("recovery reuse: %v", err)
	}

	// Logout ends the session for tokens and introspection.
	if err := e.login.Logout(ctx, sess.Handle); err != nil {
		t.Fatal(err)
	}
	if _, err := e.login.Token(ctx, sess.Handle); !errors.Is(err, stafflogin.ErrSessionInactive) {
		t.Fatalf("token after logout: %v", err)
	}
	in = opsauth.IntrospectRequest{SessionID: claims.SessionID, StaffID: claims.StaffID, Permission: "identity.role.assign"}
	if d, _ := e.introspec.Handle(ctx, in); d.Active || d.DeniedReason != opsauth.DeniedSessionInactive {
		t.Fatalf("introspect after logout: %+v", d)
	}

	// Idle timeout.
	e.clk.add(31 * time.Minute)
	if _, err := e.login.Token(ctx, sess2.Handle); !errors.Is(err, stafflogin.ErrSessionInactive) {
		t.Fatalf("idle session: %v", err)
	}

	// Lockout: five wrong passwords from one source lock the account. That
	// source then gets the same answer for the right and a wrong password, and
	// refused tries are not counted, so a lock tells a guesser nothing.
	for range 5 {
		_, _ = e.login.Login(ctx, "ana@ops.example", "Wrong-Horse-9x", src1)
	}
	var srcFailures int
	failuresOf := func(c stafflogin.Client) int {
		var n int
		_ = e.db.Pool.QueryRow(ctx, `SELECT COALESCE(max(failures), 0) FROM identity.staff_login_failures WHERE staff_id = $1 AND source_hash = $2`,
			sess.StaffID, c.IPHash).Scan(&n)
		return n
	}
	srcFailures = failuresOf(src1)
	for _, try := range []string{pw, "Wrong-Horse-9x", pw} {
		if _, err := e.login.Login(ctx, "ana@ops.example", try, src1); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
			t.Fatalf("locked source: %v", err)
		}
	}
	if got := failuresOf(src1); got != srcFailures {
		t.Fatalf("refused tries were counted: %d -> %d", srcFailures, got)
	}
	// Another network still reaches the operator's own login.
	if _, err := e.login.Login(ctx, "ana@ops.example", pw, src2); err != nil {
		t.Fatalf("clean source during the lock: %v", err)
	}
	// While locked, one failure is enough to refuse a new source.
	if _, err := e.login.Login(ctx, "ana@ops.example", "Wrong-Horse-9x", src3); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatal("wrong password accepted")
	}
	if _, err := e.login.Login(ctx, "ana@ops.example", pw, src3); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatalf("source with a failure during the lock: %v", err)
	}
	e.clk.add(16 * time.Minute)
	if _, err := e.login.Login(ctx, "ana@ops.example", pw, src1); err != nil {
		t.Fatalf("after lock: %v", err)
	}

	// Audit trail.
	var n int
	_ = e.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.ops_audit WHERE actor_id = $1 AND action = 'identity.staff.login' AND outcome = 'SUCCEEDED'`, sess.StaffID).Scan(&n)
	if n != 2 {
		t.Fatalf("login audit rows = %d, want 2", n)
	}
	_ = e.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.ops_audit WHERE actor_type = 'SYSTEM' AND action = 'identity.role.assign'`).Scan(&n)
	if n != 1 {
		t.Fatalf("bootstrap audit rows = %d", n)
	}
	_ = e.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.ops_audit WHERE actor_id = $1 AND action = 'identity.staff.login'
		AND outcome = 'FAILED' AND details ? 'source'`, sess.StaffID).Scan(&n)
	if n == 0 {
		t.Fatal("failed sign-ins are not audited with their source")
	}
	_ = e.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.ops_audit WHERE details::text LIKE '%' || $1 || '%'`, pw).Scan(&n)
	if n != 0 {
		t.Fatal("a password reached the audit")
	}
}

// The owner stops a compromised admin when only two admins exist.
func TestStaffEmergencySuspend(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	const pw = "Correct-Horse-9x"
	secret, _ := enrolStaff(t, e, "ana@ops.example")
	enrolStaff(t, e, "bo@ops.example")
	e.clk.add(time.Minute)
	lr, err := e.login.Login(ctx, "ana@ops.example", pw, src1)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := e.login.VerifyTOTP(ctx, lr.MFATicket, totp.Code(secret, totp.StepAt(e.clk.now())), src1)
	if err != nil {
		t.Fatal(err)
	}
	stop := &staffsuspend.Handler{Store: e.repo, Now: e.clk.now}
	if _, err := stop.Handle(ctx, staffsuspend.Input{Email: "ana@ops.example", Note: "short"}); !errors.Is(err, staffsuspend.ErrInvalidInput) {
		t.Fatalf("short note: %v", err)
	}
	if _, err := stop.Handle(ctx, staffsuspend.Input{Email: "no@ops.example", Note: "account taken over"}); !errors.Is(err, staffsuspend.ErrNotFound) {
		t.Fatalf("unknown email: %v", err)
	}
	out, err := stop.Handle(ctx, staffsuspend.Input{Email: "Ana@Ops.example", Note: "account taken over"})
	if err != nil || out.Status != staff.StatusSuspended || out.SessionsRevoked != 1 {
		t.Fatalf("suspend: %+v %v", out, err)
	}
	s, err := e.repo.SessionByHandle(ctx, staff.HashOpaque("session", sess.Handle))
	if err != nil || s.RevokedAt == nil {
		t.Fatalf("session still live: %+v %v", s, err)
	}
	if _, err := e.login.Login(ctx, "ana@ops.example", pw, src1); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatalf("suspended admin signed in: %v", err)
	}
	if _, err := stop.Handle(ctx, staffsuspend.Input{Email: "ana@ops.example", Note: "account taken over"}); !errors.Is(err, staffsuspend.ErrState) {
		t.Fatalf("second suspend: %v", err)
	}
	// The last admin needs the explicit flag; bootstrap then works again.
	if _, err := stop.Handle(ctx, staffsuspend.Input{Email: "bo@ops.example", Note: "account taken over"}); !errors.Is(err, staffsuspend.ErrLastAdmin) {
		t.Fatalf("last admin: %v", err)
	}
	if _, err := stop.Handle(ctx, staffsuspend.Input{Email: "bo@ops.example", Note: "account taken over", AllowLastAdmin: true}); err != nil {
		t.Fatal(err)
	}
	// An invitation is withdrawn, not suspended.
	if _, err := e.boot.Handle(ctx, staffbootstrap.Input{Email: "cy@ops.example", DisplayName: "Cy"}); err != nil {
		t.Fatalf("bootstrap after: %v", err)
	}
	if out, err := stop.Handle(ctx, staffsuspend.Input{Email: "cy@ops.example", Note: "invited by mistake"}); err != nil || out.Status != staff.StatusDisabled {
		t.Fatalf("withdraw: %+v %v", out, err)
	}
	var n int
	_ = e.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.ops_audit WHERE actor_type = 'SYSTEM'
		AND action = 'identity.staff.status' AND reason_code = 'INCIDENT' AND details ? 'emergency'`).Scan(&n)
	if n != 3 {
		t.Fatalf("audit rows = %d, want 3", n)
	}
}

func TestStaffBootstrapIsCapped(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	for _, m := range []string{"a@ops.example", "b@ops.example"} {
		if _, err := e.boot.Handle(ctx, staffbootstrap.Input{Email: m, DisplayName: "x"}); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
	}
	if _, err := e.boot.Handle(ctx, staffbootstrap.Input{Email: "c@ops.example", DisplayName: "x"}); !errors.Is(err, staffbootstrap.ErrClosed) {
		t.Fatalf("third bootstrap: %v", err)
	}
	if _, err := e.boot.Handle(ctx, staffbootstrap.Input{Email: "A@ops.example", DisplayName: "x"}); !errors.Is(err, staffbootstrap.ErrClosed) && !errors.Is(err, staffbootstrap.ErrExists) {
		t.Fatalf("duplicate: %v", err)
	}
	// Lapsed invitations do not close bootstrap for good.
	e.clk.add(staff.InviteTTL + time.Minute)
	if _, err := e.boot.Handle(ctx, staffbootstrap.Input{Email: "c@ops.example", DisplayName: "x"}); err != nil {
		t.Fatalf("bootstrap after the invitations lapsed: %v", err)
	}
}

func TestStaffEnrolmentCanRestartWithTheSameInvite(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	boot, err := e.boot.Handle(ctx, staffbootstrap.Input{Email: "late@ops.example", DisplayName: "Late"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := e.enrol.AcceptInvite(ctx, boot.InviteToken, "Correct-Horse-9x")
	if err != nil {
		t.Fatal(err)
	}
	e.clk.add(31 * time.Minute) // the enrolment ticket expired
	if _, err := e.enrol.Enrol(ctx, first.EnrolmentTicket, totp.Code(totpSecret(t, first.TOTPURI), totp.StepAt(e.clk.now()))); !errors.Is(err, staffenrol.ErrInvalidTicket) {
		t.Fatalf("expired enrolment: %v", err)
	}
	// A leaked invitation alone cannot restart: the password set first is required.
	if _, err := e.enrol.AcceptInvite(ctx, boot.InviteToken, "Attacker-Horse-9z"); !errors.Is(err, staffenrol.ErrInvalidTicket) {
		t.Fatalf("restart with another password: %v", err)
	}
	second, err := e.enrol.AcceptInvite(ctx, boot.InviteToken, "Correct-Horse-9x")
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	var accepts int
	_ = e.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.ops_audit WHERE action = 'identity.staff.invite_accept'`).Scan(&accepts)
	if accepts != 2 {
		t.Fatalf("invite_accept audit rows = %d, want 2", accepts)
	}
	if _, err := e.enrol.Enrol(ctx, second.EnrolmentTicket, totp.Code(totpSecret(t, first.TOTPURI), totp.StepAt(e.clk.now()))); err == nil {
		t.Fatal("the first secret still enrols after a restart")
	}
	if _, err := e.enrol.Enrol(ctx, second.EnrolmentTicket, totp.Code(totpSecret(t, second.TOTPURI), totp.StepAt(e.clk.now()))); err != nil {
		t.Fatalf("enrol: %v", err)
	}
}

func TestOpsAuditIsAppendOnly(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	enrolStaff(t, e, "z@ops.example")
	for _, q := range []string{
		`UPDATE identity.ops_audit SET outcome = 'FAILED'`,
		`DELETE FROM identity.ops_audit`,
		`TRUNCATE identity.ops_audit`,
	} {
		if _, err := e.db.Pool.Exec(ctx, q); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s: err = %v", q, err)
		}
	}
	// A writer cannot backdate a row: the database stamps at.
	backdated := uuid.Must(uuid.NewV7())
	if _, err := e.db.Pool.Exec(ctx, `INSERT INTO identity.ops_audit (id, at, actor_type, action, target_type, policy_version, outcome)
		VALUES ($1, now() - interval '400 days', 'SYSTEM', 'identity.staff.login', 'staff', 1, 'SUCCEEDED')`, backdated); err != nil {
		t.Fatal(err)
	}
	if n, err := e.repo.ExpireAudit(ctx, 100); err != nil || n != 0 {
		t.Fatalf("a backdated row expired: %d %v", n, err)
	}
	// A row really past the retention (written with triggers off, as only a
	// superuser can) may go; the job removes it.
	tx, err := e.db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO identity.ops_audit (id, at, actor_type, action, target_type, policy_version, outcome)
		VALUES ($1, now() - interval '400 days', 'SYSTEM', 'identity.staff.login', 'staff', 1, 'SUCCEEDED')`, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := e.repo.ExpireAudit(ctx, 100); err != nil || n != 1 {
		t.Fatalf("expire: %d %v", n, err)
	}
	var left int
	_ = e.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.ops_audit`).Scan(&left)
	if left == 0 {
		t.Fatal("retention removed recent rows")
	}
	// CHECKs: an operator row names its actor; actions follow the catalogue shape.
	if _, err := e.db.Pool.Exec(ctx, `INSERT INTO identity.ops_audit (id, actor_type, action, target_type, policy_version, outcome)
		VALUES ($1, 'OPERATOR', 'identity.staff.login', 'staff', 1, 'SUCCEEDED')`, uuid.Must(uuid.NewV7())); err == nil {
		t.Fatal("operator row without actor accepted")
	}
	if _, err := e.db.Pool.Exec(ctx, `INSERT INTO identity.ops_audit (id, actor_type, action, target_type, policy_version, outcome)
		VALUES ($1, 'SYSTEM', 'DROP TABLE', 'staff', 1, 'SUCCEEDED')`, uuid.Must(uuid.NewV7())); err == nil {
		t.Fatal("free-form action accepted")
	}
}

// TestStaffGuessesAreReservedBeforeTheCheck fires many wrong codes at one MFA
// ticket at once: no more than staff.MaxTicketGuesses may be checked.
func TestStaffGuessesAreReservedBeforeTheCheck(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	secret, _ := enrolStaff(t, e, "race@ops.example")
	e.clk.add(30 * time.Second)
	lr, err := e.login.Login(ctx, "race@ops.example", "Correct-Horse-9x", src1)
	if err != nil {
		t.Fatal(err)
	}
	right := totp.Code(secret, totp.StepAt(e.clk.now()))
	var wg sync.WaitGroup
	results := make(chan error, 20)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code := fmt.Sprintf("%06d", (i*7919+13)%1000000)
			if code == right {
				code = "000000"
			}
			_, err := e.login.VerifyTOTP(ctx, lr.MFATicket, code, src2)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	for err := range results {
		if !errors.Is(err, stafflogin.ErrInvalidCredentials) {
			t.Fatalf("wrong code: %v", err)
		}
	}
	var attempts, failed int
	_ = e.db.Pool.QueryRow(ctx, `SELECT attempts FROM identity.staff_tickets WHERE ticket_hash = $1`,
		staff.HashOpaque(staff.TicketMFALogin, lr.MFATicket)).Scan(&attempts)
	if attempts != staff.MaxTicketGuesses {
		t.Fatalf("attempts = %d, want %d", attempts, staff.MaxTicketGuesses)
	}
	_ = e.db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity.ops_audit WHERE action = 'identity.staff.login' AND outcome = 'FAILED'
		AND details->>'step' = 'totp'`).Scan(&failed)
	if failed > staff.MaxTicketGuesses {
		t.Fatalf("%d codes were checked, limit %d", failed, staff.MaxTicketGuesses)
	}
	// The ticket is out of guesses: even the right code is refused now.
	if _, err := e.login.VerifyTOTP(ctx, lr.MFATicket, right, src2); !errors.Is(err, stafflogin.ErrInvalidCredentials) {
		t.Fatalf("right code after the limit: %v", err)
	}
}

// TestStaffSessionGuards: a staff member suspended between the password and
// the code gets no session, and a refused session start spends no recovery code.
func TestStaffSessionGuards(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	_, codes := enrolStaff(t, e, "guard@ops.example")
	lr, err := e.login.Login(ctx, "guard@ops.example", "Correct-Horse-9x", src1)
	if err != nil {
		t.Fatal(err)
	}
	tk, err := e.repo.ReserveTicketGuess(ctx, staff.TicketMFALogin, staff.HashOpaque(staff.TicketMFALogin, lr.MFATicket), e.clk.now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Pool.Exec(ctx, `UPDATE identity.staff_accounts SET status = 'SUSPENDED' WHERE id = $1`, tk.StaffID); err != nil {
		t.Fatal(err)
	}
	h := e.box.MAC(staff.RecoveryCodeMessage(tk.StaffID.String(), codes[0]))
	now := e.clk.now()
	err = e.repo.StartSession(ctx, tk.ID, ports.Proof{RecoveryHash: h}, ports.NewSession{
		Session: staff.Session{ID: uuid.Must(uuid.NewV7()), StaffID: tk.StaffID, CreatedAt: now, LastSeenAt: now,
			ExpiresAt: now.Add(time.Hour), MFAAt: now, AuthTime: now, AMR: []string{"pwd", "recovery"}},
		HandleHash: staff.HashOpaque("session", "h"),
	}, src1.IPHash, staff.OperatorEntry(tk.StaffID, staff.ActionLogin, "staff", tk.StaffID.String(), staff.OutcomeSucceeded, 1))
	if !errors.Is(err, ports.ErrStaffConflict) {
		t.Fatalf("session for a suspended staff member: %v", err)
	}
	if ok, err := e.repo.HasRecoveryCode(ctx, tk.StaffID, h); err != nil || !ok {
		t.Fatalf("the recovery code was spent by a refused login: %v %v", ok, err)
	}
}

// TestStaffStepUpGuessesEndTheSession: wrong step-up codes revoke the session.
func TestStaffStepUpGuessesEndTheSession(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	secret, _ := enrolStaff(t, e, "step@ops.example")
	e.clk.add(30 * time.Second)
	lr, err := e.login.Login(ctx, "step@ops.example", "Correct-Horse-9x", src1)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := e.login.VerifyTOTP(ctx, lr.MFATicket, totp.Code(secret, totp.StepAt(e.clk.now())), src1)
	if err != nil {
		t.Fatal(err)
	}
	for i := range staff.MaxStepUpFailures {
		// Each from a fresh source, so only the session limit applies.
		c := stafflogin.Client{IPHash: bytes.Repeat([]byte{byte(10 + i)}, 32)}
		if _, err := e.login.StepUp(ctx, sess.Handle, "000000", c); !errors.Is(err, stafflogin.ErrInvalidCredentials) && !errors.Is(err, stafflogin.ErrSessionInactive) {
			t.Fatalf("wrong step-up %d: %v", i, err)
		}
	}
	if _, err := e.login.Token(ctx, sess.Handle); !errors.Is(err, stafflogin.ErrSessionInactive) {
		t.Fatalf("session after %d wrong step-ups: %v", staff.MaxStepUpFailures, err)
	}
	var reason string
	_ = e.db.Pool.QueryRow(ctx, `SELECT revoke_reason FROM identity.ops_sessions WHERE id = (
		SELECT ops_session_id FROM identity.ops_audit WHERE action = 'identity.staff.login' AND outcome = 'SUCCEEDED' AND ops_session_id IS NOT NULL LIMIT 1)`).Scan(&reason)
	if reason != staff.RevokeMFAFailed {
		t.Fatalf("revoke reason %q", reason)
	}
}
