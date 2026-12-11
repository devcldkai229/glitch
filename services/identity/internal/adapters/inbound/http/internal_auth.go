package httpapi

import (
	"context"
	"crypto/subtle"
	"net/http"
)

const headerInternalKey = "X-Glitch-Internal-Key"

type opsServiceKey struct{}

// requireServiceKey gates the ops internal routes: each service has its own
// key, and the key names the service. No keys configured → 503.
func requireServiceKey(keys map[string]string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(keys) == 0 {
				writeError(w, http.StatusServiceUnavailable, "unavailable", "internal API not configured")
				return
			}
			got, service := []byte(r.Header.Get(headerInternalKey)), ""
			for name, key := range keys {
				if key != "" && subtle.ConstantTimeCompare(got, []byte(key)) == 1 {
					service = name
				}
			}
			if service == "" {
				writeError(w, http.StatusUnauthorized, "unauthorized", "invalid internal key")
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), opsServiceKey{}, service)))
		})
	}
}

// callingService is the service whose key the request presented.
func callingService(r *http.Request) string {
	s, _ := r.Context().Value(opsServiceKey{}).(string)
	return s
}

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
