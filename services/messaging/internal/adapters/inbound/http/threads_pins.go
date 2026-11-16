package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/pin"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/revisions"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/thread"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

func unavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
}

func threadJSON(t ports.Thread) map[string]any {
	return map[string]any{
		"id": t.ID.String(), "channel_id": t.ChannelID.String(), "root_message_id": t.RootMessageID.String(),
		"created_by": t.CreatedBy.String(), "name": t.Name, "state": t.State,
		"reply_count": t.ReplyCount, "last_reply_seq": t.LastReplySeq,
		"archived_at": formatTimePtr(t.ArchivedAt), "locked_at": formatTimePtr(t.LockedAt),
		"created_at": t.CreatedAt.UTC().Format(time.RFC3339Nano), "updated_at": t.UpdatedAt.UTC().Format(time.RFC3339Nano),
		"version": t.Version,
	}
}

func messagesJSON(ds []ports.MessageDTO) []map[string]any {
	out := make([]map[string]any, 0, len(ds))
	for _, d := range ds {
		out = append(out, messageJSON(d))
	}
	return out
}

// ifMatch parses a positive If-Match version ("3" or "\"3\"").
func ifMatch(w http.ResponseWriter, r *http.Request) (int64, bool) {
	v, err := strconv.ParseInt(strings.Trim(strings.TrimSpace(r.Header.Get("If-Match")), `"`), 10, 64)
	if err != nil || v < 1 {
		writeError(w, http.StatusBadRequest, "invalid_input", "If-Match version required")
		return 0, false
	}
	return v, true
}

func queryInt(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		writeError(w, http.StatusBadRequest, "invalid_input", name+" must be a non-negative integer")
		return 0, false
	}
	return v, true
}

// GET /v1/channels/{cid}/messages/{mid}/revisions?before=&limit= (#8)
func handleListRevisions(h *revisions.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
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
		before, ok := queryInt(w, r, "before")
		if !ok {
			return
		}
		limit, ok := queryInt(w, r, "limit")
		if !ok {
			return
		}
		if before > 1<<31-1 {
			writeError(w, http.StatusBadRequest, "invalid_input", "before out of range")
			return
		}
		page, err := h.Handle(r.Context(), revisions.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0], MessageID: ids[1],
			Before: int32(before), Limit: int(limit),
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(page.Items))
		for _, v := range page.Items {
			item := map[string]any{
				"revision": v.Revision, "previous_body": v.PreviousBody, "new_body": v.NewBody,
				"edited_at": v.EditedAt.UTC().Format(time.RFC3339Nano), "editor_id": nil,
			}
			if v.EditorUserID != nil {
				item["editor_id"] = v.EditorUserID.String()
			}
			items = append(items, item)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_before": page.NextBefore})
	}
}

type createThreadBody struct {
	Name *string `json:"name"`
}

// POST /v1/channels/{cid}/messages/{mid}/thread (#13): 201 created, 200 existing.
func handleCreateThread(h *thread.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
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
		var body createThreadBody
		if r.ContentLength != 0 && !decodeJSON(w, r, &body) {
			return
		}
		t, created, err := h.Create(r.Context(), thread.CreateInput{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0], RootMessageID: ids[1], Name: body.Name,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		writeJSON(w, status, threadJSON(t))
	}
}

// GET /v1/channels/{cid}/threads?state=OPEN&cursor=&limit= (#14)
func handleListThreads(h *thread.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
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
		limit, ok := queryInt(w, r, "limit")
		if !ok {
			return
		}
		q := r.URL.Query()
		page, err := h.List(r.Context(), thread.ListInput{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0],
			State: q.Get("state"), Cursor: q.Get("cursor"), Limit: int(limit),
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(page.Items))
		for _, t := range page.Items {
			items = append(items, threadJSON(t))
		}
		var next any
		if page.NextCursor != "" {
			next = page.NextCursor
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
	}
}

// GET /v1/threads/{tid}/messages?after_seq=&limit= (#15)
func handleThreadReplies(h *thread.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "tid")
		if !ok {
			return
		}
		after, ok := queryInt(w, r, "after_seq")
		if !ok {
			return
		}
		limit, ok := queryInt(w, r, "limit")
		if !ok {
			return
		}
		page, err := h.Replies(r.Context(), thread.RepliesInput{
			Issuer: p.Issuer, Subject: p.Subject, ThreadID: ids[0], AfterSeq: after, Limit: int(limit),
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"thread": threadJSON(page.Thread), "items": messagesJSON(page.Items), "has_more": page.HasMore,
		})
	}
}

// POST /v1/threads/{tid}/messages (#16): same body and idempotency as #1.
func handleThreadReply(h *sendmessage.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "tid")
		if !ok {
			return
		}
		in, ok := decodeSendInput(w, r)
		if !ok {
			return
		}
		tid := ids[0]
		in.Issuer, in.Subject, in.ThreadID = p.Issuer, p.Subject, &tid
		writeSendResult(w, h, r, in)
	}
}

type updateThreadBody struct {
	Name  *string `json:"name"`
	State *string `json:"state"`
}

// PATCH /v1/threads/{tid} + If-Match (#17)
func handleUpdateThread(h *thread.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "tid")
		if !ok {
			return
		}
		ver, ok := ifMatch(w, r)
		if !ok {
			return
		}
		var body updateThreadBody
		if !decodeJSON(w, r, &body) {
			return
		}
		t, err := h.Update(r.Context(), thread.UpdateInput{
			Issuer: p.Issuer, Subject: p.Subject, ThreadID: ids[0], ExpectedVersion: ver,
			Name: body.Name, State: body.State,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, threadJSON(t))
	}
}

// PUT|DELETE /v1/channels/{cid}/pins/{mid} (#18/#19) → 204, idempotent.
func handlePin(h *pin.Handler, add bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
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
		in := pin.Input{Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0], MessageID: ids[1]}
		var err error
		if add {
			_, err = h.Pin(r.Context(), in)
		} else {
			err = h.Unpin(r.Context(), in)
		}
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /v1/channels/{cid}/pins (#20)
func handleListPins(h *pin.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			unavailable(w)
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
		items, err := h.List(r.Context(), pin.ListInput{Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0]})
		if err != nil {
			writeAppError(w, err)
			return
		}
		out := make([]map[string]any, 0, len(items))
		for _, it := range items {
			out = append(out, map[string]any{
				"message": messageJSON(it.Message), "pinned_at": it.PinnedAt.UTC().Format(time.RFC3339Nano),
				"pinned_by": it.PinnedBy.String(),
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": out})
	}
}
