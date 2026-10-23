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
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/login"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

type loginPool struct {
	stubPool
	authFn func(ctx context.Context, email, password string) (ports.AuthTokens, error)
}

func (p *loginPool) InitiatePasswordAuth(ctx context.Context, email, password string) (ports.AuthTokens, error) {
	if p.authFn != nil {
		return p.authFn(ctx, email, password)
	}
	return ports.AuthTokens{
		AccessToken:  "access-tok",
		IDToken:      "id-tok",
		RefreshToken: "refresh-tok",
		ExpiresIn:    3600,
		TokenType:    "Bearer",
	}, nil
}

func loginMux(pool ports.CognitoUserPool) http.Handler {
	syncH := &syncprofile.Handler{Repo: nil}
	return httpapi.NewMux(httpapi.Deps{
		Verifier: rejectV{},
		GetMe:    &getme.Handler{Sync: syncH},
		Sync:     syncH,
		Register: &register.Handler{Pool: pool},
		Verify:   &verifyemail.Handler{Pool: pool},
		Resend:   &resendverification.Handler{Pool: pool},
		Login:    &login.Handler{Pool: pool},
	})
}

func TestLogin_OK(t *testing.T) {
	t.Parallel()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(
		`{"email":"user@example.com","password":"StrongPass12"}`,
	))
	loginMux(&loginPool{}).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["access_token"] != "access-tok" || out["refresh_token"] != "refresh-tok" {
		t.Fatalf("tokens=%v", out)
	}
	if strings.Contains(rr.Body.String(), "StrongPass12") {
		t.Fatal("password must not appear in response")
	}
}

func TestLogin_InvalidCredentials(t *testing.T) {
	t.Parallel()
	pool := &loginPool{
		authFn: func(context.Context, string, string) (ports.AuthTokens, error) {
			return ports.AuthTokens{}, cognito.ErrNotAuthorized
		},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(
		`{"email":"user@example.com","password":"wrong"}`,
	))
	loginMux(pool).ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out["error"] != "invalid_credentials" {
		t.Fatalf("error=%v", out["error"])
	}
}

func TestLogin_Unconfirmed(t *testing.T) {
	t.Parallel()
	pool := &loginPool{
		authFn: func(context.Context, string, string) (ports.AuthTokens, error) {
			return ports.AuthTokens{}, cognito.ErrUserNotConfirmed
		},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(
		`{"email":"user@example.com","password":"StrongPass12"}`,
	))
	loginMux(pool).ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status=%d", rr.Code)
	}
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out["error"] != "unconfirmed" {
		t.Fatalf("error=%v", out["error"])
	}
}

func TestLogin_RateLimited(t *testing.T) {
	t.Parallel()
	pool := &loginPool{
		authFn: func(context.Context, string, string) (ports.AuthTokens, error) {
			return ports.AuthTokens{}, cognito.ErrRateLimited
		},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(
		`{"email":"user@example.com","password":"StrongPass12"}`,
	))
	loginMux(pool).ServeHTTP(rr, req)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestLogin_InvalidEmail(t *testing.T) {
	t.Parallel()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(
		`{"email":"not-an-email","password":"x"}`,
	))
	loginMux(&loginPool{}).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestClientInitiatePasswordAuth(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{}
	c := cognito.NewClientWithAPI(api, "client-abc")
	out, err := c.InitiatePasswordAuth(context.Background(), "user@example.com", "StrongPass12")
	if err != nil {
		t.Fatal(err)
	}
	if out.AccessToken != "access" || out.RefreshToken != "refresh" || out.ExpiresIn != 3600 {
		t.Fatalf("tokens=%+v", out)
	}
}
