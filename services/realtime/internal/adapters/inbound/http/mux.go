// Package httpapi exposes Realtime HTTP routes. Traefik strips /realtime, so the
// service sees /v1/tickets (ForwardAuth + local verify) and /ws (ticket only).
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/inbound/ws"
	"github.com/devcldkai229/glitch/services/realtime/internal/application/issueticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/auth"
	"github.com/devcldkai229/glitch/services/realtime/internal/domain/ticket"
	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"
)

// Deps wires Realtime HTTP handlers. Nil dependencies make their routes answer 503.
type Deps struct {
	Verifier       auth.Verifier
	IssueTicket    *issueticket.Handler
	Tickets        ports.TicketStore
	Hub            *hub.Hub
	Authz          ports.Authorizer
	AllowedOrigins []string
	MaxFrame       int64
	MaxSubs        int
	Heartbeat      time.Duration
	IdleTimeout    time.Duration
	Now            func() time.Time
	// Presence (online counters) and Ephemeral (typing). Optional.
	Presence  ports.Presence
	Ephemeral ports.Ephemeral
	// ReauthLead: reauth_required this long before token expiry (default 60s).
	ReauthLead time.Duration
}

// NewMux returns the HTTP handler for Realtime.
func NewMux(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)
	if deps.Verifier != nil {
		mux.Handle("POST /v1/tickets", RequireAccessToken(deps.Verifier)(http.HandlerFunc(handleIssueTicket(deps.IssueTicket))))
		mux.Handle("POST /v1/presence/query", RequireAccessToken(deps.Verifier)(http.HandlerFunc(handlePresence(deps.Presence))))
	}
	mux.HandleFunc("GET /ws", handleWS(deps))
	return mux
}

func handleLive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func handleIssueTicket(h *issueticket.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
			return
		}
		out, err := h.Handle(r.Context(), issueticket.Input{Issuer: p.Issuer, Subject: p.Subject, TokenExp: p.Exp})
		switch {
		case errors.Is(err, ports.ErrInactive):
			writeError(w, http.StatusForbidden, "FORBIDDEN", "account is not active")
			return
		case errors.Is(err, ports.ErrUnavailable):
			log.Printf("realtime: issue ticket: %v", err)
			writeError(w, http.StatusServiceUnavailable, "unavailable", "ticket service unavailable")
			return
		case err != nil:
			log.Printf("realtime: issue ticket: %v", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"ticket": out.Ticket, "ws_url": out.WSURL, "expires_at": out.ExpiresAt.UTC().Format(time.RFC3339),
		})
	}
}

// handleWS redeems the ticket before upgrading: an invalid or reused ticket is a
// plain 401 and never costs a WebSocket.
func handleWS(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Hub == nil || d.Tickets == nil || d.Authz == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "realtime not configured")
			return
		}
		if d.Hub.Draining() {
			w.Header().Set("Retry-After", "5")
			writeError(w, http.StatusServiceUnavailable, "draining", "node is shutting down")
			return
		}
		raw := r.URL.Query().Get("ticket")
		if ticket.Validate(raw) != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid ticket")
			return
		}
		t, err := d.Tickets.Redeem(r.Context(), ticket.Hash(raw))
		switch {
		case errors.Is(err, ports.ErrTicketNotFound):
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid ticket")
			return
		case err != nil:
			log.Printf("realtime: redeem ticket: %v", err)
			writeError(w, http.StatusServiceUnavailable, "unavailable", "ticket store unavailable")
			return
		}
		now := time.Now()
		if d.Now != nil {
			now = d.Now()
		}
		if !t.TokenExp.After(now) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "token expired")
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			OriginPatterns:  d.AllowedOrigins,
			CompressionMode: websocket.CompressionDisabled, // D-R4: off until benchmarked
		})
		if err != nil {
			return // Accept already wrote the HTTP error
		}
		conn.SetReadLimit(d.MaxFrame)
		client, err := d.Hub.Register(r.Context(), t.UserID)
		if err != nil {
			// Broker down: without the user stream the session would silently miss events.
			_ = conn.Close(websocket.StatusInternalError, protocol.ErrBrokerDown)
			return
		}
		session := &ws.Session{
			Conn: conn, Client: client, Hub: d.Hub, Authz: d.Authz,
			TokenExp: t.TokenExp, MaxSubs: d.MaxSubs, Heartbeat: d.Heartbeat, IdleTimeout: d.IdleTimeout,
			Tickets: d.Tickets, Presence: d.Presence, Ephemeral: d.Ephemeral, Now: d.Now, ReauthLead: d.ReauthLead,
		}
		session.Run(r.Context())
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

// MaxPresenceQuery bounds one presence lookup (one MGET).
const MaxPresenceQuery = 100

// handlePresence answers {items:[{user_id, online}]} for up to 100 users.
// Presence is coarse (online somewhere) and not private within GLITCH; when
// Redis is down every user is reported as unknown (online: null).
func handlePresence(p ports.Presence) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			UserIDs []string `json:"user_ids"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil ||
			len(body.UserIDs) == 0 || len(body.UserIDs) > MaxPresenceQuery {
			writeError(w, http.StatusBadRequest, "invalid_input", "user_ids: 1..100 UUIDs")
			return
		}
		ids := make([]uuid.UUID, 0, len(body.UserIDs))
		for _, raw := range body.UserIDs {
			id, err := uuid.Parse(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "user_ids must be UUIDs")
				return
			}
			ids = append(ids, id)
		}
		items := make([]map[string]any, 0, len(ids))
		var online map[uuid.UUID]bool
		var err error
		if p != nil {
			online, err = p.Online(r.Context(), ids)
		}
		for _, id := range ids {
			item := map[string]any{"user_id": id.String(), "online": nil}
			if p != nil && err == nil {
				item["online"] = online[id]
			}
			items = append(items, item)
		}
		if err != nil {
			log.Printf("realtime: presence query: %v", err)
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}
