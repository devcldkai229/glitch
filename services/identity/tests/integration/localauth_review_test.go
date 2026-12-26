package integration_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/managesessions"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// Fixes from the 2026-12-06 security review of local auth.

const reviewIssuer = "https://auth.glitch.local"

// verifiedUser registers and verifies email, returning the account id (= subject).
func (e authEnv) verifiedUser(t *testing.T, email, pw string) string {
	t.Helper()
	ctx := context.Background()
	up, err := e.p.SignUp(ctx, email, pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.p.ConfirmSignUp(ctx, email, e.mail.code(email, ports.EmailCodeVerify), up.VerificationTicket); err != nil {
		t.Fatal(err)
	}
	return up.UserSub
}

func (e authEnv) profile(t *testing.T, sub, handle string) userprofile.Profile {
	t.Helper()
	now := e.clk.now()
	p := userprofile.Profile{ID: uuid.Must(uuid.NewV7()), OIDCIssuer: reviewIssuer, OIDCSubject: sub, Handle: handle, HandleNormalized: handle,
		DisplayName: handle, AvatarKind: userprofile.AvatarKindNone, Status: userprofile.UserStatusActive,
		ProfileVisibility: userprofile.VisibilityPublic, CreatedAt: now, UpdatedAt: now, Version: 1}
	return seedProfile(t, e.pg, p)
}

func (e authEnv) sid(t *testing.T, access string) string {
	t.Helper()
	v := &auth.KeySetVerifier{Issuer: reviewIssuer, ClientID: "glitch-web", Key: e.signer.PublicKey}
	c, err := v.Verify(context.Background(), access)
	if err != nil || c.SessionID == "" {
		t.Fatalf("access token sid: %+v %v", c, err)
	}
	return c.SessionID
}

// Signing a device out (one device, every other device, or this one) also
// ends its refresh tokens, so a stolen refresh token cannot outlive it.
func TestLocalAuthSessionRevokeEndsRefreshFamily(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	const email, pw = "sess@example.com", "Session-Pass-123"
	sub := e.verifiedUser(t, email, pw)
	e.profile(t, sub, "sessuser")
	h := &managesessions.Handler{Profiles: e.pg, Sessions: pgadapter.NewSessionRepo(e.db), Now: e.clk.now}
	hash := func(s string) []byte { b := sha256.Sum256([]byte(s)); return b[:] }

	login := func(device string) (ports.AuthTokens, managesessions.Principal) {
		tok, err := e.p.InitiatePasswordAuth(ctx, email, pw)
		if err != nil {
			t.Fatal(err)
		}
		pr := managesessions.Principal{Issuer: reviewIssuer, Subject: sub, Hash: hash(device), Family: e.sid(t, tok.AccessToken)}
		if err := h.Register(ctx, pr, device); err != nil {
			t.Fatal(err)
		}
		return tok, pr
	}
	laptopTok, laptop := login("laptop")
	phoneTok, _ := login("phone")
	// A refresh family that never registered a device session (e.g. a token
	// stolen right after sign-in) must also end on "sign out everywhere else".
	orphan, err := e.p.InitiatePasswordAuth(ctx, email, pw)
	if err != nil {
		t.Fatal(err)
	}

	n, err := h.RevokeOthers(ctx, laptop)
	if err != nil || n != 1 {
		t.Fatalf("revoke others: n=%d err=%v", n, err)
	}
	if _, err := e.p.Refresh(ctx, phoneTok.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("phone refresh after sign-out-others: %v", err)
	}
	if _, err := e.p.Refresh(ctx, orphan.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("orphan refresh after sign-out-others: %v", err)
	}
	next, err := e.p.Refresh(ctx, laptopTok.RefreshToken)
	if err != nil {
		t.Fatalf("current device must keep working: %v", err)
	}
	if e.sid(t, next.AccessToken) != laptop.Family {
		t.Fatal("rotation must keep the family (sid)")
	}

	// Revoking one device by id ends its family.
	tabletTok, _ := login("tablet")
	tabletID := h.CurrentID(ctx, managesessions.Principal{Issuer: reviewIssuer, Subject: sub, Hash: hash("tablet")})
	if err := h.Revoke(ctx, laptop, tabletID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.p.Refresh(ctx, tabletTok.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("tablet refresh after revoke: %v", err)
	}

	// Signing this device out ends its own family.
	if err := h.SignOut(ctx, laptop); err != nil {
		t.Fatal(err)
	}
	if _, err := e.p.Refresh(ctx, next.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("laptop refresh after sign-out: %v", err)
	}
}

// A suspended, deactivated or deleted profile gets no tokens: no login, no
// Google session, no refresh.
func TestLocalAuthBlockedProfileGetsNoTokens(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	const email, pw = "blocked@example.com", "Blocked-Pass-123"
	sub := e.verifiedUser(t, email, pw)
	prof := e.profile(t, sub, "blockeduser")
	tok, err := e.p.InitiatePasswordAuth(ctx, email, pw)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"SUSPENDED", "DEACTIVATED"} {
		if _, err := e.db.Pool.Exec(ctx, `UPDATE identity.user_profiles SET status = $2 WHERE id = $1`, prof.ID, status); err != nil {
			t.Fatal(err)
		}
		if _, err := e.p.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
			t.Fatalf("%s refresh: %v", status, err)
		}
		if _, err := e.p.InitiatePasswordAuth(ctx, email, pw); !errors.Is(err, ports.ErrNotAuthorized) {
			t.Fatalf("%s login: %v", status, err)
		}
		if _, err := e.p.IssueSession(ctx, uuid.MustParse(sub), e.clk.now()); !errors.Is(err, ports.ErrNotAuthorized) {
			t.Fatalf("%s issue session: %v", status, err)
		}
	}
	if _, err := e.db.Pool.Exec(ctx, `UPDATE identity.user_profiles SET status = 'ACTIVE' WHERE id = $1`, prof.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.p.Refresh(ctx, tok.RefreshToken); err != nil {
		t.Fatalf("reactivated refresh: %v", err)
	}
}

// At most 5 codes per account and purpose in 24 hours, even with a resend
// every minute: guessing a 6-digit code is capped at 25 tries a day.
func TestLocalAuthDailyCodeCap(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	const email = "cap@example.com"
	if _, err := e.p.SignUp(ctx, email, "Capped-Pass-123"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		e.clk.add(61 * time.Second)
		if err := e.p.ResendConfirmationCode(ctx, email); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.mail.count(); got != 5 {
		t.Fatalf("codes mailed in 24h: %d, want 5", got)
	}
	e.clk.add(24 * time.Hour)
	if err := e.p.ResendConfirmationCode(ctx, email); err != nil {
		t.Fatal(err)
	}
	if got := e.mail.count(); got != 6 {
		t.Fatalf("after 24h a new code is allowed: %d", got)
	}
}

// Re-registering a taken email mails the owner at most once an hour.
func TestLocalAuthAccountExistsNoticeThrottle(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	const email = "owner@example.com"
	e.verifiedUser(t, email, "Owner-Pass-123")
	for i := 0; i < 3; i++ {
		if _, err := e.p.SignUp(ctx, email, "Someone-Else-123"); err != nil {
			t.Fatal(err)
		}
	}
	if e.mail.notices != 1 {
		t.Fatalf("notices: %d, want 1", e.mail.notices)
	}
	e.clk.add(61 * time.Minute)
	if _, err := e.p.SignUp(ctx, email, "Someone-Else-123"); err != nil {
		t.Fatal(err)
	}
	if e.mail.notices != 2 {
		t.Fatalf("notices after an hour: %d, want 2", e.mail.notices)
	}
}

// Inside the race grace window an old token yields one sibling, not more;
// and a family stops rotating 90 days after sign-in.
func TestLocalAuthRefreshSiblingCapAndFamilyAge(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	const email, pw = "family@example.com", "Family-Pass-123"
	e.verifiedUser(t, email, pw)
	tok, err := e.p.InitiatePasswordAuth(ctx, email, pw)
	if err != nil {
		t.Fatal(err)
	}
	r1, err := e.p.Refresh(ctx, tok.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.p.Refresh(ctx, tok.RefreshToken); err != nil {
		t.Fatalf("first sibling inside grace: %v", err)
	}
	if _, err := e.p.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("second sibling must be refused: %v", err)
	}
	// The refusal does not revoke the family: the legitimate successor still works.
	cur, err := e.p.Refresh(ctx, r1.RefreshToken)
	if err != nil {
		t.Fatalf("successor after refused sibling: %v", err)
	}
	// Rotate every 20 days (inside the 30-day TTL) until past 90 days.
	for day := 20; day <= 80; day += 20 {
		e.clk.add(20 * 24 * time.Hour)
		if cur, err = e.p.Refresh(ctx, cur.RefreshToken); err != nil {
			t.Fatalf("day %d refresh: %v", day, err)
		}
	}
	e.clk.add(11 * 24 * time.Hour) // day 91
	if _, err := e.p.Refresh(ctx, cur.RefreshToken); !errors.Is(err, ports.ErrInvalidRefresh) {
		t.Fatalf("family older than 90 days must not rotate: %v", err)
	}
}

// Wrong passwords lock the source (client IP), not the owner: someone who
// knows the email cannot keep its owner out.
func TestLocalAuthLockoutPerSource(t *testing.T) {
	e := newAuthEnv(t)
	ctx := context.Background()
	const email, pw = "lock@example.com", "Lockout-Pass-123"
	e.verifiedUser(t, email, pw)
	from := func(ip string) context.Context { return auth.WithClientIP(ctx, ip) }

	for i := 0; i < 10; i++ {
		if _, err := e.p.InitiatePasswordAuth(from("203.0.113.1"), email, "Wrong-Pass-000"); !errors.Is(err, ports.ErrNotAuthorized) {
			t.Fatalf("wrong %d: %v", i, err)
		}
	}
	if _, err := e.p.InitiatePasswordAuth(from("203.0.113.1"), email, pw); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("locked source must be refused even with the right password: %v", err)
	}
	if _, err := e.p.InitiatePasswordAuth(from("198.51.100.7"), email, pw); err != nil {
		t.Fatalf("owner from another source must sign in: %v", err)
	}

	// Account-wide limit: 50 failures from 50 sources lock the account; a
	// source that fails while it is locked is refused next, a fresh source
	// with the right password still signs in.
	for i := 0; i < 50; i++ {
		_, _ = e.p.InitiatePasswordAuth(from(fmt.Sprintf("10.0.%d.%d", i/250, i%250+1)), email, "Wrong-Pass-000")
	}
	if _, err := e.p.InitiatePasswordAuth(from("192.0.2.50"), email, "Wrong-Pass-000"); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatal(err)
	}
	if _, err := e.p.InitiatePasswordAuth(from("192.0.2.50"), email, pw); !errors.Is(err, ports.ErrNotAuthorized) {
		t.Fatalf("a source that failed while the account is locked must be refused: %v", err)
	}
	if _, err := e.p.InitiatePasswordAuth(from("192.0.2.99"), email, pw); err != nil {
		t.Fatalf("fresh source with the right password: %v", err)
	}
	// The window passes: the first source may try again.
	e.clk.add(16 * time.Minute)
	if _, err := e.p.InitiatePasswordAuth(from("203.0.113.1"), email, pw); err != nil {
		t.Fatalf("after the lock window: %v", err)
	}
}
