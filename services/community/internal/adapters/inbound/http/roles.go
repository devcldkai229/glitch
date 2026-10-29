package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/createrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/deleterole"
	"github.com/devcldkai229/glitch/services/community/internal/application/grantrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/listrolemembers"
	"github.com/devcldkai229/glitch/services/community/internal/application/listroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchrole"
	"github.com/devcldkai229/glitch/services/community/internal/application/reorderroles"
	"github.com/devcldkai229/glitch/services/community/internal/application/revokerole"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func roleJSON(r ports.RoleRow) map[string]any {
	body := map[string]any{
		"id":         r.ID.String(),
		"name":       r.Name,
		"priority":   r.Priority,
		"allow_bits": r.AllowBits.BitString(),
		"deny_bits":  r.DenyBits.BitString(),
		"is_default": r.IsDefault,
		"is_managed": r.IsManaged,
		"version":    r.Version,
	}
	if r.ColorHex != nil {
		body["color_hex"] = *r.ColorHex
	}
	return body
}

func parseBitString(s string) (role.PermissionSet, error) {
	var p role.PermissionSet
	if err := p.Scan(s); err != nil {
		return role.PermissionSet{}, err
	}
	return p, nil
}

func handleListRoles(h *listroles.Handler) http.HandlerFunc {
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
		out, err := h.Handle(r.Context(), listroles.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			IfNoneMatch: r.Header.Get("If-None-Match"),
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("ETag", `"`+out.ETag+`"`)
		if out.NotModified {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		items := make([]map[string]any, 0, len(out.Items))
		for _, it := range out.Items {
			items = append(items, roleJSON(it))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateRole(h *createrole.Handler) http.HandlerFunc {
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
		var raw map[string]json.RawMessage
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		in := createrole.Input{Issuer: p.Issuer, Subject: p.Subject, CommunityID: id}
		if v, ok := raw["name"]; ok {
			_ = json.Unmarshal(v, &in.Name)
		}
		if v, ok := raw["priority"]; ok {
			var n int
			if err := json.Unmarshal(v, &n); err == nil {
				in.Priority = &n
			}
		}
		if v, ok := raw["color_hex"]; ok {
			if string(v) == "null" {
				empty := ""
				_ = empty
				in.ColorHex = nil
			} else {
				var s string
				if err := json.Unmarshal(v, &s); err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "color_hex must be a string or null")
					return
				}
				in.ColorHex = &s
			}
		}
		if v, ok := raw["allow_bits"]; ok {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "allow_bits must be a bit string")
				return
			}
			bits, err := parseBitString(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid allow_bits")
				return
			}
			in.AllowBits = &bits
		}
		if v, ok := raw["deny_bits"]; ok {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "deny_bits must be a bit string")
				return
			}
			bits, err := parseBitString(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid deny_bits")
				return
			}
			in.DenyBits = &bits
		}
		out, err := h.Handle(r.Context(), in)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, roleJSON(out))
	}
}

func handlePatchRole(h *patchrole.Handler) http.HandlerFunc {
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
		rid, err := uuid.Parse(r.PathValue("roleId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "roleId must be a UUID")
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
		in := patchrole.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, RoleID: rid,
			ExpectedVersion: versionFromRequest(r, bodyVersion),
		}
		if v, ok := raw["name"]; ok {
			in.SetName = true
			_ = json.Unmarshal(v, &in.Name)
		}
		if v, ok := raw["priority"]; ok {
			in.SetPriority = true
			_ = json.Unmarshal(v, &in.Priority)
		}
		if v, ok := raw["color_hex"]; ok {
			in.SetColor = true
			if string(v) != "null" {
				var s string
				if err := json.Unmarshal(v, &s); err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "color_hex must be a string or null")
					return
				}
				in.ColorHex = &s
			}
		}
		if v, ok := raw["allow_bits"]; ok {
			in.SetAllow = true
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "allow_bits must be a bit string")
				return
			}
			bits, err := parseBitString(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid allow_bits")
				return
			}
			in.AllowBits = bits
		}
		if v, ok := raw["deny_bits"]; ok {
			in.SetDeny = true
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "deny_bits must be a bit string")
				return
			}
			bits, err := parseBitString(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid deny_bits")
				return
			}
			in.DenyBits = bits
		}
		out, err := h.Handle(r.Context(), in)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, roleJSON(out))
	}
}

func handleDeleteRole(h *deleterole.Handler) http.HandlerFunc {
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
		rid, err := uuid.Parse(r.PathValue("roleId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "roleId must be a UUID")
			return
		}
		if err := h.Handle(r.Context(), deleterole.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, RoleID: rid,
		}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleReorderRoles(h *reorderroles.Handler) http.HandlerFunc {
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
		var body struct {
			Roles []struct {
				RoleID   string `json:"role_id"`
				Priority int    `json:"priority"`
				Version  int64  `json:"version"`
			} `json:"roles"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		items := make([]reorderroles.Item, 0, len(body.Roles))
		for _, it := range body.Roles {
			rid, err := uuid.Parse(it.RoleID)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "role_id must be a UUID")
				return
			}
			items = append(items, reorderroles.Item{
				RoleID: rid, Priority: it.Priority, ExpectedVersion: it.Version,
			})
		}
		if err := h.Handle(r.Context(), reorderroles.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, Items: items,
		}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleGrantRole(h *grantrole.Handler) http.HandlerFunc {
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
		rid, err := uuid.Parse(r.PathValue("roleId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "roleId must be a UUID")
			return
		}
		var body struct {
			ExpiresAt *string `json:"expires_at"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body)
		var expires *time.Time
		if body.ExpiresAt != nil && *body.ExpiresAt != "" {
			t, err := time.Parse(time.RFC3339, *body.ExpiresAt)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "expires_at must be RFC3339")
				return
			}
			expires = &t
		}
		out, err := h.Handle(r.Context(), grantrole.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			TargetUserID: uid, RoleID: rid, ExpiresAt: expires,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"created": out.Created})
	}
}

func handleRevokeRole(h *revokerole.Handler) http.HandlerFunc {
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
		rid, err := uuid.Parse(r.PathValue("roleId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "roleId must be a UUID")
			return
		}
		if err := h.Handle(r.Context(), revokerole.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			TargetUserID: uid, RoleID: rid,
		}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleListRoleMembers(h *listrolemembers.Handler) http.HandlerFunc {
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
		rid, err := uuid.Parse(r.PathValue("roleId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "roleId must be a UUID")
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
		out, err := h.Handle(r.Context(), listrolemembers.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, RoleID: rid,
			Cursor: r.URL.Query().Get("cursor"), Limit: limit,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(out.Items))
		for _, it := range out.Items {
			row := map[string]any{
				"user_id":       it.UserID.String(),
				"membership_id": it.MembershipID.String(),
				"granted_at":    it.GrantedAt.UTC().Format(time.RFC3339),
			}
			if it.ExpiresAt != nil {
				row["expires_at"] = it.ExpiresAt.UTC().Format(time.RFC3339)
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
