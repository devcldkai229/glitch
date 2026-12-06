package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/application/confirmreset"
	"github.com/devcldkai229/glitch/services/identity/internal/application/forgotpassword"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

type resetPool struct {
	stubPool
	forgotFn  func(ctx context.Context, email string) error
	confirmFn func(ctx context.Context, email, code, pw string) error
	lastPW    string
	// After ConfirmForgotPassword, password accepted by InitiatePasswordAuth (login).
	passwords map[string]string
}

func (p *resetPool) ForgotPassword(ctx context.Context, email string) error {
	if p.forgotFn != nil {
		return p.forgotFn(ctx, email)
	}
	return nil
}
func (p *resetPool) ConfirmForgotPassword(ctx context.Context, email, code, pw string) error {
	p.lastPW = pw
	if p.confirmFn != nil {
		return p.confirmFn(ctx, email, code, pw)
	}
	if p.passwords == nil {
		p.passwords = map[string]string{}
	}
	p.passwords[email] = pw
	return nil
}

func (p *resetPool) InitiatePasswordAuth(_ context.Context, email, password string) (ports.AuthTokens, error) {
	if p.passwords == nil || p.passwords[email] != password {
		return ports.AuthTokens{}, ports.ErrNotAuthorized
	}
	return ports.AuthTokens{
		AccessToken:  "access-after-reset",
		IDToken:      "id-after-reset",
		RefreshToken: "refresh-after-reset",
		ExpiresIn:    3600,
		TokenType:    "Bearer",
	}, nil
}

type fakeMail struct {
	err    error
	to     string
	sentPW string
	calls  int
}

func (m *fakeMail) SendCode(context.Context, string, string, string) error { return nil }

func (m *fakeMail) SendTempPassword(_ context.Context, to, pw string) error {
	m.calls++
	m.to = to
	m.sentPW = pw
	return m.err
}

func resetMux(pool ports.CredentialProvider, mail ports.TransactionalEmail) http.Handler {
	syncH := &syncprofile.Handler{Repo: nil}
	return httpapi.NewMux(httpapi.Deps{
		Verifier:       rejectV{},
		GetMe:          &getme.Handler{Sync: syncH},
		Sync:           syncH,
		Register:       &register.Handler{Pool: pool},
		Verify:         &verifyemail.Handler{Pool: pool},
		Resend:         &resendverification.Handler{Pool: pool},
		ForgotPassword: &forgotpassword.Handler{Pool: pool},
		ConfirmReset:   &confirmreset.Handler{Pool: pool, Mail: mail},
	})
}

func TestForgotPassword_AcceptedEvenIfUserMissing(t *testing.T) {
	t.Parallel()
	pool := &resetPool{
		forgotFn: func(context.Context, string) error {
			return ports.ErrUserNotFound
		},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/forgot-password", strings.NewReader(
		`{"email":"missing@example.com"}`,
	))
	resetMux(pool, &fakeMail{}).ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestForgotPassword_InvalidEmail(t *testing.T) {
	t.Parallel()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/forgot-password", strings.NewReader(
		`{"email":"not-an-email"}`,
	))
	resetMux(&resetPool{}, &fakeMail{}).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestConfirmPasswordReset_OK_EmailsTempPassword(t *testing.T) {
	t.Parallel()
	pool := &resetPool{}
	mail := &fakeMail{}
	rr := httptest.NewRecorder()
	body := `{"email":"user@example.com","code":"123456"}`
	req := httptest.NewRequest(http.MethodPost, "/auth/confirm-password-reset", strings.NewReader(body))
	resetMux(pool, mail).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out["email"] != "user@example.com" {
		t.Fatalf("out=%v", out)
	}
	if out["new_password"] != nil || out["password"] != nil {
		t.Fatal("password must not appear in response")
	}
	if mail.calls != 1 || mail.to != "user@example.com" || mail.sentPW == "" {
		t.Fatalf("mail calls=%d to=%q pwEmpty=%v", mail.calls, mail.to, mail.sentPW == "")
	}
	if pool.lastPW == "" || pool.lastPW != mail.sentPW {
		t.Fatalf("provider pw mismatch pool=%q mail=%q", pool.lastPW, mail.sentPW)
	}
	if !register.ValidatePassword(pool.lastPW) {
		t.Fatalf("generated password fails policy")
	}
	if strings.Contains(rr.Body.String(), pool.lastPW) {
		t.Fatal("temp password leaked in response body")
	}
}

func TestConfirmPasswordReset_RejectsClientNewPassword(t *testing.T) {
	t.Parallel()
	pool := &resetPool{}
	mail := &fakeMail{}
	rr := httptest.NewRecorder()
	// Client-supplied new_password must be ignored; server generates.
	body := `{"email":"user@example.com","code":"123456","new_password":"ClientPass99xx"}`
	req := httptest.NewRequest(http.MethodPost, "/auth/confirm-password-reset", strings.NewReader(body))
	resetMux(pool, mail).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
	if pool.lastPW == "ClientPass99xx" {
		t.Fatal("must not use client new_password")
	}
}

func TestConfirmPasswordReset_InvalidCode(t *testing.T) {
	t.Parallel()
	pool := &resetPool{
		confirmFn: func(context.Context, string, string, string) error {
			return ports.ErrInvalidCode
		},
	}
	mail := &fakeMail{}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/confirm-password-reset", strings.NewReader(
		`{"email":"user@example.com","code":"000000"}`,
	))
	resetMux(pool, mail).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
	if mail.calls != 0 {
		t.Fatal("must not email on invalid code")
	}
}

func TestConfirmPasswordReset_MailFailAfterProvider(t *testing.T) {
	t.Parallel()
	pool := &resetPool{}
	mail := &fakeMail{err: errors.New("resend down")}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/confirm-password-reset", strings.NewReader(
		`{"email":"user@example.com","code":"123456"}`,
	))
	resetMux(pool, mail).ServeHTTP(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d", rr.Code)
	}
	if pool.lastPW == "" {
		t.Fatal("provider should have been called before mail fail")
	}
}

func TestConfirmPasswordReset_NoMailer(t *testing.T) {
	t.Parallel()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/confirm-password-reset", strings.NewReader(
		`{"email":"user@example.com","code":"123456"}`,
	))
	resetMux(&resetPool{}, nil).ServeHTTP(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d", rr.Code)
	}
}

// Temp password emailed after reset must authenticate via USER_PASSWORD_AUTH login.
func TestConfirmPasswordReset_TempPasswordCanLogin(t *testing.T) {
	t.Parallel()
	pool := &resetPool{}
	mail := &fakeMail{}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/confirm-password-reset", strings.NewReader(
		`{"email":"user@example.com","code":"123456"}`,
	))
	resetMux(pool, mail).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", rr.Code, rr.Body.String())
	}
	if mail.sentPW == "" || !register.ValidatePassword(mail.sentPW) {
		t.Fatalf("mailed password invalid for the password policy")
	}

	loginRR := httptest.NewRecorder()
	loginBody := `{"email":"user@example.com","password":"` + mail.sentPW + `"}`
	loginReq := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(loginBody))
	loginMux(pool).ServeHTTP(loginRR, loginReq)
	if loginRR.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s (temp password must work for login)", loginRR.Code, loginRR.Body.String())
	}
	var tok map[string]any
	_ = json.Unmarshal(loginRR.Body.Bytes(), &tok)
	if tok["access_token"] != "access-after-reset" {
		t.Fatalf("tokens=%v", tok)
	}
}
