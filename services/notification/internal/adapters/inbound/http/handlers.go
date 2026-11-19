package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/application/inbox"
	"github.com/devcldkai229/glitch/services/notification/internal/application/prefs"
	"github.com/devcldkai229/glitch/services/notification/internal/auth"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/google/uuid"
)

func who(r *http.Request) inbox.Who {
	p, _ := auth.PrincipalFrom(r.Context())
	return inbox.Who{Issuer: p.Issuer, Subject: p.Subject}
}

type itemDTO struct {
	ID          string  `json:"id"`
	Type        string  `json:"type"`
	CommunityID *string `json:"community_id"`
	ChannelID   *string `json:"channel_id"`
	ActorUserID *string `json:"actor_user_id"`
	ObjectType  *string `json:"object_type"`
	ObjectID    *string `json:"object_id"`
	ObjectSeq   *int64  `json:"object_seq"`
	ThreadID    *string `json:"thread_id"`
	Title       *string `json:"title"`
	BodyPreview *string `json:"body_preview"`
	Read        bool    `json:"read"`
	ReadAt      *string `json:"read_at"`
	CreatedAt   string  `json:"created_at"`
}

func idStr(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

func timeStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

func toDTO(it ports.Item) itemDTO {
	return itemDTO{
		ID: it.ID.String(), Type: string(it.Type), CommunityID: idStr(it.CommunityID), ChannelID: idStr(it.ChannelID),
		ActorUserID: idStr(it.ActorID), ObjectType: it.ObjectType, ObjectID: idStr(it.ObjectID), ObjectSeq: it.ObjectSeq,
		ThreadID: idStr(it.ThreadID), Title: it.Title, BodyPreview: it.BodyPreview,
		Read: it.ReadAt != nil, ReadAt: timeStr(it.ReadAt), CreatedAt: it.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// GET /v1/notifications?filter=all|unread&cursor=&limit= (#1)
func handleList(h *inbox.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		filter := q.Get("filter")
		if filter != "" && filter != "all" && filter != "unread" {
			writeError(w, http.StatusBadRequest, "invalid_input", "filter must be all or unread")
			return
		}
		cur, ok := decodeCursor(q.Get("cursor"))
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_input", "invalid cursor")
			return
		}
		limit := 0
		if raw := q.Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
				return
			}
			limit = n
		}
		page, err := h.List(r.Context(), inbox.ListInput{Who: who(r), UnreadOnly: filter == "unread", After: cur, Limit: limit})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]itemDTO, len(page.Items))
		for i, it := range page.Items {
			items[i] = toDTO(it)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": encodeCursor(page.Next)})
	}
}

// GET /v1/notifications/unread-count (#2)
func handleUnreadCount(h *inbox.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n, err := h.UnreadCount(r.Context(), who(r))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"count": min(n, inbox.UnreadCountCap-1),
			"capped": n >= inbox.UnreadCountCap})
	}
}

// POST /v1/notifications/badges {community_ids?} (#3)
func handleBadges(h *inbox.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			CommunityIDs []string `json:"community_ids"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		ids := make([]uuid.UUID, 0, len(req.CommunityIDs))
		for _, raw := range req.CommunityIDs {
			id, err := uuid.Parse(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "community_ids must be UUIDs")
				return
			}
			ids = append(ids, id)
		}
		badges, err := h.Badges(r.Context(), who(r), ids)
		if err != nil {
			writeAppError(w, err)
			return
		}
		type channelBadge struct {
			ChannelID *string `json:"channel_id"`
			Count     int     `json:"count"`
		}
		type communityBadge struct {
			CommunityID *string        `json:"community_id"`
			Count       int            `json:"count"`
			Channels    []channelBadge `json:"channels"`
		}
		byCommunity := map[string]*communityBadge{}
		var order []string
		for _, b := range badges {
			key := ""
			if b.CommunityID != nil {
				key = b.CommunityID.String()
			}
			cb := byCommunity[key]
			if cb == nil {
				cb = &communityBadge{CommunityID: idStr(b.CommunityID), Channels: []channelBadge{}}
				byCommunity[key] = cb
				order = append(order, key)
			}
			cb.Count += b.Count
			cb.Channels = append(cb.Channels, channelBadge{ChannelID: idStr(b.ChannelID), Count: b.Count})
		}
		out := make([]communityBadge, 0, len(order))
		for _, k := range order {
			out = append(out, *byCommunity[k])
		}
		writeJSON(w, http.StatusOK, map[string]any{"communities": out})
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "notification not found")
		return uuid.Nil, false
	}
	return id, true
}

// POST /v1/notifications/{id}/read (#4)
func handleMarkRead(h *inbox.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		it, err := h.MarkRead(r.Context(), who(r), id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toDTO(it))
	}
}

// POST /v1/notifications/read {before?, community_id?, channel_id?} (#5)
func handleMarkReadMany(h *inbox.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Before      *time.Time `json:"before"`
			CommunityID string     `json:"community_id"`
			ChannelID   string     `json:"channel_id"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		cid, ok1 := optUUID(req.CommunityID)
		chid, ok2 := optUUID(req.ChannelID)
		if !ok1 || !ok2 {
			writeError(w, http.StatusBadRequest, "invalid_input", "ids must be UUIDs")
			return
		}
		n, err := h.MarkReadMany(r.Context(), who(r), ports.ReadFilter{Before: req.Before, CommunityID: cid, ChannelID: chid})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"marked": n})
	}
}

// DELETE /v1/notifications/{id} (#6)
func handleHide(h *inbox.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		if err := h.Hide(r.Context(), who(r), id); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /v1/notifications/{id}/target (#7)
func handleTarget(h *inbox.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		t, err := h.Target(r.Context(), who(r), id)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"community_id": idStr(t.CommunityID), "channel_id": idStr(t.ChannelID),
			"message_id": idStr(t.MessageID), "seq": t.Seq, "thread_id": idStr(t.ThreadID),
		})
	}
}

type prefDTO struct {
	Scope        string          `json:"scope"`
	CommunityID  *string         `json:"community_id"`
	ChannelID    *string         `json:"channel_id"`
	MuteUntil    *string         `json:"mute_until"`
	MentionsOnly bool            `json:"mentions_only"`
	DeliverInApp bool            `json:"deliver_in_app"`
	DeliverEmail bool            `json:"deliver_email"`
	QuietHours   json.RawMessage `json:"quiet_hours"`
	DigestMode   string          `json:"digest_mode"`
	Version      int64           `json:"version"`
	UpdatedAt    string          `json:"updated_at"`
}

func toPrefDTO(p preference.Preference) prefDTO {
	q := p.QuietHours
	if len(q) == 0 {
		q = json.RawMessage("null")
	}
	return prefDTO{Scope: string(p.ScopeType), CommunityID: idStr(p.CommunityID), ChannelID: idStr(p.ChannelID),
		MuteUntil: timeStr(p.MuteUntil), MentionsOnly: p.MentionsOnly, DeliverInApp: p.DeliverInApp,
		DeliverEmail: p.DeliverEmail, QuietHours: q, DigestMode: string(p.DigestMode), Version: p.Version,
		UpdatedAt: p.UpdatedAt.UTC().Format(time.RFC3339Nano)}
}

// GET /v1/notification-preferences?community_id= (#8)
func handlePrefsList(h *prefs.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cid, ok := optUUID(r.URL.Query().Get("community_id"))
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_input", "community_id must be a UUID")
			return
		}
		list, err := h.List(r.Context(), who(r), cid)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]prefDTO, len(list))
		for i, p := range list {
			items[i] = toPrefDTO(p)
		}
		// Defaults for the client when no GLOBAL row exists (no row per user, §4.2).
		writeJSON(w, http.StatusOK, map[string]any{"items": items,
			"defaults": map[string]any{"deliver_in_app": true, "deliver_email": false, "mentions_only": false, "digest_mode": "OFF"}})
	}
}

func parseScope(raw string) (preference.ScopeType, bool) {
	s := preference.ScopeType(strings.ToUpper(raw))
	return s, s.Valid()
}

func ifMatch(r *http.Request) (*int64, bool) {
	raw := strings.Trim(strings.TrimPrefix(r.Header.Get("If-Match"), "W/"), `"`)
	if raw == "" {
		return nil, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 1 {
		return nil, false
	}
	return &v, true
}

// PUT /v1/notification-preferences/{scope} (#9), If-Match: "<version>" to update.
func handlePrefsPut(h *prefs.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := parseScope(r.PathValue("scope"))
		if !ok {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown scope")
			return
		}
		expected, ok := ifMatch(r)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_input", "If-Match must be a version")
			return
		}
		req := struct {
			CommunityID  string          `json:"community_id"`
			ChannelID    string          `json:"channel_id"`
			MuteUntil    *time.Time      `json:"mute_until"`
			MentionsOnly bool            `json:"mentions_only"`
			DeliverInApp *bool           `json:"deliver_in_app"`
			DeliverEmail bool            `json:"deliver_email"`
			QuietHours   json.RawMessage `json:"quiet_hours"`
			DigestMode   string          `json:"digest_mode"`
		}{}
		if !decodeJSON(w, r, &req) {
			return
		}
		cid, ok1 := optUUID(req.CommunityID)
		chid, ok2 := optUUID(req.ChannelID)
		if !ok1 || !ok2 {
			writeError(w, http.StatusBadRequest, "invalid_input", "ids must be UUIDs")
			return
		}
		inApp := true
		if req.DeliverInApp != nil {
			inApp = *req.DeliverInApp
		}
		p, err := h.Put(r.Context(), prefs.PutInput{Who: who(r), Scope: scope, CommunityID: cid, ChannelID: chid,
			MuteUntil: req.MuteUntil, MentionsOnly: req.MentionsOnly, DeliverInApp: inApp, DeliverEmail: req.DeliverEmail,
			QuietHours: req.QuietHours, DigestMode: preference.DigestMode(strings.ToUpper(req.DigestMode)),
			ExpectedVersion: expected})
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("ETag", `"`+strconv.FormatInt(p.Version, 10)+`"`)
		writeJSON(w, http.StatusOK, toPrefDTO(p))
	}
}

// DELETE /v1/notification-preferences/{scope}?community_id=&channel_id= (#10)
func handlePrefsDelete(h *prefs.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := parseScope(r.PathValue("scope"))
		if !ok {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "unknown scope")
			return
		}
		cid, ok1 := optUUID(r.URL.Query().Get("community_id"))
		chid, ok2 := optUUID(r.URL.Query().Get("channel_id"))
		if !ok1 || !ok2 {
			writeError(w, http.StatusBadRequest, "invalid_input", "ids must be UUIDs")
			return
		}
		if err := h.Delete(r.Context(), who(r), scope, cid, chid); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
