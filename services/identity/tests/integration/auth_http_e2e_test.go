package integration_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/confirmreset"
	"github.com/devcldkai229/glitch/services/identity/internal/application/forgotpassword"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/login"
	"github.com/devcldkai229/glitch/services/identity/internal/application/managesessions"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// TestAuthHTTPEndToEnd drives the real Identity HTTP API (the same mux and
// use cases as cmd/api, real PostgreSQL, codes captured instead of mailed)
// through the whole account lifecycle, the way the BFF and browser call it:
// register → verify → login → JWKS-verified /me → device session → refresh
// → sign out other devices → logout → forgot/confirm reset → login with the
// new password.
func TestAuthHTTPEndToEnd(t *testing.T) {
	e := newAuthEnv(t)
	const internalKey = "e2e-internal-key-0123456789abcdef"
	syncH := &syncprofile.Handler{Repo: e.pg, Now: e.clk.now}
	srv := httptest.NewServer(httpapi.NewMux(httpapi.Deps{
		Verifier:       &auth.KeySetVerifier{Issuer: reviewIssuer, ClientID: "glitch-web", Key: e.signer.PublicKey},
		Tokens:         e.p,
		JWKS:           e.signer.JWKS,
		Issuer:         reviewIssuer,
		InternalKey:    internalKey,
		GetMe:          &getme.Handler{Repo: e.pg, Sync: syncH},
		Sync:           syncH,
		Register:       &register.Handler{Pool: e.p},
		Verify:         &verifyemail.Handler{Pool: e.p},
		Resend:         &resendverification.Handler{Pool: e.p},
		Login:          &login.Handler{Pool: e.p},
		ForgotPassword: &forgotpassword.Handler{Pool: e.p},
		ConfirmReset:   &confirmreset.Handler{Pool: e.p, Mail: e.mail},
		ManageSessions: &managesessions.Handler{Profiles: e.pg, Sessions: pgadapter.NewSessionRepo(e.db), Now: e.clk.now},
	}))
	t.Cleanup(srv.Close)

	call := func(method, path string, body any, headers map[string]string) (int, map[string]any) {
		t.Helper()
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, srv.URL+path, rd)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	bff := map[string]string{"X-Glitch-Internal-Key": internalKey, "X-Glitch-Client-IP": "203.0.113.20"}
	const email, pw, pw2 = "e2e@example.com", "E2e-Password-123", "E2e-Password-456"

	// Register → the code arrives by mail → verify with the ticket.
	st, out := call("POST", "/auth/register", map[string]string{"email": email, "password": pw}, nil)
	if st != http.StatusCreated || out["verification_ticket"] == "" {
		t.Fatalf("register: %d %v", st, out)
	}
	ticket, _ := out["verification_ticket"].(string)
	if st, out = call("POST", "/auth/login", map[string]string{"email": email, "password": pw}, bff); st != http.StatusForbidden {
		t.Fatalf("login before verify: %d %v", st, out)
	}
	code := e.mail.code(email, ports.EmailCodeVerify)
	if st, out = call("POST", "/auth/verify-email", map[string]string{"email": email, "code": code, "ticket": ticket}, nil); st != http.StatusOK {
		t.Fatalf("verify: %d %v", st, out)
	}

	// Login (BFF) → JWKS-verified access token works on /me.
	st, out = call("POST", "/auth/login", map[string]string{"email": email, "password": pw}, bff)
	if st != http.StatusOK || out["access_token"] == nil || out["refresh_token"] == nil {
		t.Fatalf("login: %d %v", st, out)
	}
	access, refresh := out["access_token"].(string), out["refresh_token"].(string)
	bearer := map[string]string{"Authorization": "Bearer " + access}
	if st, out = call("GET", "/me", nil, bearer); st != http.StatusOK || out["handle"] == nil {
		t.Fatalf("/me: %d %v", st, out)
	}
	if st, _ = call("GET", "/me", nil, map[string]string{"Authorization": "Bearer " + access + "x"}); st != http.StatusUnauthorized {
		t.Fatalf("tampered token: %d", st)
	}
	if st, _ = call("GET", "/me", nil, nil); st != http.StatusUnauthorized {
		t.Fatalf("missing token: %d", st)
	}

	// Register this device; a second device signs in too.
	laptopHash := hex.EncodeToString(bytes.Repeat([]byte{0x11}, 32))
	if st, out = call("POST", "/me/sessions", map[string]string{"device_label": "laptop"},
		map[string]string{"Authorization": "Bearer " + access, httpapi.SessionHashHeader: laptopHash}); st/100 != 2 {
		t.Fatalf("register session: %d %v", st, out)
	}
	_, out = call("POST", "/auth/login", map[string]string{"email": email, "password": pw}, bff)
	phoneRefresh, _ := out["refresh_token"].(string)

	// Refresh rotates; the new access token still carries the session.
	st, out = call("POST", "/auth/token/refresh", map[string]string{"refresh_token": refresh}, bff)
	if st != http.StatusOK || out["refresh_token"] == refresh {
		t.Fatalf("refresh: %d %v", st, out)
	}
	access, refresh = out["access_token"].(string), out["refresh_token"].(string)

	// "Sign out other devices" from the laptop ends the phone's refresh token.
	if st, out = call("POST", "/me/sessions/revoke-others", nil,
		map[string]string{"Authorization": "Bearer " + access, httpapi.SessionHashHeader: laptopHash}); st/100 != 2 {
		t.Fatalf("revoke others: %d %v", st, out)
	}
	if st, _ = call("POST", "/auth/token/refresh", map[string]string{"refresh_token": phoneRefresh}, bff); st != http.StatusUnauthorized {
		t.Fatalf("phone refresh after sign-out-others: %d", st)
	}

	// Logout revokes the laptop's family.
	if st, _ = call("POST", "/auth/logout", map[string]string{"refresh_token": refresh}, bff); st != http.StatusNoContent {
		t.Fatalf("logout: %d", st)
	}
	if st, _ = call("POST", "/auth/token/refresh", map[string]string{"refresh_token": refresh}, bff); st != http.StatusUnauthorized {
		t.Fatalf("refresh after logout: %d", st)
	}

	// Forgot → confirm with a chosen password → the old one stops working.
	if st, _ = call("POST", "/auth/forgot-password", map[string]string{"email": email}, nil); st != http.StatusAccepted {
		t.Fatalf("forgot: %d", st)
	}
	reset := e.mail.code(email, ports.EmailCodeReset)
	if st, out = call("POST", "/auth/confirm-password-reset", map[string]string{"email": email, "code": reset, "new_password": pw2}, nil); st != http.StatusOK {
		t.Fatalf("confirm reset: %d %v", st, out)
	}
	if _, ok := e.mail.has(email, ports.EmailNoticePasswordChanged); !ok {
		t.Fatal("password-changed notice missing")
	}
	if st, _ = call("POST", "/auth/login", map[string]string{"email": email, "password": pw}, bff); st != http.StatusUnauthorized {
		t.Fatalf("old password after reset: %d", st)
	}
	if st, _ = call("POST", "/auth/login", map[string]string{"email": email, "password": pw2}, bff); st != http.StatusOK {
		t.Fatalf("new password after reset: %d", st)
	}

	// A cross-site form cannot reach the auth routes.
	req, _ := http.NewRequest("POST", srv.URL+"/auth/login", bytes.NewReader([]byte(`{"email":"e2e@example.com","password":"x"}`)))
	req.Header.Set("Content-Type", "text/plain")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain login: %d", res.StatusCode)
	}
}
