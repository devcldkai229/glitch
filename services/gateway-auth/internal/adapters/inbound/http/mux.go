package httpadapter

import (
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/verify"
)

const (
	headerSubject  = "X-Glitch-Subject"
	headerIssuer   = "X-Glitch-Issuer"
	headerTokenUse = "X-Glitch-Token-Use"
)

// Deps wires the HTTP handlers.
type Deps struct {
	Verifier verify.Verifier
}

// NewMux returns the gateway-auth HTTP mux.
func NewMux(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /forward-auth", forwardAuth(deps.Verifier))
	mux.HandleFunc("HEAD /forward-auth", forwardAuth(deps.Verifier))

	return mux
}

func forwardAuth(v verify.Verifier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		claims, err := v.Verify(r.Context(), auth)
		if err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, verify.ErrJWKSUnavailable) {
				// Auth dependency down — distinguish from bad credentials.
				status = http.StatusServiceUnavailable
			}
			w.WriteHeader(status)
			return
		}
		w.Header().Set(headerSubject, claims.Subject)
		w.Header().Set(headerIssuer, claims.Issuer)
		w.Header().Set(headerTokenUse, claims.TokenUse)
		w.WriteHeader(http.StatusOK)
	}
}
