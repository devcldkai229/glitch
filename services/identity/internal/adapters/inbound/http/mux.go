package httpapi

import (
	"net/http"

	"github.com/devcldkai229/glitch/services/identity/internal/application/getme"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
)

// Deps wires Identity HTTP handlers.
type Deps struct {
	Verifier auth.Verifier
	GetMe    *getme.Handler
	Sync     *syncprofile.Handler
}

// NewMux returns the HTTP handler for Identity.
func NewMux(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)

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
