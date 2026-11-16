package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/devcldkai229/glitch/services/community/internal/application/internalchannel"
	"github.com/google/uuid"
)

type authzCheckBody struct {
	UserID    string   `json:"user_id"`
	ChannelID string   `json:"channel_id"`
	Need      []string `json:"need"`
}

func handleInternalAuthzCheck(h *internalauthz.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body authzCheckBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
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
		resp := map[string]any{
			"allowed":            out.Allowed,
			"bits":               out.Bits,
			"community_id":       nullUUID(out.CommunityID),
			"channel_type":       out.ChannelType,
			"channel_state":      out.ChannelState,
			"slowmode_seconds":   out.SlowmodeSeconds,
			"muted_until":        formatTimePtr(out.MutedUntil),
			"policy_version":     out.PolicyVersion,
			"permission_version": out.PermissionVersion,
			"roles_version":      out.RolesVersion,
			"ttl_ms":             out.TTLMS,
		}
		if out.Missing != nil {
			resp["missing"] = out.Missing
		} else {
			resp["missing"] = []string{}
		}
		writeJSON(w, http.StatusOK, resp)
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
		})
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
