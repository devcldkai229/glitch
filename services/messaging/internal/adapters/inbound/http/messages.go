package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/deletemessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/editmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/getmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/listhistory"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/auth"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

type sendBody struct {
	ClientMessageID string   `json:"client_message_id"`
	Body            string   `json:"body"`
	Format          string   `json:"format"`
	ReplyToID       *string  `json:"reply_to_id"`
	AttachmentIDs   []string `json:"attachment_ids"`
	StickerID       *string  `json:"sticker_id"`
}

type editBody struct {
	Body string `json:"body"`
}

func messageJSON(d ports.MessageDTO) map[string]any {
	out := map[string]any{
		"id": d.ID.String(), "channel_id": d.ChannelID.String(), "seq": d.Seq,
		"kind": d.Kind, "body": d.Body, "format": d.Format,
		"attachments": attachmentJSON(d.Attachments), "reactions": reactionJSON(d.Reactions),
		"edited_at": formatTimePtr(d.EditedAt), "deleted": d.Deleted, "pinned": d.Pinned,
		"moderation_state": d.ModerationState, "redacted": d.Redacted,
		"created_at": d.CreatedAt.UTC().Format(time.RFC3339Nano), "version": d.Version,
	}
	if d.AuthorID != nil {
		out["author_id"] = d.AuthorID.String()
	} else {
		out["author_id"] = nil
	}
	if d.ReplyTo != nil {
		rp := map[string]any{"id": d.ReplyTo.ID.String(), "seq": d.ReplyTo.Seq, "snippet": d.ReplyTo.Snippet}
		if d.ReplyTo.AuthorID != nil {
			rp["author_id"] = d.ReplyTo.AuthorID.String()
		} else {
			rp["author_id"] = nil
		}
		out["reply_to"] = rp
	} else {
		out["reply_to"] = nil
	}
	if d.Sticker != nil {
		out["sticker"] = map[string]any{
			"id": d.Sticker.ID.String(), "pack_id": d.Sticker.PackID.String(), "pack_name": d.Sticker.PackName,
			"name": d.Sticker.Name, "name_vi": d.Sticker.NameVi, "emoji": d.Sticker.Emoji,
			"animated": d.Sticker.Animated, "width": d.Sticker.Width, "height": d.Sticker.Height,
		}
	} else {
		out["sticker"] = nil
	}
	if d.Thread != nil {
		out["thread"] = map[string]any{
			"id": d.Thread.ID.String(), "reply_count": d.Thread.ReplyCount, "last_reply_seq": d.Thread.LastReplySeq,
		}
	} else {
		out["thread"] = nil
	}
	return out
}

func attachmentJSON(as []ports.AttachmentDTO) []map[string]any {
	out := make([]map[string]any, 0, len(as))
	for _, a := range as {
		out = append(out, map[string]any{
			"id": a.ID.String(), "position": a.Position, "filename": a.Filename, "content_type": a.ContentType,
			"size": a.SizeBytes, "width": a.WidthPx, "height": a.HeightPx, "scan_state": a.ScanState,
		})
	}
	return out
}

func reactionJSON(rs []ports.ReactionSummary) []map[string]any {
	out := make([]map[string]any, 0, len(rs))
	for _, r := range rs {
		out = append(out, map[string]any{"emoji": r.Emoji, "count": r.Count, "me": r.Me})
	}
	return out
}

func formatTimePtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func handleSendMessage(h *sendmessage.Handler) http.HandlerFunc {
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
		cid, err := uuid.Parse(r.PathValue("cid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel id must be a UUID")
			return
		}
		in, ok := decodeSendInput(w, r)
		if !ok {
			return
		}
		in.Issuer, in.Subject, in.ChannelID = p.Issuer, p.Subject, cid
		writeSendResult(w, h, r, in)
	}
}

// decodeSendInput parses the shared body of #1 and #16 (target ids come from the path).
func decodeSendInput(w http.ResponseWriter, r *http.Request) (sendmessage.Input, bool) {
	var body sendBody
	if !decodeJSON(w, r, &body) {
		return sendmessage.Input{}, false
	}
	clientID, err := uuid.Parse(body.ClientMessageID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "client_message_id must be a UUID")
		return sendmessage.Input{}, false
	}
	var replyTo *uuid.UUID
	if body.ReplyToID != nil && *body.ReplyToID != "" {
		id, err := uuid.Parse(*body.ReplyToID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "reply_to_id must be a UUID")
			return sendmessage.Input{}, false
		}
		replyTo = &id
	}
	var attachments []uuid.UUID
	for _, s := range body.AttachmentIDs {
		id, err := uuid.Parse(s)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "attachment_ids must be UUIDs")
			return sendmessage.Input{}, false
		}
		attachments = append(attachments, id)
	}
	var sticker *uuid.UUID
	if body.StickerID != nil && *body.StickerID != "" {
		id, err := uuid.Parse(*body.StickerID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "sticker_id must be a UUID")
			return sendmessage.Input{}, false
		}
		sticker = &id
	}
	return sendmessage.Input{
		ClientMessageID: clientID, Body: body.Body, Format: body.Format,
		ReplyToID: replyTo, AttachmentIDs: attachments, StickerID: sticker,
	}, true
}

// writeSendResult runs the send and answers 201 (created) or 200 (idempotent replay).
func writeSendResult(w http.ResponseWriter, h *sendmessage.Handler, r *http.Request, in sendmessage.Input) {
	out, err := h.Handle(r.Context(), in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	status := http.StatusCreated
	if out.Replayed {
		status = http.StatusOK
	}
	writeJSON(w, status, messageJSON(out.DTO))
}

func handleListMessages(h *listhistory.Handler) http.HandlerFunc {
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
		cid, err := uuid.Parse(r.PathValue("cid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel id must be a UUID")
			return
		}
		q := r.URL.Query()
		before, after, around := q.Get("before_seq"), q.Get("after_seq"), q.Get("around_seq")
		set := 0
		for _, v := range []string{before, after, around} {
			if v != "" {
				set++
			}
		}
		if set > 1 {
			writeError(w, http.StatusBadRequest, "invalid_input", "specify at most one of before_seq, after_seq, around_seq")
			return
		}
		limit, _ := strconv.Atoi(q.Get("limit"))
		var dir listhistory.Direction
		var cursor int64
		switch {
		case before != "":
			dir = listhistory.Before
			cursor, err = strconv.ParseInt(before, 10, 64)
		case after != "":
			dir = listhistory.After
			cursor, err = strconv.ParseInt(after, 10, 64)
		case around != "":
			dir = listhistory.Around
			cursor, err = strconv.ParseInt(around, 10, 64)
		default:
			// Default: newest page via before_seq = MaxInt64
			dir = listhistory.Before
			cursor = 1<<63 - 1
		}
		if err != nil || cursor < 0 {
			writeError(w, http.StatusBadRequest, "invalid_input", "seq must be a non-negative integer")
			return
		}
		page, err := h.Handle(r.Context(), listhistory.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: cid,
			Cursor: cursor, Limit: limit, Dir: dir,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(page.Items))
		for _, it := range page.Items {
			items = append(items, messageJSON(it))
		}
		out := map[string]any{"items": items, "reset": page.Reset}
		if dir == listhistory.Around {
			out["has_more_before"], out["has_more_after"] = page.HasMoreBefore, page.HasMoreAfter
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func handleGetMessage(h *getmessage.Handler) http.HandlerFunc {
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
		cid, err := uuid.Parse(r.PathValue("cid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel id must be a UUID")
			return
		}
		mid, err := uuid.Parse(r.PathValue("mid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "message id must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), getmessage.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: cid, MessageID: mid,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, messageJSON(out))
	}
}

func handleEditMessage(h *editmessage.Handler) http.HandlerFunc {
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
		cid, err := uuid.Parse(r.PathValue("cid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel id must be a UUID")
			return
		}
		mid, err := uuid.Parse(r.PathValue("mid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "message id must be a UUID")
			return
		}
		match := strings.TrimSpace(r.Header.Get("If-Match"))
		match = strings.Trim(match, `"`)
		ver, err := strconv.ParseInt(match, 10, 64)
		if err != nil || ver < 1 {
			writeError(w, http.StatusBadRequest, "invalid_input", "If-Match version required")
			return
		}
		var body editBody
		if !decodeJSON(w, r, &body) {
			return
		}
		out, err := h.Handle(r.Context(), editmessage.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: cid, MessageID: mid,
			Body: body.Body, ExpectedVersion: ver,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, messageJSON(out))
	}
}

func handleDeleteMessage(h *deletemessage.Handler) http.HandlerFunc {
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
		cid, err := uuid.Parse(r.PathValue("cid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel id must be a UUID")
			return
		}
		mid, err := uuid.Parse(r.PathValue("mid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "message id must be a UUID")
			return
		}
		out, err := h.Handle(r.Context(), deletemessage.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: cid, MessageID: mid,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, messageJSON(out))
	}
}
