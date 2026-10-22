package httpapi

import (
	"net/http"

	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/register"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resendverification"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/application/verifyemail"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
)

// Deps wires Identity HTTP handlers.
type Deps struct {
	Verifier auth.Verifier
	GetMe    *getme.Handler
	Sync     *syncprofile.Handler
	Register *register.Handler
	Verify   *verifyemail.Handler
	Resend   *resendverification.Handler
}

// NewMux returns the HTTP handler for Identity.
func NewMux(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)

	// Public Cognito register / email verify (no Bearer; no profile onboarding).
	mux.HandleFunc("POST /auth/register", handleRegister(deps.Register))
	mux.HandleFunc("POST /auth/verify-email", handleVerifyEmail(deps.Verify))
	mux.HandleFunc("POST /auth/resend-verification", handleResendVerification(deps.Resend))

	authMW := RequireAccessToken(deps.Verifier)
	mux.Handle("GET /me", authMW(http.HandlerFunc(handleGetMe(deps.GetMe))))
	mux.Handle("POST /me/sync", authMW(http.HandlerFunc(handleSyncMe(deps.Sync))))
	return mux
}

func handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
