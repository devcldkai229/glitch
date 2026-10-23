package unit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cognito"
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
	return nil
}

func resetMux(pool ports.CognitoUserPool) http.Handler {
	syncH := &syncprofile.Handler{Repo: nil}
	return httpapi.NewMux(httpapi.Deps{
		Verifier:       rejectV{},
		GetMe:          &getme.Handler{Sync: syncH},
		Sync:           syncH,
		Register:       &register.Handler{Pool: pool},
		Verify:         &verifyemail.Handler{Pool: pool},
		Resend:         &resendverification.Handler{Pool: pool},
		ForgotPassword: &forgotpassword.Handler{Pool: pool},
		ConfirmReset:   &confirmreset.Handler{Pool: pool},
	})
}

func TestForgotPassword_AcceptedEvenIfUserMissing(t *testing.T) {
	t.Parallel()
	pool := &resetPool{
		forgotFn: func(context.Context, string) error {
			return cognito.ErrUserNotFound
		},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/forgot-password", strings.NewReader(
		`{"email":"missing@example.com"}`,
	))
	resetMux(pool).ServeHTTP(rr, req)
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
	resetMux(&resetPool{}).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestConfirmPasswordReset_OK(t *testing.T) {
	t.Parallel()
	pool := &resetPool{}
	rr := httptest.NewRecorder()
	body := `{"email":"user@example.com","code":"123456","new_password":"StrongPass12"}`
	req := httptest.NewRequest(http.MethodPost, "/auth/confirm-password-reset", strings.NewReader(body))
	resetMux(pool).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out["new_password"] != nil || strings.Contains(rr.Body.String(), "StrongPass12") {
		t.Fatal("password must not appear in response")
	}
}

func TestConfirmPasswordReset_InvalidCode(t *testing.T) {
	t.Parallel()
	pool := &resetPool{
		confirmFn: func(context.Context, string, string, string) error {
			return cognito.ErrInvalidCode
		},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/confirm-password-reset", strings.NewReader(
		`{"email":"user@example.com","code":"000000","new_password":"StrongPass12"}`,
	))
	resetMux(pool).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestConfirmPasswordReset_WeakPassword(t *testing.T) {
	t.Parallel()
	pool := &resetPool{}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/confirm-password-reset", strings.NewReader(
		`{"email":"user@example.com","code":"123456","new_password":"weak"}`,
	))
	resetMux(pool).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
	if pool.lastPW != "" {
		t.Fatal("cognito must not receive weak password")
	}
}
