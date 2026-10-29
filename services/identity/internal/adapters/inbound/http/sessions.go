package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/listsessions"
	"github.com/devcldkai229/glitch/services/identity/internal/auth"
)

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

func handleListSessions(h *listsessions.Handler) http.HandlerFunc {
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
		out, err := h.Handle(r.Context(), listsessions.Input{
			Issuer:  p.Issuer,
			Subject: p.Subject,
			Limit:   limit,
			Cursor:  r.URL.Query().Get("cursor"),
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
