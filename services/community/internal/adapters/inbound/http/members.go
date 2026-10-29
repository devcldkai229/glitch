package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/getmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/joincommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/kickmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/leavecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listjoinrequests"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/mypermissions"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchmember"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchownnickname"
	"github.com/devcldkai229/glitch/services/community/internal/application/resolvejoinrequest"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func handleJoinCommunity(h *joincommunity.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		var key *uuid.UUID
		if raw := r.Header.Get("Idempotency-Key"); raw != "" {
			k, err := uuid.Parse(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "Idempotency-Key must be a UUID")
				return
			}
			key = &k
		}
		out, err := h.Handle(r.Context(), joincommunity.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, IdempotencyKey: key,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		status := http.StatusOK
		if out.Status == "PENDING" {
			status = http.StatusAccepted
		}
		writeJSON(w, status, map[string]any{
			"membership_id": out.MembershipID.String(),
			"status":        out.Status,
			"member_count":  out.MemberCount,
		})
	}
}

func handleLeaveCommunity(h *leavecommunity.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		if err := h.Handle(r.Context(), leavecommunity.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
		}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleListMembers(h *listmembers.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
				return
			}
			limit = n
		}
		out, err := h.Handle(r.Context(), listmembers.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			Cursor: r.URL.Query().Get("cursor"), Limit: limit,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(out.Items))
		for _, it := range out.Items {
			row := map[string]any{
				"user_id":   it.UserID.String(),
				"joined_at": it.JoinedAt.UTC().Format(time.RFC3339),
				"role_ids":  uuidStrings(it.RoleIDs),
			}
			if it.Nickname != nil {
				row["nickname"] = *it.Nickname
			}
			if it.MutedUntil != nil {
				row["muted_until"] = it.MutedUntil.UTC().Format(time.RFC3339)
			}
			items = append(items, row)
		}
		body := map[string]any{"items": items}
		if out.NextCursor != "" {
			body["next_cursor"] = out.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func handleGetMember(h *getmember.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		uid, err := uuid.Parse(r.PathValue("userId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "userId must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), getmember.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, TargetUser: uid,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		body := map[string]any{
			"user_id":   out.UserID.String(),
			"joined_at": out.JoinedAt.UTC().Format(time.RFC3339),
			"status":    out.Status,
			"version":   out.Version,
			"role_ids":  uuidStrings(out.RoleIDs),
		}
		if out.Nickname != nil {
			body["nickname"] = *out.Nickname
		}
		if out.MutedUntil != nil {
			body["muted_until"] = out.MutedUntil.UTC().Format(time.RFC3339)
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func handleMyPermissions(h *mypermissions.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		var channelID *uuid.UUID
		if raw := r.URL.Query().Get("channel_id"); raw != "" {
			cid, err := uuid.Parse(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "channel_id must be a UUID")
				return
			}
			channelID = &cid
		}
		out, err := h.Handle(r.Context(), mypermissions.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, ChannelID: channelID,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		body := map[string]any{
			"permissions":    out.Permissions,
			"policy_version": out.PolicyVersion,
			"roles_version":  out.RolesVersion,
		}
		if out.ChannelID != nil {
			body["channel_id"] = out.ChannelID.String()
		}
		if out.PermissionVersion != nil {
			body["permission_version"] = *out.PermissionVersion
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

type memberPatchBody struct {
	Version    int64   `json:"version"`
	Nickname   *string `json:"nickname"`
	MutedUntil *string `json:"muted_until"`
}

func memberCardJSON(c ports.MemberCard) map[string]any {
	body := map[string]any{
		"user_id":   c.UserID.String(),
		"joined_at": c.JoinedAt.UTC().Format(time.RFC3339),
		"status":    c.Status,
		"version":   c.Version,
		"role_ids":  uuidStrings(c.RoleIDs),
	}
	if c.Nickname != nil {
		body["nickname"] = *c.Nickname
	}
	if c.MutedUntil != nil {
		body["muted_until"] = c.MutedUntil.UTC().Format(time.RFC3339)
	}
	return body
}

func handlePatchOwnNickname(h *patchownnickname.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		var req memberPatchBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil && err.Error() != "EOF" {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), patchownnickname.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			ExpectedVersion: versionFromRequest(r, req.Version),
			Nickname:        req.Nickname, SetNickname: true,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, memberCardJSON(out))
	}
}

func handlePatchMember(h *patchmember.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		uid, err := uuid.Parse(r.PathValue("userId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "userId must be a UUID")
			return
		}
		var raw map[string]json.RawMessage
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		var bodyVersion int64
		if v, ok := raw["version"]; ok {
			_ = json.Unmarshal(v, &bodyVersion)
		}
		in := patchmember.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, TargetUserID: uid,
			ExpectedVersion: versionFromRequest(r, bodyVersion),
		}
		if v, ok := raw["nickname"]; ok {
			in.SetNickname = true
			if string(v) != "null" {
				var s string
				if err := json.Unmarshal(v, &s); err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "nickname must be a string or null")
					return
				}
				in.Nickname = &s
			}
		}
		if v, ok := raw["muted_until"]; ok {
			in.SetMute = true
			if string(v) != "null" {
				var s string
				if err := json.Unmarshal(v, &s); err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "muted_until must be RFC3339 or null")
					return
				}
				t, err := time.Parse(time.RFC3339, s)
				if err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "muted_until must be RFC3339 or null")
					return
				}
				in.MutedUntil = &t
			}
		}
		out, err := h.Handle(r.Context(), in)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, memberCardJSON(out))
	}
}

func handleListJoinRequests(h *listjoinrequests.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
				return
			}
			limit = n
		}
		out, err := h.Handle(r.Context(), listjoinrequests.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			Cursor: r.URL.Query().Get("cursor"), Limit: limit,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(out.Items))
		for _, it := range out.Items {
			items = append(items, map[string]any{
				"user_id":    it.UserID.String(),
				"created_at": it.CreatedAt.UTC().Format(time.RFC3339),
			})
		}
		body := map[string]any{"items": items}
		if out.NextCursor != "" {
			body["next_cursor"] = out.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func handleResolveJoinRequest(h *resolvejoinrequest.Handler, action ports.ResolveJoinAction) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		uid, err := uuid.Parse(r.PathValue("userId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "userId must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), resolvejoinrequest.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, TargetUserID: uid, Action: action,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"membership_id": out.MembershipID.String(),
			"status":        out.Status,
			"member_count":  out.MemberCount,
		})
	}
}

func handleKickMember(h *kickmember.Handler) http.HandlerFunc {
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
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		uid, err := uuid.Parse(r.PathValue("userId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "userId must be a UUID")
			return
		}
		if err := h.Handle(r.Context(), kickmember.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, TargetUserID: uid,
		}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
