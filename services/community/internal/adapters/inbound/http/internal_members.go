package httpapi

import (
	"net/http"
	"strconv"

	"github.com/devcldkai229/glitch/services/community/internal/application/internalauthz"
	"github.com/google/uuid"
)

// POST /internal/v1/authz/check-users {channel_id, user_ids:[≤500], need} (#64)
func handleInternalAuthzCheckUsers(h *internalauthz.UsersHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body struct {
			ChannelID string   `json:"channel_id"`
			UserIDs   []string `json:"user_ids"`
			Need      []string `json:"need"`
		}
		if !decodeInternalJSON(w, r, &body) {
			return
		}
		channelID, err := uuid.Parse(body.ChannelID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel_id must be a UUID")
			return
		}
		users := make([]uuid.UUID, len(body.UserIDs))
		for i, raw := range body.UserIDs {
			if users[i], err = uuid.Parse(raw); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "user_ids must be UUIDs")
				return
			}
		}
		out, err := h.Handle(r.Context(), internalauthz.UsersInput{ChannelID: channelID, UserIDs: users, Need: body.Need})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, len(out.Items))
		for i, it := range out.Items {
			items[i] = map[string]any{"user_id": it.UserID.String(), "allowed": it.Allowed}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"community_id": out.CommunityID.String(), "items": items, "ttl_ms": out.TTLMS,
		})
	}
}

// POST /internal/v1/authz/community-check {user_id, community_id, need} (#65)
func handleInternalAuthzCommunityCheck(h *internalauthz.CommunityHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body struct {
			UserID      string   `json:"user_id"`
			CommunityID string   `json:"community_id"`
			Need        []string `json:"need"`
			Target      string   `json:"target_user_id"`
		}
		if !decodeInternalJSON(w, r, &body) {
			return
		}
		var target uuid.UUID
		if body.Target != "" {
			t, err := uuid.Parse(body.Target)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "target_user_id must be a UUID")
				return
			}
			target = t
		}
		userID, err := uuid.Parse(body.UserID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "user_id must be a UUID")
			return
		}
		communityID, err := uuid.Parse(body.CommunityID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "community_id must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), internalauthz.CommunityInput{UserID: userID, CommunityID: communityID, Need: body.Need, TargetUserID: target})
		if err != nil {
			writeAppError(w, err)
			return
		}
		missing := out.Missing
		if missing == nil {
			missing = []string{}
		}
		var status any
		if out.MemberStatus != "" {
			status = out.MemberStatus
		}
		resp := map[string]any{
			"allowed": out.Allowed, "is_owner": out.IsOwner, "member_status": status,
			"bits": out.Bits, "missing": missing, "policy_version": out.PolicyVersion, "ttl_ms": out.TTLMS,
		}
		if target != uuid.Nil {
			resp["can_moderate"] = out.CanModerate
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// GET /internal/v1/communities/{cid}/roles/{rid}/members?limit=≤500 (#63)
func handleInternalRoleMembers(h *internalauthz.RoleMembersHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		cid, err := uuid.Parse(r.PathValue("cid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "community id must be a UUID")
			return
		}
		rid, err := uuid.Parse(r.PathValue("rid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "role id must be a UUID")
			return
		}
		limit := 0
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if limit, err = strconv.Atoi(raw); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be an integer")
				return
			}
		}
		out, err := h.Handle(r.Context(), internalauthz.RoleMembersInput{CommunityID: cid, RoleID: rid, Limit: limit})
		if err != nil {
			writeAppError(w, err)
			return
		}
		ids := make([]string, len(out.UserIDs))
		for i, id := range out.UserIDs {
			ids[i] = id.String()
		}
		writeJSON(w, http.StatusOK, map[string]any{"user_ids": ids, "truncated": out.Truncated})
	}
}
