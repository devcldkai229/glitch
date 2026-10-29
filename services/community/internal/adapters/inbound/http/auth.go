package httpapi

import (
	"errors"
	"net/http"

	"github.com/devcldkai229/glitch/services/community/internal/auth"
)

const (
	headerSubject  = "X-Glitch-Subject"
	headerIssuer   = "X-Glitch-Issuer"
	headerTokenUse = "X-Glitch-Token-Use"
)

// RequireAccessToken verifies the Bearer access token and puts Principal on context.
func RequireAccessToken(v auth.Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := verifyPrincipal(r, v)
			if err != nil {
				writeAuthError(w, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
		})
	}
}

// OptionalAccessToken attaches Principal when a Bearer token is present and valid.
// Missing token continues as guest. Invalid/unavailable token still fails closed.
func OptionalAccessToken(v auth.Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authz := r.Header.Get("Authorization")
			if authz == "" {
				next.ServeHTTP(w, r)
				return
			}
			p, err := verifyPrincipal(r, v)
			if err != nil {
				writeAuthError(w, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
		})
	}
}

func verifyPrincipal(r *http.Request, v auth.Verifier) (auth.Principal, error) {
	claims, err := v.Verify(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		return auth.Principal{}, err
	}
	if hs := r.Header.Get(headerSubject); hs != "" && hs != claims.Subject {
		return auth.Principal{}, errForwardAuthMismatch
	}
	if hi := r.Header.Get(headerIssuer); hi != "" && hi != claims.Issuer {
		return auth.Principal{}, errForwardAuthMismatch
	}
	if ht := r.Header.Get(headerTokenUse); ht != "" && ht != claims.TokenUse {
		return auth.Principal{}, errForwardAuthMismatch
	}
	return auth.Principal{
		Issuer:   claims.Issuer,
		Subject:  claims.Subject,
		ClientID: claims.ClientID,
		TokenUse: claims.TokenUse,
		AuthTime: claims.AuthTime,
	}, nil
}

var errForwardAuthMismatch = errors.New("forward-auth claim mismatch")

func writeAuthError(w http.ResponseWriter, err error) {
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
	case errors.Is(err, errForwardAuthMismatch):
		msg = "forward-auth claim mismatch"
	}
	writeError(w, status, code, msg)
}
