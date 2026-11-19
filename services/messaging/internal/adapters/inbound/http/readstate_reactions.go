package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/readstate"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
	"github.com/google/uuid"
)

// maxBody bounds every JSON request body (largest legit body: send ≈ 4k chars).
const maxBody = 1 << 20

// decodeJSON bounds and decodes the body; it writes 400 and returns false on failure.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "invalid JSON body")
		return false
	}
	return true
}

// pathUUIDs parses the named path values; it writes 400 and returns false on failure.
func pathUUIDs(w http.ResponseWriter, r *http.Request, names ...string) ([]uuid.UUID, bool) {
	out := make([]uuid.UUID, len(names))
	for i, n := range names {
		id, err := uuid.Parse(r.PathValue(n))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", n+" must be a UUID")
			return nil, false
		}
		out[i] = id
	}
	return out, true
}

func principal(w http.ResponseWriter, r *http.Request) (auth.Principal, bool) {
	p, ok := auth.PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "missing principal")
	}
	return p, ok
}

type readBody struct {
	Seq int64 `json:"seq"`
}

// PUT /v1/channels/{cid}/read → 204 (moved or not: the client only needs "accepted").
func handleMarkRead(h *readstate.Advance) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "cid")
		if !ok {
			return
		}
		var body readBody
		if !decodeJSON(w, r, &body) {
			return
		}
		if _, err := h.Handle(r.Context(), readstate.AdvanceInput{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0], Seq: body.Seq,
		}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type readStatesBody struct {
	ChannelIDs []string `json:"channel_ids"`
}

// POST /v1/read-states/query → {items:[…]} for visible channels, input order.
func handleQueryReadStates(h *readstate.Query) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body readStatesBody
		if !decodeJSON(w, r, &body) {
			return
		}
		ids := make([]uuid.UUID, len(body.ChannelIDs))
		for i, s := range body.ChannelIDs {
			id, err := uuid.Parse(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "channel_ids must be UUIDs")
				return
			}
			ids[i] = id
		}
		items, err := h.Handle(r.Context(), readstate.QueryInput{Issuer: p.Issuer, Subject: p.Subject, ChannelIDs: ids})
		if err != nil {
			writeAppError(w, err)
			return
		}
		out := make([]map[string]any, len(items))
		for i, it := range items {
			var last any
			if it.LastActivityAt != nil {
				last = it.LastActivityAt.UTC().Format(time.RFC3339Nano)
			}
			out[i] = map[string]any{
				"channel_id": it.ChannelID.String(), "last_seq": it.LastSeq, "last_read_seq": it.LastReadSeq,
				"unread": it.Unread, "last_activity_at": last,
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": out})
	}
}

// PUT|DELETE /v1/channels/{cid}/messages/{mid}/reactions/{key}/@me → 204 (idempotent).
func handleReaction(h *reaction.Handler, add bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "cid", "mid")
		if !ok {
			return
		}
		in := reaction.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0], MessageID: ids[1], Key: r.PathValue("key"),
		}
		var err error
		if add {
			_, err = h.Add(r.Context(), in)
		} else {
			_, err = h.Remove(r.Context(), in)
		}
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /v1/channels/{cid}/messages/{mid}/reactions/{key}?cursor=&limit= (#11)
func handleListReactors(h *reaction.Reactors) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "cid", "mid")
		if !ok {
			return
		}
		limit := 0
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be a non-negative integer")
				return
			}
			limit = n
		}
		page, err := h.Handle(r.Context(), reaction.ReactorsInput{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0], MessageID: ids[1],
			Key: r.PathValue("key"), Cursor: r.URL.Query().Get("cursor"), Limit: limit,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		users := make([]string, len(page.UserIDs))
		for i, id := range page.UserIDs {
			users[i] = id.String()
		}
		var next any
		if page.NextCursor != "" {
			next = page.NextCursor
		}
		writeJSON(w, http.StatusOK, map[string]any{"emoji": page.Key, "user_ids": users, "next_cursor": next})
	}
}
