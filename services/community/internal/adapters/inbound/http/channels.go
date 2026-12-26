package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/devcldkai229/glitch/services/community/internal/application/archivecategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/archivechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/createchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/deleteoverride"
	"github.com/devcldkai229/glitch/services/community/internal/application/getchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/listchannels"
	"github.com/devcldkai229/glitch/services/community/internal/application/listoverrides"
	"github.com/devcldkai229/glitch/services/community/internal/application/movechannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchcategory"
	"github.com/devcldkai229/glitch/services/community/internal/application/patchchannel"
	"github.com/devcldkai229/glitch/services/community/internal/application/putoverride"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorechannel"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

func handleListChannels(h *listchannels.Handler) http.HandlerFunc {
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
		out, err := h.Handle(r.Context(), listchannels.Input{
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
		cats := make([]map[string]any, 0, len(out.Categories))
		for _, c := range out.Categories {
			cats = append(cats, map[string]any{
				"id": c.ID.String(), "name": c.Name, "position": c.Position,
				"version": c.Version,
			})
		}
		chs := make([]map[string]any, 0, len(out.Channels))
		for _, ch := range out.Channels {
			item := map[string]any{
				"id": ch.ID.String(), "name": ch.Name, "slug": ch.Slug,
				"channel_type": ch.ChannelType, "visibility": ch.Visibility,
				"position": ch.Position, "nsfw": ch.NSFW, "state": ch.State,
				"permission_version": ch.PermissionVersion,
			}
			if ch.CategoryID != nil {
				item["category_id"] = ch.CategoryID.String()
			} else {
				item["category_id"] = nil
			}
			if ch.Topic != nil {
				item["topic"] = *ch.Topic
			}
			if ch.UserLimit != nil {
				item["user_limit"] = *ch.UserLimit
			}
			chs = append(chs, item)
		}
		writeJSON(w, http.StatusOK, map[string]any{"categories": cats, "channels": chs})
	}
}

func handleCreateCategory(h *createcategory.Handler) http.HandlerFunc {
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
			Name string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), createcategory.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id, Name: body.Name,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, categoryJSON(out))
	}
}

func handlePatchCategory(h *patchcategory.Handler) http.HandlerFunc {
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
		cid, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		catID, err := uuid.Parse(r.PathValue("catId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "catId must be a UUID")
			return
		}
		ver, err := parseIfMatchVersion(r.Header.Get("If-Match"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "If-Match version required")
			return
		}
		var body struct {
			Name     *string `json:"name"`
			BeforeID *string `json:"before_id"`
			AfterID  *string `json:"after_id"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		before, err := parseOptionalUUID(body.BeforeID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "before_id must be a UUID")
			return
		}
		after, err := parseOptionalUUID(body.AfterID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "after_id must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), patchcategory.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: cid, CategoryID: catID,
			ExpectedVersion: ver, Name: body.Name, BeforeID: before, AfterID: after,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, categoryJSON(out))
	}
}

func handleArchiveCategory(h *archivecategory.Handler) http.HandlerFunc {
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
		cid, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "id must be a UUID")
			return
		}
		catID, err := uuid.Parse(r.PathValue("catId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "catId must be a UUID")
			return
		}
		_, err = h.Handle(r.Context(), archivecategory.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: cid, CategoryID: catID,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleCreateChannel(h *createchannel.Handler) http.HandlerFunc {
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
			Name            string  `json:"name"`
			Slug            *string `json:"slug"`
			ChannelType     string  `json:"channel_type"`
			CategoryID      *string `json:"category_id"`
			Visibility      *string `json:"visibility"`
			Topic           *string `json:"topic"`
			NSFW            bool    `json:"nsfw"`
			SlowmodeSeconds *int    `json:"slowmode_seconds"`
			UserLimit       *int    `json:"user_limit"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		catID, err := parseOptionalUUID(body.CategoryID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "category_id must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), createchannel.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			Name: body.Name, Slug: body.Slug, ChannelType: body.ChannelType,
			CategoryID: catID, Visibility: body.Visibility, Topic: body.Topic,
			NSFW: body.NSFW, SlowmodeSeconds: body.SlowmodeSeconds, UserLimit: body.UserLimit,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, channelDetailJSON(out, nil))
	}
}

func handleGetChannel(h *getchannel.Handler) http.HandlerFunc {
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
		chID, err := uuid.Parse(r.PathValue("channelId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channelId must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), getchannel.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: chID,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		perms := out.Permissions.BitString()
		writeJSON(w, http.StatusOK, channelDetailJSON(out.Channel, &perms))
	}
}

func handlePatchChannel(h *patchchannel.Handler) http.HandlerFunc {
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
		chID, err := uuid.Parse(r.PathValue("channelId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channelId must be a UUID")
			return
		}
		ver, err := parseIfMatchVersion(r.Header.Get("If-Match"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "If-Match version required")
			return
		}
		var raw map[string]json.RawMessage
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		in := patchchannel.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: chID, ExpectedVersion: ver,
		}
		if v, ok := raw["name"]; ok {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid name")
				return
			}
			in.Name = &s
		}
		if v, ok := raw["topic"]; ok {
			if string(v) == "null" {
				in.ClearTopic = true
			} else {
				var s string
				if err := json.Unmarshal(v, &s); err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "invalid topic")
					return
				}
				in.Topic = &s
			}
		}
		if v, ok := raw["slowmode_seconds"]; ok {
			if string(v) == "null" {
				in.ClearSlowmode = true
			} else {
				var n int
				if err := json.Unmarshal(v, &n); err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "invalid slowmode_seconds")
					return
				}
				in.SlowmodeSeconds = &n
			}
		}
		if v, ok := raw["user_limit"]; ok {
			if string(v) == "null" {
				in.ClearUserLimit = true
			} else {
				var n int
				if err := json.Unmarshal(v, &n); err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "invalid user_limit")
					return
				}
				in.UserLimit = &n
			}
		}
		if v, ok := raw["nsfw"]; ok {
			var b bool
			if err := json.Unmarshal(v, &b); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid nsfw")
				return
			}
			in.NSFW = &b
		}
		if v, ok := raw["visibility"]; ok {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid visibility")
				return
			}
			in.Visibility = &s
		}
		if v, ok := raw["retention_days"]; ok {
			if string(v) == "null" {
				in.ClearRetention = true
			} else {
				var n int
				if err := json.Unmarshal(v, &n); err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "invalid retention_days")
					return
				}
				in.RetentionDays = &n
			}
		}
		out, err := h.Handle(r.Context(), in)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, channelDetailJSON(out, nil))
	}
}

func handleMoveChannel(h *movechannel.Handler) http.HandlerFunc {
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
		chID, err := uuid.Parse(r.PathValue("channelId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channelId must be a UUID")
			return
		}
		ver, err := parseIfMatchVersion(r.Header.Get("If-Match"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "If-Match version required")
			return
		}
		var raw map[string]json.RawMessage
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&raw); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		in := movechannel.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: chID, ExpectedVersion: ver,
		}
		if v, ok := raw["category_id"]; ok {
			if string(v) == "null" {
				in.ClearCategory = true
			} else {
				var s string
				if err := json.Unmarshal(v, &s); err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "invalid category_id")
					return
				}
				id, err := uuid.Parse(s)
				if err != nil {
					writeError(w, http.StatusBadRequest, "invalid_input", "category_id must be a UUID")
					return
				}
				in.CategoryID = &id
				in.SetCategory = true
			}
		}
		if v, ok := raw["before_id"]; ok && string(v) != "null" {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid before_id")
				return
			}
			id, err := uuid.Parse(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "before_id must be a UUID")
				return
			}
			in.BeforeID = &id
		}
		if v, ok := raw["after_id"]; ok && string(v) != "null" {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "invalid after_id")
				return
			}
			id, err := uuid.Parse(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "after_id must be a UUID")
				return
			}
			in.AfterID = &id
		}
		out, err := h.Handle(r.Context(), in)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, channelDetailJSON(out, nil))
	}
}

func categoryJSON(c ports.CategoryRow) map[string]any {
	return map[string]any{
		"id": c.ID.String(), "name": c.Name, "position": c.Position, "version": c.Version,
	}
}

func channelDetailJSON(d ports.ChannelDetail, permissions *string) map[string]any {
	body := map[string]any{
		"id": d.ID.String(), "community_id": d.CommunityID.String(),
		"name": d.Name, "slug": d.Slug, "channel_type": d.ChannelType,
		"visibility": d.Visibility, "position": d.Position, "nsfw": d.NSFW,
		"state": d.State, "permission_version": d.PermissionVersion, "version": d.Version,
	}
	if d.CategoryID != nil {
		body["category_id"] = d.CategoryID.String()
	} else {
		body["category_id"] = nil
	}
	if d.Topic != nil {
		body["topic"] = *d.Topic
	}
	if d.SlowmodeSeconds != nil {
		body["slowmode_seconds"] = *d.SlowmodeSeconds
	}
	if d.RetentionDays != nil {
		body["retention_days"] = *d.RetentionDays
	}
	if d.UserLimit != nil {
		body["user_limit"] = *d.UserLimit
	}
	if permissions != nil {
		body["permissions"] = *permissions
	}
	return body
}

func parseOptionalUUID(s *string) (*uuid.UUID, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(*s)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func parseIfMatchVersion(h string) (int64, error) {
	if h == "" {
		return 0, strconv.ErrSyntax
	}
	if len(h) >= 2 && h[0] == '"' && h[len(h)-1] == '"' {
		h = h[1 : len(h)-1]
	}
	return strconv.ParseInt(h, 10, 64)
}

func handleArchiveChannel(h *archivechannel.Handler) http.HandlerFunc {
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
		chID, err := uuid.Parse(r.PathValue("channelId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channelId must be a UUID")
			return
		}
		ver, _ := parseIfMatchVersion(r.Header.Get("If-Match"))
		out, err := h.Handle(r.Context(), archivechannel.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: chID, ExpectedVersion: ver,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		if out.AlreadyArchived {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusOK, channelDetailJSON(out.Channel, nil))
	}
}

func handleRestoreChannel(h *restorechannel.Handler) http.HandlerFunc {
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
		chID, err := uuid.Parse(r.PathValue("channelId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channelId must be a UUID")
			return
		}
		ver, err := parseIfMatchVersion(r.Header.Get("If-Match"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "If-Match version required")
			return
		}
		out, err := h.Handle(r.Context(), restorechannel.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: chID, ExpectedVersion: ver,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, channelDetailJSON(out, nil))
	}
}

func handleDeleteChannel(h *deletechannel.Handler) http.HandlerFunc {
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
		chID, err := uuid.Parse(r.PathValue("channelId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channelId must be a UUID")
			return
		}
		ver, _ := parseIfMatchVersion(r.Header.Get("If-Match"))
		_, err = h.Handle(r.Context(), deletechannel.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: chID, ExpectedVersion: ver,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleListOverrides(h *listoverrides.Handler) http.HandlerFunc {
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
		chID, err := uuid.Parse(r.PathValue("channelId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channelId must be a UUID")
			return
		}
		items, err := h.Handle(r.Context(), listoverrides.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: chID,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		out := make([]map[string]any, 0, len(items))
		for _, it := range items {
			out = append(out, overrideJSON(it))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": out})
	}
}

func handlePutOverride(h *putoverride.Handler) http.HandlerFunc {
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
		chID, err := uuid.Parse(r.PathValue("channelId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channelId must be a UUID")
			return
		}
		principalID, err := uuid.Parse(r.PathValue("principalId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "principalId must be a UUID")
			return
		}
		pt := r.PathValue("principalType")
		var body struct {
			AllowBits string `json:"allow_bits"`
			DenyBits  string `json:"deny_bits"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		allow, err := parseOverrideBits(body.AllowBits)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid allow_bits")
			return
		}
		deny, err := parseOverrideBits(body.DenyBits)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid deny_bits")
			return
		}
		out, err := h.Handle(r.Context(), putoverride.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: chID,
			PrincipalType: pt, PrincipalID: principalID, AllowBits: allow, DenyBits: deny,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, overrideJSON(out))
	}
}

func handleDeleteOverride(h *deleteoverride.Handler) http.HandlerFunc {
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
		chID, err := uuid.Parse(r.PathValue("channelId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channelId must be a UUID")
			return
		}
		principalID, err := uuid.Parse(r.PathValue("principalId"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "principalId must be a UUID")
			return
		}
		err = h.Handle(r.Context(), deleteoverride.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: chID,
			PrincipalType: r.PathValue("principalType"), PrincipalID: principalID,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func overrideJSON(o ports.ChannelOverrideRowDetail) map[string]any {
	return map[string]any{
		"id": o.ID.String(), "channel_id": o.ChannelID.String(),
		"principal_type": o.PrincipalType, "principal_id": o.PrincipalID.String(),
		"allow_bits": o.AllowBits.BitString(), "deny_bits": o.DenyBits.BitString(),
		"priority": o.Priority, "version": o.Version,
	}
}

func parseOverrideBits(s string) (role.PermissionSet, error) {
	var p role.PermissionSet
	if s == "" {
		return p, nil
	}
	if err := p.Scan(s); err != nil {
		return role.PermissionSet{}, err
	}
	return p, nil
}
