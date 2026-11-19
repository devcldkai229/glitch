package httpapi

import (
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/realtime/internal/auth"
)

const (
	headerSubject  = "X-Glitch-Subject"
	headerIssuer   = "X-Glitch-Issuer"
	headerTokenUse = "X-Glitch-Token-Use"
)

var errForwardAuthMismatch = errors.New("forward-auth claim mismatch")

// RequireAccessToken re-verifies the Bearer access token (ForwardAuth already
// ran at the edge) and rejects forwarded headers that disagree with the claims.
func RequireAccessToken(v auth.Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, err := v.Verify(r.Context(), r.Header.Get("Authorization"))
			if err == nil {
				err = checkForwarded(r, claims)
			}
			if err != nil {
				writeAuthError(w, err)
				return
			}
			p := auth.Principal{
				Issuer: claims.Issuer, Subject: claims.Subject, ClientID: claims.ClientID,
				TokenUse: claims.TokenUse, AuthTime: claims.AuthTime, Exp: claims.Exp,
			}
			next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
		})
	}
}

func checkForwarded(r *http.Request, c auth.Claims) error {
	for h, want := range map[string]string{headerSubject: c.Subject, headerIssuer: c.Issuer, headerTokenUse: c.TokenUse} {
		if got := r.Header.Get(h); got != "" && got != want {
			return errForwardAuthMismatch
		}
	}
	return nil
}

func writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrJWKSUnavailable):
		writeError(w, http.StatusServiceUnavailable, "auth_unavailable", "token verification temporarily unavailable")
	case errors.Is(err, auth.ErrMissingToken):
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing bearer token")
	case errors.Is(err, errForwardAuthMismatch):
		writeError(w, http.StatusUnauthorized, "unauthorized", "forward-auth claim mismatch")
	default:
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid or missing access token")
	}
}
