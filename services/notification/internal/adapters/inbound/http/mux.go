package httpapi

import (
	"net/http"

	"github.com/devcldkai229/glitch/services/notification/internal/application/inbox"
	"github.com/devcldkai229/glitch/services/notification/internal/application/prefs"
	"github.com/devcldkai229/glitch/services/notification/internal/auth"
)

// Deps are the handlers the mux serves.
type Deps struct {
	Verifier auth.Verifier
	Inbox    *inbox.Handler
	Prefs    *prefs.Handler
}

// NewMux returns the Notification HTTP API (notification-api-plan §2.1–§2.2).
// Every /v1 route needs a verified Cognito access token; there are no
// internal routes (fan-out arrives over SQS, not HTTP).
func NewMux(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)
	if d.Verifier == nil || d.Inbox == nil || d.Prefs == nil {
		return mux
	}
	authMW := RequireAccessToken(d.Verifier)
	route := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, authMW(h)) }

	route("GET /v1/notifications", handleList(d.Inbox))
	route("GET /v1/notifications/unread-count", handleUnreadCount(d.Inbox))
	route("POST /v1/notifications/badges", handleBadges(d.Inbox))
	route("POST /v1/notifications/read", handleMarkReadMany(d.Inbox))
	route("POST /v1/notifications/{id}/read", handleMarkRead(d.Inbox))
	route("DELETE /v1/notifications/{id}", handleHide(d.Inbox))
	route("GET /v1/notifications/{id}/target", handleTarget(d.Inbox))

	route("GET /v1/notification-preferences", handlePrefsList(d.Prefs))
	route("PUT /v1/notification-preferences/{scope}", handlePrefsPut(d.Prefs))
	route("DELETE /v1/notification-preferences/{scope}", handlePrefsDelete(d.Prefs))
	return mux
}

func handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
