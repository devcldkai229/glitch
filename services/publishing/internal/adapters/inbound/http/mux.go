// Package httpapi is the publishing HTTP adapter (stdlib ServeMux).
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/publishing/internal/auth"
)

// Pinger is the readiness probe of the database pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are the handler dependencies.
type Deps struct {
	Verifier    auth.Verifier
	DB          Pinger
	InternalKey string
	// Register adds the feature routes (filled as milestones land).
	Register func(mux *http.ServeMux, authMW, internalMW func(http.Handler) http.Handler)
}

// NewMux builds the router.
func NewMux(d Deps) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if d.DB == nil || d.DB.Ping(ctx) != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database not reachable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	if d.Register != nil {
		d.Register(mux, RequireAccessToken(d.Verifier), RequireInternalKey(d.InternalKey))
	}
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}
