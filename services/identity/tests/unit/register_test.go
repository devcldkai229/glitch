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
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

type stubPool struct {
	signUp   func(ctx context.Context, email, password string) (ports.SignUpResult, error)
	confirm  func(ctx context.Context, email, code string) error
	resend   func(ctx context.Context, email string) error
	lastPass string
	lastCode string
	signUps  int
	confirms int
	resends  int
}

func (s *stubPool) SignUp(ctx context.Context, email, password string) (ports.SignUpResult, error) {
	s.signUps++
	s.lastPass = password
	if s.signUp != nil {
		return s.signUp(ctx, email, password)
	}
	return ports.SignUpResult{}, nil
}
func (s *stubPool) ConfirmSignUp(ctx context.Context, email, code string) error {
	s.confirms++
	s.lastCode = code
	if s.confirm != nil {
		return s.confirm(ctx, email, code)
	}
	return nil
}
func (s *stubPool) ResendConfirmationCode(ctx context.Context, email string) error {
	s.resends++
	if s.resend != nil {
		return s.resend(ctx, email)
	}
	return nil
}
func (s *stubPool) InitiatePasswordAuth(context.Context, string, string) (ports.AuthTokens, error) {
	return ports.AuthTokens{}, cognito.ErrUnavailable
}
func (s *stubPool) ForgotPassword(context.Context, string) error { return nil }
func (s *stubPool) ConfirmForgotPassword(context.Context, string, string, string) error {
	return nil
}

type rejectV struct{}

func (rejectV) Verify(context.Context, string) (auth.Claims, error) {
	return auth.Claims{}, auth.ErrMissingToken
}

func authMux(pool ports.CognitoUserPool) http.Handler {
	syncH := &syncprofile.Handler{Repo: nil}
	return httpapi.NewMux(httpapi.Deps{
		Verifier: rejectV{},
		GetMe:    &getme.Handler{Sync: syncH},
		Sync:     syncH,
		Register: &register.Handler{Pool: pool},
		Verify:   &verifyemail.Handler{Pool: pool},
		Resend:   &resendverification.Handler{Pool: pool},
	})
}

func assertNoSecretLeak(t *testing.T, body string, secrets ...string) {
	t.Helper()
	lower := strings.ToLower(body)
	for _, s := range secrets {
		if s != "" && strings.Contains(lower, strings.ToLower(s)) {
			t.Fatalf("response must not contain %q: %s", s, body)
		}
	}
	if strings.Contains(lower, `"password"`) {
		t.Fatalf("response must not contain password field: %s", body)
	}
}

func TestValidatePassword(t *testing.T) {
	t.Parallel()
	cases := []struct {
		pw   string
		want bool
	}{
		{"short", false},
		{"alllowercase1", false},
		{"ALLUPPERCASE1", false},
		{"NoDigitsHere!", false},
		{"StrongPass12", true},
	}
	for _, tc := range cases {
		t.Run(tc.pw, func(t *testing.T) {
			if got := register.ValidatePassword(tc.pw); got != tc.want {
				t.Fatalf("ValidatePassword(%q)=%v want %v", tc.pw, got, tc.want)
			}
		})
	}
}

func TestValidateEmail(t *testing.T) {
	t.Parallel()
	if !register.ValidateEmail("a@b.co") {
		t.Fatal("expected valid")
	}
	if register.ValidateEmail("not-an-email") {
		t.Fatal("expected invalid")
	}
}

func TestRegisterHTTP(t *testing.T) {
	t.Parallel()
	const strongPass = "StrongPass12"

	tests := []struct {
		name       string
		body       string
		pool       *stubPool
		wantStatus int
		wantCode   string
		wantEmail  string
		poolCalled bool
	}{
		{
			name: "created",
			body: `{"email":"User@Example.COM","password":"StrongPass12"}`,
			pool: &stubPool{
				signUp: func(context.Context, string, string) (ports.SignUpResult, error) {
					return ports.SignUpResult{UserConfirmed: false}, nil
				},
			},
			wantStatus: http.StatusCreated,
			wantEmail:  "user@example.com",
			poolCalled: true,
		},
		{
			name: "email_taken",
			body: `{"email":"user@example.com","password":"StrongPass12"}`,
			pool: &stubPool{
				signUp: func(context.Context, string, string) (ports.SignUpResult, error) {
					return ports.SignUpResult{}, cognito.ErrEmailTaken
				},
			},
			wantStatus: http.StatusConflict,
			wantCode:   "email_taken",
			poolCalled: true,
		},
		{
			name:       "weak_password",
			body:       `{"email":"user@example.com","password":"weak"}`,
			pool:       &stubPool{},
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_input",
			poolCalled: false,
		},
		{
			name:       "bad_email",
			body:       `{"email":"not-an-email","password":"StrongPass12"}`,
			pool:       &stubPool{},
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_input",
			poolCalled: false,
		},
		{
			name:       "bad_json",
			body:       `{`,
			pool:       &stubPool{},
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_input",
			poolCalled: false,
		},
		{
			name: "rate_limited",
			body: `{"email":"user@example.com","password":"StrongPass12"}`,
			pool: &stubPool{
				signUp: func(context.Context, string, string) (ports.SignUpResult, error) {
					return ports.SignUpResult{}, cognito.ErrRateLimited
				},
			},
			wantStatus: http.StatusTooManyRequests,
			wantCode:   "rate_limited",
			poolCalled: true,
		},
		{
			name: "unavailable",
			body: `{"email":"user@example.com","password":"StrongPass12"}`,
			pool: &stubPool{
				signUp: func(context.Context, string, string) (ports.SignUpResult, error) {
					return ports.SignUpResult{}, cognito.ErrUnavailable
				},
			},
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   "unavailable",
			poolCalled: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(tc.body))
			authMux(tc.pool).ServeHTTP(rr, req)
			if rr.Code != tc.wantStatus {
				t.Fatalf("status=%d want %d body=%s", rr.Code, tc.wantStatus, rr.Body.String())
			}
			assertNoSecretLeak(t, rr.Body.String(), strongPass)
			called := tc.pool.signUps > 0
			if called != tc.poolCalled {
				t.Fatalf("poolCalled=%v want %v", called, tc.poolCalled)
			}
			if !tc.poolCalled && tc.pool.lastPass != "" {
				t.Fatal("password must not reach pool on validation failure")
			}
			var body map[string]any
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.wantEmail != "" && body["email"] != tc.wantEmail {
				t.Fatalf("email=%v want %s", body["email"], tc.wantEmail)
			}
			if tc.wantStatus == http.StatusCreated {
				if body["user_confirmed"] != false {
					t.Fatalf("user_confirmed=%v", body["user_confirmed"])
				}
			}
			if tc.wantCode != "" {
				if body["error"] != tc.wantCode {
					t.Fatalf("error=%v want %s", body["error"], tc.wantCode)
				}
			}
		})
	}
}

func TestVerifyEmailHTTP(t *testing.T) {
	t.Parallel()
	const code = "123456"

	tests := []struct {
		name       string
		body       string
		pool       *stubPool
		wantStatus int
		wantCode   string
	}{
		{
			name:       "ok",
			body:       `{"email":"user@example.com","code":"123456"}`,
			pool:       &stubPool{},
			wantStatus: http.StatusOK,
		},
		{
			name: "invalid_code",
			body: `{"email":"user@example.com","code":"000000"}`,
			pool: &stubPool{
				confirm: func(context.Context, string, string) error {
					return cognito.ErrInvalidCode
				},
			},
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_code",
		},
		{
			name: "user_not_found",
			body: `{"email":"missing@example.com","code":"123456"}`,
			pool: &stubPool{
				confirm: func(context.Context, string, string) error {
					return cognito.ErrUserNotFound
				},
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "user_not_found",
		},
		{
			name: "already_confirmed",
			body: `{"email":"user@example.com","code":"123456"}`,
			pool: &stubPool{
				confirm: func(context.Context, string, string) error {
					return cognito.ErrAlreadyConfirm
				},
			},
			wantStatus: http.StatusConflict,
			wantCode:   "already_confirmed",
		},
		{
			name: "rate_limited",
			body: `{"email":"user@example.com","code":"123456"}`,
			pool: &stubPool{
				confirm: func(context.Context, string, string) error {
					return cognito.ErrRateLimited
				},
			},
			wantStatus: http.StatusTooManyRequests,
			wantCode:   "rate_limited",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/auth/verify-email", strings.NewReader(tc.body))
			authMux(tc.pool).ServeHTTP(rr, req)
			if rr.Code != tc.wantStatus {
				t.Fatalf("status=%d want %d body=%s", rr.Code, tc.wantStatus, rr.Body.String())
			}
			assertNoSecretLeak(t, rr.Body.String(), code, "000000")
			var body map[string]any
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if _, ok := body["code"]; ok {
				t.Fatalf("response must not echo code field: %s", rr.Body.String())
			}
			if _, ok := body["password"]; ok {
				t.Fatalf("response must not contain password: %s", rr.Body.String())
			}
			if tc.wantStatus == http.StatusOK {
				if body["confirmed"] != true {
					t.Fatalf("confirmed=%v", body["confirmed"])
				}
			}
			if tc.wantCode != "" && body["error"] != tc.wantCode {
				t.Fatalf("error=%v want %s", body["error"], tc.wantCode)
			}
		})
	}
}

func TestResendVerificationHTTP(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		body       string
		pool       *stubPool
		wantStatus int
		wantCode   string
		poolCalled bool
	}{
		{
			name:       "accepted",
			body:       `{"email":"user@example.com"}`,
			pool:       &stubPool{},
			wantStatus: http.StatusAccepted,
			poolCalled: true,
		},
		{
			name:       "bad_email",
			body:       `{"email":"not-an-email"}`,
			pool:       &stubPool{},
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_input",
			poolCalled: false,
		},
		{
			name: "user_not_found",
			body: `{"email":"missing@example.com"}`,
			pool: &stubPool{
				resend: func(context.Context, string) error {
					return cognito.ErrUserNotFound
				},
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "user_not_found",
			poolCalled: true,
		},
		{
			name: "already_confirmed",
			body: `{"email":"user@example.com"}`,
			pool: &stubPool{
				resend: func(context.Context, string) error {
					return cognito.ErrAlreadyConfirm
				},
			},
			wantStatus: http.StatusConflict,
			wantCode:   "already_confirmed",
			poolCalled: true,
		},
		{
			name: "rate_limited",
			body: `{"email":"user@example.com"}`,
			pool: &stubPool{
				resend: func(context.Context, string) error {
					return cognito.ErrRateLimited
				},
			},
			wantStatus: http.StatusTooManyRequests,
			wantCode:   "rate_limited",
			poolCalled: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/auth/resend-verification", strings.NewReader(tc.body))
			authMux(tc.pool).ServeHTTP(rr, req)
			if rr.Code != tc.wantStatus {
				t.Fatalf("status=%d want %d body=%s", rr.Code, tc.wantStatus, rr.Body.String())
			}
			called := tc.pool.resends > 0
			if called != tc.poolCalled {
				t.Fatalf("poolCalled=%v want %v", called, tc.poolCalled)
			}
			var body map[string]any
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.wantStatus == http.StatusAccepted && body["email"] != "user@example.com" {
				t.Fatalf("email=%v", body["email"])
			}
			if tc.wantCode != "" && body["error"] != tc.wantCode {
				t.Fatalf("error=%v want %s", body["error"], tc.wantCode)
			}
		})
	}
}
