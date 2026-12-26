package httpapi

import (
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/identity/internal/auth"
)

const (
	headerSubject  = "X-Glitch-Subject"
	headerIssuer   = "X-Glitch-Issuer"
	headerTokenUse = "X-Glitch-Token-Use"
)

// RequireAccessToken verifies the Bearer access token and puts Principal on context.
// When Traefik ForwardAuth headers are present, they must match verified claims.
func RequireAccessToken(v auth.Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, err := v.Verify(r.Context(), r.Header.Get("Authorization"))
			if err != nil {
				status := http.StatusUnauthorized
				code := "unauthorized"
				msg := "invalid or missing access token"
				switch {
				case errors.Is(err, auth.ErrJWKSUnavailable):
					status = http.StatusServiceUnavailable
					code = "auth_unavailable"
					msg = "token verification temporarily unavailable"
				case errors.Is(err, auth.ErrMissingToken):
					msg = "missing bearer token"
				}
				writeError(w, status, code, msg)
				return
			}

			if hs := r.Header.Get(headerSubject); hs != "" && hs != claims.Subject {
				writeError(w, http.StatusUnauthorized, "unauthorized", "forward-auth subject mismatch")
				return
			}
			if hi := r.Header.Get(headerIssuer); hi != "" && hi != claims.Issuer {
				writeError(w, http.StatusUnauthorized, "unauthorized", "forward-auth issuer mismatch")
				return
			}
			if ht := r.Header.Get(headerTokenUse); ht != "" && ht != claims.TokenUse {
				writeError(w, http.StatusUnauthorized, "unauthorized", "forward-auth token_use mismatch")
				return
			}

			p := auth.Principal{
				Issuer:    claims.Issuer,
				Subject:   claims.Subject,
				ClientID:  claims.ClientID,
				TokenUse:  claims.TokenUse,
				SessionID: claims.SessionID,
			}
			next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
		})
	}
}
