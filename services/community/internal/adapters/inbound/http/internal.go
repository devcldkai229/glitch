package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalmemberships"
	"github.com/devcldkai229/glitch/services/community/internal/application/ownedcommunities"
	"github.com/google/uuid"
)

// maxInternalBody bounds internal JSON bodies (#58 with 100 ids is ~4 KiB).
const maxInternalBody = 64 << 10

type authzCheckBody struct {
	UserID    string   `json:"user_id"`
	ChannelID string   `json:"channel_id"`
	Need      []string `json:"need"`
}

type authzCheckBatchBody struct {
	UserID     string   `json:"user_id"`
	ChannelIDs []string `json:"channel_ids"`
	Need       []string `json:"need"`
}

func handleInternalAuthzCheck(h *internalauthz.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body authzCheckBody
		if !decodeInternalJSON(w, r, &body) {
			return
		}
		userID, err := uuid.Parse(body.UserID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "user_id must be a UUID")
			return
		}
		channelID, err := uuid.Parse(body.ChannelID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel_id must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), internalauthz.Input{
			UserID: userID, ChannelID: channelID, Need: body.Need,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		resp := authzResultJSON(out)
		resp["ttl_ms"] = out.TTLMS
		writeJSON(w, http.StatusOK, resp)
	}
}

func handleInternalAuthzCheckBatch(h *internalauthz.BatchHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body authzCheckBatchBody
		if !decodeInternalJSON(w, r, &body) {
			return
		}
		userID, err := uuid.Parse(body.UserID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "user_id must be a UUID")
			return
		}
		ids := make([]uuid.UUID, len(body.ChannelIDs))
		for i, raw := range body.ChannelIDs {
			if ids[i], err = uuid.Parse(raw); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "channel_ids must be UUIDs")
				return
			}
		}
		out, err := h.Handle(r.Context(), internalauthz.BatchInput{UserID: userID, ChannelIDs: ids, Need: body.Need})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, len(out.Items))
		for i, it := range out.Items {
			m := authzResultJSON(it)
			m["channel_id"] = it.ChannelID.String()
			items[i] = m
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "ttl_ms": out.TTLMS})
	}
}

func handleInternalMemberships(h *internalmemberships.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		userID, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		ids, err := h.Handle(r.Context(), internalmemberships.Input{UserID: userID})
		if err != nil {
			writeAppError(w, err)
			return
		}
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = id.String()
		}
		writeJSON(w, http.StatusOK, map[string]any{"community_ids": out})
	}
}

func handleInternalGetChannel(h *internalchannel.Handler) http.HandlerFunc {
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
		out, err := h.Handle(r.Context(), internalchannel.Input{ChannelID: id})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"community_id":       out.CommunityID.String(),
			"channel_type":       out.ChannelType,
			"state":              out.State,
			"slowmode_seconds":   out.SlowmodeSeconds,
			"retention_days":     out.RetentionDays,
			"permission_version": out.PermissionVersion,
			"user_limit":         out.UserLimit,
		})
	}
}

// decodeInternalJSON bounds and decodes an internal request body; it writes 400 on failure.
func decodeInternalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxInternalBody)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
		return false
	}
	return true
}

// authzResultJSON is the shared decision shape of #57 and each #58 item.
func authzResultJSON(out internalauthz.Result) map[string]any {
	missing := out.Missing
	if missing == nil {
		missing = []string{}
	}
	return map[string]any{
		"allowed":            out.Allowed,
		"bits":               out.Bits,
		"missing":            missing,
		"community_id":       nullUUID(out.CommunityID),
		"channel_type":       out.ChannelType,
		"channel_state":      out.ChannelState,
		"slowmode_seconds":   out.SlowmodeSeconds,
		"muted_until":        formatTimePtr(out.MutedUntil),
		"policy_version":     out.PolicyVersion,
		"permission_version": out.PermissionVersion,
		"roles_version":      out.RolesVersion,
	}
}

func nullUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id.String()
}

func formatTimePtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func handleInternalOwnedCommunities(h *ownedcommunities.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		userID, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		items, err := h.Handle(r.Context(), userID)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}
