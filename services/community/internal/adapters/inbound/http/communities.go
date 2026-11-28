package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/application/archivecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/createcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/deletecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovercommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/getcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/listmycommunities"
	"github.com/devcldkai229/glitch/services/community/internal/application/previewcommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/restorecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/slugavailability"
	"github.com/devcldkai229/glitch/services/community/internal/application/updatecommunity"
	"github.com/devcldkai229/glitch/services/community/internal/application/uploadurl"
	"github.com/devcldkai229/glitch/services/community/internal/auth"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

type createRequest struct {
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	Description *string  `json:"description"`
	Visibility  string   `json:"visibility"`
	JoinPolicy  string   `json:"join_policy"`
	TopicKeys   []string `json:"topic_keys"`
}

func handleCreateCommunity(h *createcommunity.Handler) http.HandlerFunc {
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
		var req createRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), createcommunity.Input{
			Issuer: p.Issuer, Subject: p.Subject,
			Name: req.Name, Slug: req.Slug, Description: req.Description,
			Visibility: req.Visibility, JoinPolicy: req.JoinPolicy,
			TopicKeys: req.TopicKeys,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id":               out.ID.String(),
			"slug":             out.Slug,
			"name":             out.Name,
			"visibility":       out.Visibility,
			"join_policy":      out.JoinPolicy,
			"member_count":     out.MemberCount,
			"version":          out.Version,
			"created_at":       out.CreatedAt.UTC().Format(time.RFC3339),
			"general_id":       out.GeneralID.String(),
			"announcements_id": out.AnnouncementsID.String(),
		})
	}
}

func handleSlugAvailability(h *slugavailability.Handler) http.HandlerFunc {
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
		okAvail, normalized, err := h.Handle(r.Context(), p.Issuer, p.Subject, r.URL.Query().Get("slug"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"available":  okAvail,
			"normalized": normalized,
		})
	}
}

func handleDiscover(h *discovercommunities.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		issuer, subject := "", ""
		if p, ok := auth.PrincipalFrom(r.Context()); ok {
			issuer, subject = p.Issuer, p.Subject
		}
		limit := 20
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil {
				limit = n
			}
		}
		rows, next, err := h.Handle(r.Context(), issuer, subject, r.URL.Query().Get("cursor"), limit)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			item := map[string]any{
				"id":           row.ID.String(),
				"slug":         row.Slug,
				"name":         row.Name,
				"member_count": row.MemberCount,
				"created_at":   row.CreatedAt.UTC().Format(time.RFC3339),
				"topic_keys":   topicsJSON(row.TopicKeys),
			}
			if row.IconObjectKey != nil {
				item["icon_object_key"] = *row.IconObjectKey
			}
			if row.BannerObjectKey != nil {
				item["banner_object_key"] = *row.BannerObjectKey
			}
			if row.Description != nil {
				item["description"] = *row.Description
			}
			items = append(items, item)
		}
		body := map[string]any{"items": items}
		if next != "" {
			body["next_cursor"] = next
		}
		writeJSON(w, http.StatusOK, body)
	}
}

func handlePreviewCommunity(h *previewcommunity.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		issuer, subject := "", ""
		if p, ok := auth.PrincipalFrom(r.Context()); ok {
			issuer, subject = p.Issuer, p.Subject
		}
		out, err := h.Handle(r.Context(), issuer, subject, r.PathValue("idOrSlug"), r.Header.Get("If-None-Match"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		if out.NotModified {
			w.Header().Set("ETag", `"`+out.ETag+`"`)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		hdr := out.Header
		cats := make([]map[string]any, 0, len(out.Categories))
		for _, cat := range out.Categories {
			chans := make([]map[string]any, 0, len(cat.Channels))
			for _, ch := range cat.Channels {
				item := map[string]any{
					"id":           ch.ID.String(),
					"name":         ch.Name,
					"slug":         ch.Slug,
					"channel_type": ch.ChannelType,
					"visibility":   ch.Visibility,
					"position":     ch.Position,
					"nsfw":         ch.NSFW,
				}
				if ch.Topic != nil {
					item["topic"] = *ch.Topic
				}
				if ch.CategoryID != nil {
					item["category_id"] = ch.CategoryID.String()
				}
				chans = append(chans, item)
			}
			catBody := map[string]any{
				"name":     cat.Name,
				"position": cat.Position,
				"channels": chans,
			}
			if cat.ID != uuid.Nil {
				catBody["id"] = cat.ID.String()
			}
			cats = append(cats, catBody)
		}
		rules := hdr.Rules
		if rules == nil {
			rules = []string{}
		}
		body := map[string]any{
			"id":               hdr.ID.String(),
			"slug":             hdr.Slug,
			"name":             hdr.Name,
			"visibility":       hdr.Visibility,
			"join_policy":      hdr.JoinPolicy,
			"member_count":     hdr.MemberCount,
			"state":            hdr.State,
			"policy_version":   hdr.PolicyVersion,
			"rules":            rules,
			"rules_version":    hdr.RulesVersion,
			"ai":               aiToJSON(hdr.AI),
			"topic_keys":       topicsJSON(hdr.TopicKeys),
			"primary_language": hdr.PrimaryLanguage,
			"categories":       cats,
		}
		if hdr.Description != nil {
			body["description"] = *hdr.Description
		}
		if hdr.IconObjectKey != nil {
			body["icon_object_key"] = *hdr.IconObjectKey
		}
		if hdr.BannerObjectKey != nil {
			body["banner_object_key"] = *hdr.BannerObjectKey
		}
		w.Header().Set("ETag", `"`+out.ETag+`"`)
		writeJSON(w, http.StatusOK, body)
	}
}

func handleGetCommunity(h *getcommunity.Handler) http.HandlerFunc {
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
		out, err := h.Handle(r.Context(), p.Issuer, p.Subject, r.PathValue("idOrSlug"), r.Header.Get("If-None-Match"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		if out.NotModified {
			w.Header().Set("ETag", `"`+out.ETag+`"`)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		hdr := out.Header
		body := map[string]any{
			"id":               hdr.ID.String(),
			"owner_user_id":    hdr.OwnerUserID.String(),
			"slug":             hdr.Slug,
			"name":             hdr.Name,
			"visibility":       hdr.Visibility,
			"join_policy":      hdr.JoinPolicy,
			"member_count":     hdr.MemberCount,
			"state":            hdr.State,
			"policy_version":   hdr.PolicyVersion,
			"topic_keys":       topicsJSON(hdr.TopicKeys),
			"primary_language": hdr.PrimaryLanguage,
			"version":          hdr.Version,
			"created_at":       hdr.CreatedAt.UTC().Format(time.RFC3339),
			"updated_at":       hdr.UpdatedAt.UTC().Format(time.RFC3339),
			"is_member":        out.IsMember,
			"is_owner":         out.IsOwner,
		}
		if hdr.Description != nil {
			body["description"] = *hdr.Description
		}
		if hdr.IconObjectKey != nil {
			body["icon_object_key"] = *hdr.IconObjectKey
		}
		if hdr.BannerObjectKey != nil {
			body["banner_object_key"] = *hdr.BannerObjectKey
		}
		if hdr.MemberLimit != nil {
			body["member_limit"] = *hdr.MemberLimit
		}
		body["permissions"] = out.Permissions.BitString()
		w.Header().Set("ETag", `"`+out.ETag+`"`)
		writeJSON(w, http.StatusOK, body)
	}
}

type patchRequest struct {
	Version         int64     `json:"version"`
	Name            *string   `json:"name"`
	Description     *string   `json:"description"`
	Visibility      *string   `json:"visibility"`
	JoinPolicy      *string   `json:"join_policy"`
	IconObjectKey   *string   `json:"icon_object_key"`
	BannerObjectKey *string   `json:"banner_object_key"`
	Rules           *[]string `json:"rules"`
	AI              *aiJSON   `json:"ai"`
	TopicKeys       *[]string `json:"topic_keys"`
	PrimaryLanguage *string   `json:"primary_language"`
}

// topicsJSON never renders null: clients get [] when a community has no topics.
func topicsJSON(keys []string) []string {
	if keys == nil {
		return []string{}
	}
	return keys
}

// aiJSON is settings.ai on the wire.
type aiJSON struct {
	Enabled            bool     `json:"enabled"`
	DisabledChannelIDs []string `json:"disabled_channel_ids"`
}

func aiToJSON(a ports.AISettings) aiJSON {
	ids := make([]string, len(a.DisabledChannelIDs))
	for i, id := range a.DisabledChannelIDs {
		ids[i] = id.String()
	}
	return aiJSON{Enabled: a.Enabled, DisabledChannelIDs: ids}
}

func aiFromJSON(a *aiJSON) (*ports.AISettings, bool) {
	if a == nil {
		return nil, true
	}
	out := &ports.AISettings{Enabled: a.Enabled}
	for _, s := range a.DisabledChannelIDs {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, false
		}
		out.DisabledChannelIDs = append(out.DisabledChannelIDs, id)
	}
	return out, true
}

func handlePatchCommunity(h *updatecommunity.Handler) http.HandlerFunc {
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
		var req patchRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		expected := req.Version
		if raw := r.Header.Get("If-Match"); raw != "" {
			raw = strings.Trim(raw, `"`)
			if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
				expected = n
			}
		}
		ai, ok := aiFromJSON(req.AI)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_input", "ai.disabled_channel_ids must be UUIDs")
			return
		}
		out, err := h.Handle(r.Context(), updatecommunity.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			ExpectedVersion: expected,
			Name:            req.Name,
			Description:     req.Description,
			Visibility:      req.Visibility,
			JoinPolicy:      req.JoinPolicy,
			IconObjectKey:   req.IconObjectKey,
			BannerObjectKey: req.BannerObjectKey,
			Rules:           req.Rules,
			AI:              ai,
			TopicKeys:       req.TopicKeys,
			PrimaryLanguage: req.PrimaryLanguage,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, headerJSON(out))
	}
}

func handleMyCommunities(h *listmycommunities.Handler) http.HandlerFunc {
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
		rows, err := h.Handle(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			item := map[string]any{
				"id":           row.ID.String(),
				"slug":         row.Slug,
				"name":         row.Name,
				"member_count": row.MemberCount,
				"joined_at":    row.JoinedAt.UTC().Format(time.RFC3339),
			}
			if row.IconObjectKey != nil {
				item["icon_object_key"] = *row.IconObjectKey
			}
			if row.Nickname != nil {
				item["nickname"] = *row.Nickname
			}
			items = append(items, item)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

type uploadURLRequest struct {
	AssetKind   string `json:"asset_kind"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

func handleUploadURL(h *uploadurl.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage not configured")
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
		var req uploadURLRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
			return
		}
		out, err := h.Handle(r.Context(), uploadurl.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			AssetKind: req.AssetKind, ContentType: req.ContentType, Size: req.Size,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"object_key":   out.ObjectKey,
			"upload_url":   out.UploadURL,
			"expires_in":   out.ExpiresIn,
			"max_bytes":    out.MaxBytes,
			"content_type": out.ContentType,
			"method":       out.Method,
		})
	}
}

type versionBody struct {
	Version int64 `json:"version"`
}

func versionFromRequest(r *http.Request, bodyVersion int64) int64 {
	expected := bodyVersion
	if raw := r.Header.Get("If-Match"); raw != "" {
		raw = strings.Trim(raw, `"`)
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
			expected = n
		}
	}
	return expected
}

func handleArchiveCommunity(h *archivecommunity.Handler) http.HandlerFunc {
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
		var req versionBody
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)
		out, err := h.Handle(r.Context(), archivecommunity.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			ExpectedVersion: versionFromRequest(r, req.Version),
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, headerJSON(out))
	}
}

func handleRestoreCommunity(h *restorecommunity.Handler) http.HandlerFunc {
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
		var req versionBody
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)
		out, err := h.Handle(r.Context(), restorecommunity.Input{
			Issuer: p.Issuer, Subject: p.Subject, CommunityID: id,
			ExpectedVersion: versionFromRequest(r, req.Version),
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, headerJSON(out))
	}
}

func handleDeleteCommunity(h *deletecommunity.Handler) http.HandlerFunc {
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
		var req versionBody
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)
		_, err = h.Handle(r.Context(), deletecommunity.Input{
			Issuer: p.Issuer, Subject: p.Subject, AuthTime: p.AuthTime, CommunityID: id,
			ExpectedVersion: versionFromRequest(r, req.Version),
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func headerJSON(h ports.CommunityHeader) map[string]any {
	rules := h.Rules
	if rules == nil {
		rules = []string{}
	}
	body := map[string]any{
		"id":               h.ID.String(),
		"owner_user_id":    h.OwnerUserID.String(),
		"slug":             h.Slug,
		"name":             h.Name,
		"visibility":       h.Visibility,
		"join_policy":      h.JoinPolicy,
		"member_count":     h.MemberCount,
		"state":            h.State,
		"policy_version":   h.PolicyVersion,
		"rules":            rules,
		"rules_version":    h.RulesVersion,
		"ai":               aiToJSON(h.AI),
		"topic_keys":       topicsJSON(h.TopicKeys),
		"primary_language": h.PrimaryLanguage,
		"version":          h.Version,
		"created_at":       h.CreatedAt.UTC().Format(time.RFC3339),
		"updated_at":       h.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if h.Description != nil {
		body["description"] = *h.Description
	}
	if h.IconObjectKey != nil {
		body["icon_object_key"] = *h.IconObjectKey
	}
	if h.BannerObjectKey != nil {
		body["banner_object_key"] = *h.BannerObjectKey
	}
	if h.MemberLimit != nil {
		body["member_limit"] = *h.MemberLimit
	}
	return body
}
