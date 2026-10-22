package httpadapter

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/gateway-auth/internal/application/fixture"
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
	Fixture  *fixture.KeyMaterial // nil unless AUTH_MODE=fixture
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

	if deps.Fixture != nil {
		mux.HandleFunc("GET /.well-known/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
			body, err := deps.Fixture.JWKSJSON()
			if err != nil {
				http.Error(w, "jwks unavailable", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
		})
		mux.HandleFunc("POST /fixture/token", mintFixtureToken(deps.Fixture))
		mux.HandleFunc("GET /fixture/token", mintFixtureToken(deps.Fixture))
	}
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

func mintFixtureToken(keys *fixture.KeyMaterial) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subject := r.URL.Query().Get("sub")
		if subject == "" {
			subject = "fixture-user-1"
		}
		token, err := keys.MintAccessToken(subject, time.Hour)
		if err != nil {
			http.Error(w, "mint failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"access_token": token,
			"token_type":   "Bearer",
			"expires_in":   "3600",
		})
	}
}
