// Package httpapi exposes Realtime HTTP routes. Traefik strips /realtime, so the
// service sees /v1/tickets (ForwardAuth + local verify) and /ws (ticket only).
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/prometheus/client_golang/prometheus"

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
	// Admission bounds new connections per second (nil = unbounded).
	Admission Admitter
	// InternalKey gates /internal/v1/* (empty = 503).
	InternalKey string
	// Recheck re-authorizes a session's subscriptions every RecheckEvery
	// and after reauth (nil = off).
	Recheck      func(c *hub.Client)
	RecheckEvery time.Duration
	// Jitter returns a random duration in [0, d) for retry hints (tests pin it).
	Jitter func(d time.Duration) time.Duration
}

// Admitter is the per-node admission gate (admission.Bucket).
type Admitter interface {
	Allow() (bool, time.Duration)
}

var admissionRejected = prometheus.NewCounter(prometheus.CounterOpts{
	Name: "realtime_ws_admission_rejected_total",
	Help: "WebSocket handshakes closed with 4429 because the node was over its admission rate.",
})

func init() { obs.Registry.MustRegister(admissionRejected) }

// rejectedCount mirrors the counter for /internal/v1/stats.
var rejectedCount atomic.Uint64

// NewMux returns the HTTP handler for Realtime.
func NewMux(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", handleLive)
	if deps.Verifier != nil {
		mux.Handle("POST /v1/tickets", RequireAccessToken(deps.Verifier)(http.HandlerFunc(handleIssueTicket(deps.IssueTicket))))
		mux.Handle("POST /v1/presence/query", RequireAccessToken(deps.Verifier)(http.HandlerFunc(handlePresence(deps.Presence))))
	}
	mux.HandleFunc("GET /ws", handleWS(deps))
	mux.Handle("GET /internal/v1/stats", RequireInternalKey(deps.InternalKey)(http.HandlerFunc(handleStats(deps.Hub))))
	return mux
}

// handleStats reports this node's load for debugging and capacity checks.
// Counts only: no user, channel or community IDs.
func handleStats(h *hub.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "realtime not configured")
			return
		}
		total, deepest := h.QueueDepth()
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"connections":        h.ClientCount(),
			"users":              h.UserCount(),
			"channels":           h.ChannelCount(),
			"queued_frames":      total,
			"max_queue_depth":    deepest,
			"dropped_events":     h.Dropped(),
			"admission_rejected": rejectedCount.Load(),
			"draining":           h.Draining(),
		})
	}
}

// retryAfter turns the bucket's wait into a whole-second hint with jitter, so
// clients rejected together do not come back together.
func retryAfter(wait time.Duration, jitter func(time.Duration) time.Duration) int {
	if jitter == nil {
		jitter = func(d time.Duration) time.Duration { return time.Duration(rand.Int64N(int64(d))) }
	}
	d := wait + jitter(2*time.Second)
	secs := int((d + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	return secs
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
		// Admission runs before the ticket is redeemed: a rejected client keeps
		// its ticket for the retry, and a storm never reaches Redis. The browser
		// cannot read a handshake status, so the rejection is a close code.
		if d.Admission != nil {
			if ok, wait := d.Admission.Allow(); !ok {
				admissionRejected.Inc()
				rejectedCount.Add(1)
				conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
					OriginPatterns: d.AllowedOrigins, CompressionMode: websocket.CompressionDisabled,
				})
				if err != nil {
					return
				}
				_ = conn.Close(protocol.CloseOverloaded, fmt.Sprintf("retry_after=%d", retryAfter(wait, d.Jitter)))
				return
			}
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
			Recheck: d.Recheck, RecheckEvery: d.RecheckEvery,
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
