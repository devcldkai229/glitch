package httpapi

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/listsessions"
	"github.com/devcldkai229/glitch/services/identity/internal/application/managesessions"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
	"github.com/google/uuid"
)

// SessionHashHeader carries hex(SHA-256(app session id)) from the BFF. It
// only ever selects among the verified caller's own rows.
const SessionHashHeader = "X-Glitch-Session-Hash"

func sessionPrincipal(w http.ResponseWriter, r *http.Request, requireHash bool) (managesessions.Principal, bool) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
		return managesessions.Principal{}, false
	}
	hash, err := hex.DecodeString(r.Header.Get(SessionHashHeader))
	if err != nil || len(hash) != 32 {
		if requireHash {
			writeError(w, http.StatusBadRequest, "invalid_input", SessionHashHeader+" must be 64 hex characters")
			return managesessions.Principal{}, false
		}
		hash = nil
	}
	return managesessions.Principal{Issuer: p.Issuer, Subject: p.Subject, Hash: hash, Family: p.SessionID}, true
}

func writeSessionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, managesessions.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid request")
	case errors.Is(err, managesessions.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "session not found")
	case errors.Is(err, managesessions.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "account cannot sign in")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}

// POST /me/sessions {device_label} — record this sign-in.
func handleRegisterSession(h *managesessions.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := sessionPrincipal(w, r, true)
		if !ok {
			return
		}
		var body struct {
			DeviceLabel string `json:"device_label"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		if err := h.Register(r.Context(), p, body.DeviceLabel); err != nil {
			writeSessionError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /me/sessions/touch → {revoked}: the BFF ends revoked sessions.
func handleTouchSession(h *managesessions.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := sessionPrincipal(w, r, true)
		if !ok {
			return
		}
		revoked, err := h.Touch(r.Context(), p)
		if err != nil {
			writeSessionError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]bool{"revoked": revoked})
	}
}

// DELETE /me/sessions/current — sign out (logout).
func handleSignOutSession(h *managesessions.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := sessionPrincipal(w, r, true)
		if !ok {
			return
		}
		if err := h.SignOut(r.Context(), p); err != nil {
			writeSessionError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// DELETE /me/sessions/{id} — sign one device out.
func handleRevokeSession(h *managesessions.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := sessionPrincipal(w, r, false)
		if !ok {
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		if err := h.Revoke(r.Context(), p, id); err != nil {
			writeSessionError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /me/sessions/revoke-others → {revoked: n}.
func handleRevokeOtherSessions(h *managesessions.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := sessionPrincipal(w, r, true)
		if !ok {
			return
		}
		n, err := h.RevokeOthers(r.Context(), p)
		if err != nil {
			writeSessionError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{"revoked": n})
	}
}

type sessionItemResponse struct {
	ID               string  `json:"id"`
	DeviceLabel      *string `json:"device_label,omitempty"`
	StartedAt        string  `json:"started_at"`
	LastActiveAt     *string `json:"last_active_at,omitempty"`
	RevokedAt        *string `json:"revoked_at,omitempty"`
	RevocationReason *string `json:"revocation_reason,omitempty"`
	SessionStatus    string  `json:"session_status"`
	CurrentSession   bool    `json:"current_session"`
}

func handleListSessions(h *listsessions.Handler, m *managesessions.Handler) http.HandlerFunc {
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
		limit := 0
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be an integer")
				return
			}
			limit = n
		}
		var current uuid.UUID
		if m != nil {
			if sp, ok := sessionPrincipal(w, r, false); ok && sp.Hash != nil {
				current = m.CurrentID(r.Context(), sp)
			}
		}
		out, err := h.Handle(r.Context(), listsessions.Input{
			Issuer:    p.Issuer,
			Subject:   p.Subject,
			Limit:     limit,
			Cursor:    r.URL.Query().Get("cursor"),
			CurrentID: current,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]sessionItemResponse, 0, len(out.Items))
		for _, it := range out.Items {
			items = append(items, toSessionItemResponse(it))
		}
		body := map[string]any{"items": items}
		if out.NextCursor != "" {
			body["next_cursor"] = out.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func toSessionItemResponse(it listsessions.Item) sessionItemResponse {
	var lastActive *string
	if it.LastActiveAt != nil {
		s := it.LastActiveAt.UTC().Format(time.RFC3339)
		lastActive = &s
	}
	var revoked *string
	if it.RevokedAt != nil {
		s := it.RevokedAt.UTC().Format(time.RFC3339)
		revoked = &s
	}
	return sessionItemResponse{
		ID:               it.ID.String(),
		DeviceLabel:      it.DeviceLabel,
		StartedAt:        it.StartedAt.UTC().Format(time.RFC3339),
		LastActiveAt:     lastActive,
		RevokedAt:        revoked,
		RevocationReason: it.RevocationReason,
		SessionStatus:    string(it.SessionStatus),
		CurrentSession:   it.CurrentSession,
	}
}
