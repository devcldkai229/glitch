package httpapi

import (
	"crypto/subtle"
	"net/http"
)

const headerInternalKey = "X-Glitch-Internal-Key"

// RequireInternalKey gates service-to-service routes with a shared secret.
// When expected is empty, the route returns 503 (misconfigured).
func RequireInternalKey(expected string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if expected == "" {
				writeError(w, http.StatusServiceUnavailable, "unavailable", "internal API not configured")
				return
			}
			got := r.Header.Get(headerInternalKey)
			if subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
				writeError(w, http.StatusUnauthorized, "unauthorized", "invalid internal key")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
