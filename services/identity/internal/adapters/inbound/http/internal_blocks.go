package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/devcldkai229/glitch/services/identity/internal/application/checkblocks"
	"github.com/google/uuid"
)

// POST /internal/users/blocks/check {actor_id, user_ids:[≤500]} → {blocked_by, blocking}
func handleCheckBlocks(h *checkblocks.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var req struct {
			ActorID string   `json:"actor_id"`
			UserIDs []string `json:"user_ids"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		actor, err := uuid.Parse(req.ActorID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "actor_id must be a UUID")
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
		res, err := h.Handle(r.Context(), actor, ids)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"blocked_by": uuidStrings(res.BlockedBy), "blocking": uuidStrings(res.Blocking),
		})
	}
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
