package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/directmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/typing"
	"github.com/google/uuid"
)

type dmLastJSON struct {
	ID       string  `json:"id"`
	AuthorID *string `json:"author_id,omitempty"`
	Body     string  `json:"body,omitempty"`
	Sticker  string  `json:"sticker_name,omitempty"`
	HasFiles bool    `json:"has_files,omitempty"`
	Deleted  bool    `json:"deleted,omitempty"`
	At       string  `json:"at"`
}

type dmJSON struct {
	ID          string      `json:"id"`
	PeerUserID  string      `json:"peer_user_id"`
	LastSeq     int64       `json:"last_seq"`
	LastReadSeq int64       `json:"last_read_seq"`
	Unread      int64       `json:"unread"`
	MutedUntil  *string     `json:"muted_until,omitempty"`
	LastMessage *dmLastJSON `json:"last_message,omitempty"`
	CreatedAt   string      `json:"created_at"`
	// CanSend: OK | BLOCKING | DM_CLOSED | UNAVAILABLE (open and get only).
	CanSend string `json:"can_send,omitempty"`
	Created bool   `json:"created,omitempty"`
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func toDMJSON(v directmessage.View) dmJSON {
	out := dmJSON{
		ID: v.ID.String(), PeerUserID: v.PeerUserID.String(), LastSeq: v.LastSeq, LastReadSeq: v.LastReadSeq,
		Unread: max(0, v.LastSeq-v.LastReadSeq), CreatedAt: ts(v.CreatedAt), CanSend: v.CanSend, Created: v.Created,
	}
	if v.MutedUntil != nil && v.MutedUntil.After(time.Now()) {
		s := ts(*v.MutedUntil)
		out.MutedUntil = &s
	}
	if v.LastMessageID != nil && v.LastMessageAt != nil {
		last := &dmLastJSON{
			ID: v.LastMessageID.String(), Body: v.LastBody, Sticker: v.LastSticker,
			HasFiles: v.LastHasFiles, Deleted: v.LastIsDeleted, At: ts(*v.LastMessageAt),
		}
		if v.LastAuthorID != nil {
			s := v.LastAuthorID.String()
			last.AuthorID = &s
		}
		out.LastMessage = last
	}
	return out
}

func dmUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
}

// POST /v1/dms {user_id} → the conversation (created when allowed)
func handleOpenDM(h *directmessage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			dmUnavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var req struct {
			UserID string `json:"user_id"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		peer, err := uuid.Parse(req.UserID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "user_id must be a UUID")
			return
		}
		v, err := h.Open(r.Context(), p.Issuer, p.Subject, peer)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toDMJSON(v))
	}
}

// GET /v1/dms?cursor&limit → {items, next_cursor}
func handleListDMs(h *directmessage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			dmUnavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		limit := 0
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "limit must be an integer")
				return
			}
			limit = n
		}
		page, err := h.Inbox(r.Context(), p.Issuer, p.Subject, r.URL.Query().Get("cursor"), limit)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]dmJSON, len(page.Items))
		for i, v := range page.Items {
			items[i] = toDMJSON(v)
		}
		body := map[string]any{"items": items}
		if page.NextCursor != "" {
			body["next_cursor"] = page.NextCursor
		}
		writeJSON(w, http.StatusOK, body)
	}
}

// GET /v1/dms/unread → {conversations}
func handleDMUnread(h *directmessage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			dmUnavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		n, err := h.Unread(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"conversations": n})
	}
}

// GET /v1/dms/{did}
func handleGetDM(h *directmessage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			dmUnavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "did")
		if !ok {
			return
		}
		v, err := h.Get(r.Context(), p.Issuer, p.Subject, ids[0])
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toDMJSON(v))
	}
}

// POST /v1/channels/{cid}/typing → 204 (DM only; best effort)
func handleTyping(h *typing.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			dmUnavailable(w)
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
		if err := h.Handle(r.Context(), p.Issuer, p.Subject, ids[0]); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// DELETE /v1/dms/{did} → 204 (closes the DM for the caller only)
func handleHideDM(h *directmessage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			dmUnavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "did")
		if !ok {
			return
		}
		if err := h.Hide(r.Context(), p.Issuer, p.Subject, ids[0]); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
