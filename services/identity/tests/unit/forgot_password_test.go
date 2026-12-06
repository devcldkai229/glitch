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
	err     error
	to      string
	notices []string
	calls   int
}

func (m *fakeMail) SendCode(context.Context, string, string, string) error { return nil }

func (m *fakeMail) SendNotice(_ context.Context, to, notice string) error {
	m.calls++
	m.to = to
	m.notices = append(m.notices, notice)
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
	req := authPost("/auth/forgot-password", strings.NewReader(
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
	req := authPost("/auth/forgot-password", strings.NewReader(
		`{"email":"not-an-email"}`,
	))
	resetMux(&resetPool{}, &fakeMail{}).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
}

const resetPW = "Chosen-Pass-2026"

func confirmBody(code, pw string) string {
	return `{"email":"user@example.com","code":"` + code + `","new_password":"` + pw + `"}`
}

func TestConfirmPasswordReset_OK_SetsChosenPasswordAndNotifies(t *testing.T) {
	t.Parallel()
	pool := &resetPool{}
	mail := &fakeMail{}
	rr := httptest.NewRecorder()
	req := authPost("/auth/confirm-password-reset", strings.NewReader(confirmBody("123456", resetPW)))
	resetMux(pool, mail).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out["email"] != "user@example.com" {
		t.Fatalf("out=%v", out)
	}
	if strings.Contains(rr.Body.String(), resetPW) {
		t.Fatal("password must not appear in response")
	}
	if pool.lastPW != resetPW {
		t.Fatalf("provider got %q, want the chosen password", pool.lastPW)
	}
	if mail.calls != 1 || mail.to != "user@example.com" || mail.notices[0] != ports.EmailNoticePasswordChanged {
		t.Fatalf("mail calls=%d to=%q notices=%v", mail.calls, mail.to, mail.notices)
	}
}

func TestConfirmPasswordReset_WeakOrMissingPassword(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		`{"email":"user@example.com","code":"123456"}`,
		confirmBody("123456", "short"),
		confirmBody("123456", "alllowercase12345"),
	} {
		pool := &resetPool{}
		rr := httptest.NewRecorder()
		req := authPost("/auth/confirm-password-reset", strings.NewReader(body))
		resetMux(pool, &fakeMail{}).ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("body=%s status=%d", body, rr.Code)
		}
		if pool.lastPW != "" {
			t.Fatal("provider must not be called with an invalid password")
		}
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
	req := authPost("/auth/confirm-password-reset", strings.NewReader(confirmBody("000000", resetPW)))
	resetMux(pool, mail).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
	if mail.calls != 0 {
		t.Fatal("must not email on invalid code")
	}
}

// The notice is best effort: the password is already changed.
func TestConfirmPasswordReset_NoticeFailureStillOK(t *testing.T) {
	t.Parallel()
	pool := &resetPool{}
	mail := &fakeMail{err: errors.New("mail down")}
	rr := httptest.NewRecorder()
	req := authPost("/auth/confirm-password-reset", strings.NewReader(confirmBody("123456", resetPW)))
	resetMux(pool, mail).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestConfirmPasswordReset_NoMailerStillOK(t *testing.T) {
	t.Parallel()
	rr := httptest.NewRecorder()
	req := authPost("/auth/confirm-password-reset", strings.NewReader(confirmBody("123456", resetPW)))
	resetMux(&resetPool{}, nil).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
}

// The chosen password authenticates afterwards.
func TestConfirmPasswordReset_NewPasswordCanLogin(t *testing.T) {
	t.Parallel()
	pool := &resetPool{}
	rr := httptest.NewRecorder()
	req := authPost("/auth/confirm-password-reset", strings.NewReader(confirmBody("123456", resetPW)))
	resetMux(pool, &fakeMail{}).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", rr.Code, rr.Body.String())
	}
	loginRR := httptest.NewRecorder()
	loginReq := authPost("/auth/login", strings.NewReader(`{"email":"user@example.com","password":"`+resetPW+`"}`))
	loginMux(pool).ServeHTTP(loginRR, loginReq)
	if loginRR.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", loginRR.Code, loginRR.Body.String())
	}
	var tok map[string]any
	_ = json.Unmarshal(loginRR.Body.Bytes(), &tok)
	if tok["access_token"] != "access-after-reset" {
		t.Fatalf("tokens=%v", tok)
	}
}
