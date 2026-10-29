package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/application/getuserstatus"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebatch"
	"github.com/devcldkai229/glitch/services/identity/internal/application/resolvebyoidc"
	"github.com/google/uuid"
)

type resolveBatchRequest struct {
	UserIDs []string `json:"user_ids"`
}

func handleResolveBatch(h *resolvebatch.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var req resolveBatchRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		ids := make([]uuid.UUID, 0, len(req.UserIDs))
		for _, raw := range req.UserIDs {
			id, err := uuid.Parse(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "user_ids must be UUIDs")
				return
			}
			ids = append(ids, id)
		}
		items, err := h.Handle(r.Context(), ids)
		if err != nil {
			writeAppError(w, err)
			return
		}
		out := make([]map[string]any, 0, len(items))
		for _, it := range items {
			if !it.Found {
				out = append(out, map[string]any{
					"id":    it.ID.String(),
					"found": false,
				})
				continue
			}
			row := map[string]any{
				"id":                 it.ID.String(),
				"found":              true,
				"handle":             it.Handle,
				"display_name":       it.DisplayName,
				"avatar_kind":        it.AvatarKind,
				"status":             it.Status,
				"profile_visibility": it.ProfileVisibility,
			}
			if it.AvatarStyle != nil {
				row["avatar_style"] = *it.AvatarStyle
			}
			if it.AvatarSeed != nil {
				row["avatar_seed"] = *it.AvatarSeed
			}
			if it.AvatarObjectKey != nil {
				row["avatar_object_key"] = *it.AvatarObjectKey
			}
			out = append(out, row)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": out})
	}
}

func handleGetUserStatus(h *getuserstatus.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":         out.ID.String(),
			"status":     out.Status,
			"updated_at": out.UpdatedAt.UTC().Format(time.RFC3339),
			"version":    out.Version,
		})
	}
}

func handleResolveByOIDC(h *resolvebyoidc.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		issuer := r.URL.Query().Get("issuer")
		subject := r.URL.Query().Get("subject")
		out, err := h.Handle(r.Context(), issuer, subject)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":     out.ID.String(),
			"status": out.Status,
		})
	}
}
