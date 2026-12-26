package httpapi

import (
	"crypto/subtle"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/devcldkai229/glitch/services/identity/internal/auth"
)

// headerClientIP carries the browser's IP from the BFF. Identity trusts it
// only on requests that also carry the internal key, so a browser cannot
// pick its own login-failure bucket.
const headerClientIP = "X-Glitch-Client-IP"

// authPost guards the public POST /auth/* routes:
//   - the body must be declared application/json. Browsers send such a
//     request cross-site only after a CORS preflight, so another website
//     cannot submit these forms from a visitor's browser (login CSRF,
//     distributed mail bombing through register/forgot-password);
//   - the client IP (for per-source login limits) is put on the context.
func authPost(internalKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "invalid_input", "Content-Type must be application/json")
			return
		}
		ctx := auth.WithClientIP(r.Context(), clientIP(r, internalKey))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// clientIP is the BFF-reported IP when the internal key matches, else the
// connection's remote address.
func clientIP(r *http.Request, internalKey string) string {
	if internalKey != "" {
		got := r.Header.Get(headerInternalKey)
		if subtle.ConstantTimeCompare([]byte(got), []byte(internalKey)) == 1 {
			if ip, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(headerClientIP))); err == nil {
				return ip.Unmap().String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return ""
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Unmap().String()
	}
	return ""
}
