package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	httpapi "github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

type rejectVerifier struct{}

func (rejectVerifier) Verify(context.Context, string) (auth.Claims, error) {
	return auth.Claims{}, auth.ErrMissingToken
}

// mockPool is an in-process credential-provider stand-in — never calls AWS.
type mockPool struct {
	signUpFn  func(ctx context.Context, email, password string) (ports.SignUpResult, error)
	confirmFn func(ctx context.Context, email, code string) error
	resendFn  func(ctx context.Context, email string) error
	signUps   atomic.Int32
	confirms  atomic.Int32
	resends   atomic.Int32
}

func (m *mockPool) SignUp(ctx context.Context, email, password string) (ports.SignUpResult, error) {
	m.signUps.Add(1)
	if m.signUpFn != nil {
		return m.signUpFn(ctx, email, password)
	}
	return ports.SignUpResult{UserConfirmed: false, UserSub: "mock-sub"}, nil
}
func (m *mockPool) ConfirmSignUp(ctx context.Context, email, code, _ string) error {
	m.confirms.Add(1)
	if m.confirmFn != nil {
		return m.confirmFn(ctx, email, code)
	}
	return nil
}
func (m *mockPool) ResendConfirmationCode(ctx context.Context, email string) error {
	m.resends.Add(1)
	if m.resendFn != nil {
		return m.resendFn(ctx, email)
	}
	return nil
}
func (m *mockPool) InitiatePasswordAuth(context.Context, string, string) (ports.AuthTokens, error) {
	return ports.AuthTokens{}, nil
}
func (m *mockPool) ForgotPassword(context.Context, string) error { return nil }
func (m *mockPool) ConfirmForgotPassword(context.Context, string, string, string) error {
	return nil
}

func testMux(pool ports.CredentialProvider) http.Handler {
	syncH := &syncprofile.Handler{Repo: nil}
	return httpapi.NewMux(httpapi.Deps{
		Verifier: rejectVerifier{},
		GetMe:    &getme.Handler{Sync: syncH},
		Sync:     syncH,
		Register: &register.Handler{Pool: pool},
		Verify:   &verifyemail.Handler{Pool: pool},
		Resend:   &resendverification.Handler{Pool: pool},
	})
}

func TestHealthLive(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(testMux(&mockPool{}))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/health/live")
	if err != nil {
		t.Fatalf("GET /health/live: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "ok" {
		t.Fatalf("body = %q, want ok", string(body))
	}
}

func TestMeRequiresAuth(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(testMux(&mockPool{}))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/me")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", resp.StatusCode)
	}
}

func TestAuthPublicMuxWiring(t *testing.T) {
	t.Parallel()
	pool := &mockPool{
		signUpFn: func(_ context.Context, email, password string) (ports.SignUpResult, error) {
			if password == "" {
				t.Fatal("password must reach the provider mock")
			}
			if email != "user@example.com" {
				t.Fatalf("email=%s", email)
			}
			return ports.SignUpResult{UserConfirmed: false, UserSub: "sub"}, nil
		},
	}
	ts := httptest.NewServer(testMux(pool))
	t.Cleanup(ts.Close)

	t.Run("register", func(t *testing.T) {
		body := `{"email":"user@example.com","password":"StrongPass12"}`
		resp, err := http.Post(ts.URL+"/auth/register", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("status=%d body=%s", resp.StatusCode, raw)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if _, ok := out["password"]; ok {
			t.Fatal("password leaked in register response")
		}
		if pool.signUps.Load() < 1 {
			t.Fatal("expected SignUp call")
		}
	})

	t.Run("verify_email", func(t *testing.T) {
		body := `{"email":"user@example.com","code":"123456"}`
		resp, err := http.Post(ts.URL+"/auth/verify-email", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status=%d body=%s", resp.StatusCode, raw)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if _, ok := out["code"]; ok {
			t.Fatal("code leaked in verify response")
		}
		if out["confirmed"] != true {
			t.Fatalf("confirmed=%v", out["confirmed"])
		}
		if pool.confirms.Load() < 1 {
			t.Fatal("expected ConfirmSignUp call")
		}
	})

	t.Run("resend_verification", func(t *testing.T) {
		body := `{"email":"user@example.com"}`
		resp, err := http.Post(ts.URL+"/auth/resend-verification", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("status=%d body=%s", resp.StatusCode, raw)
		}
		if pool.resends.Load() < 1 {
			t.Fatal("expected ResendConfirmationCode call")
		}
	})
}
