package httpapi

import (
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/batchget"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/channelactivity"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/contentdeletion"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/messagerange"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/retention"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/google/uuid"
)

// Internal routes (plan §3.7) sit behind RequireInternalKey and are never
// routed by Traefik. They act for a trusted service, not for a user.

func parseUUIDList(w http.ResponseWriter, raw []string, field string) ([]uuid.UUID, bool) {
	ids := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		id, err := uuid.Parse(s)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", field+" must be UUIDs")
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

// POST /internal/v1/channels/last-seq {channel_ids:[≤500]} (#26)
func handleLastSeqs(h *channelactivity.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body struct {
			ChannelIDs []string `json:"channel_ids"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		ids, ok := parseUUIDList(w, body.ChannelIDs, "channel_ids")
		if !ok {
			return
		}
		rows, err := h.Handle(r.Context(), ids)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(rows))
		for _, a := range rows {
			items = append(items, map[string]any{
				"channel_id": a.ChannelID.String(), "last_seq": a.LastSeq,
				"last_activity_at": formatTimePtr(a.LastActivityAt),
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// POST /internal/v1/users/{uid}/read-states {channel_ids:[≤500]} (#32)
func handleUserReadStates(h *channelactivity.ReadStates) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		uid, err := uuid.Parse(r.PathValue("uid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "uid must be a uuid")
			return
		}
		var body struct {
			ChannelIDs []string `json:"channel_ids"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		ids, ok := parseUUIDList(w, body.ChannelIDs, "channel_ids")
		if !ok {
			return
		}
		rows, err := h.Handle(r.Context(), uid, ids)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(rows))
		for _, s := range rows {
			items = append(items, map[string]any{
				"channel_id": s.ChannelID.String(), "last_seq": s.LastSeq, "last_read_seq": s.LastReadSeq,
				"last_activity_at": formatTimePtr(s.LastActivityAt),
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// POST /internal/v1/messages/batch-get {ids:[≤100]} (#27)
func handleBatchGet(h *batchget.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body struct {
			IDs []string `json:"ids"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		ids, ok := parseUUIDList(w, body.IDs, "ids")
		if !ok {
			return
		}
		dtos, err := h.Handle(r.Context(), ids)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(dtos))
		for _, d := range dtos {
			items = append(items, messageJSON(d))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// POST /internal/v1/messages/range {channel_id, after_seq, before_seq?, limit?<=500, with_reactions?}
// Raw projection rows for Search: deleted rows carry no body; moderation_state
// is returned so the caller can skip non-VISIBLE content.
func handleRange(h *messagerange.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		var body struct {
			ChannelID string `json:"channel_id"`
			AfterSeq  int64  `json:"after_seq"`
			BeforeSeq *int64 `json:"before_seq"`
			Limit     int    `json:"limit"`
			Reactions bool   `json:"with_reactions"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		cid, err := uuid.Parse(body.ChannelID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel_id must be a UUID")
			return
		}
		page, err := h.Handle(r.Context(), messagerange.Input{ChannelID: cid, AfterSeq: body.AfterSeq, BeforeSeq: body.BeforeSeq, Limit: body.Limit, WithReactions: body.Reactions})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(page.Items))
		for _, m := range page.Items {
			row := rangeJSON(m)
			if body.Reactions {
				row["reactions"] = page.Reactions[m.ID]
			}
			items = append(items, row)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_after_seq": page.NextAfterSeq})
	}
}

func rangeJSON(m message.Message) map[string]any {
	deleted := m.Status != message.StatusActive
	var body *string
	if !deleted {
		body = m.BodyText
	}
	out := map[string]any{
		"id": m.ID.String(), "community_id": m.CommunityID.String(), "channel_id": m.ChannelID.String(),
		"seq": m.ChannelSeq, "kind": string(m.Kind), "body": body, "deleted": deleted,
		"content_revision": m.ContentRevision, "moderation_state": string(m.ModerationState),
		"has_attachment": m.AttachmentsCount > 0, "created_at": m.CreatedAt.UTC().Format(time.RFC3339Nano),
		"pinned":    m.PinnedAt != nil,
		"author_id": nil, "thread_root_id": nil, "reply_to_id": nil,
	}
	if m.ReplyToMessageID != nil {
		out["reply_to_id"] = m.ReplyToMessageID.String()
	}
	if m.AuthorUserID != nil {
		out["author_id"] = m.AuthorUserID.String()
	}
	if m.ThreadRootMessageID != nil {
		out["thread_root_id"] = m.ThreadRootMessageID.String()
	}
	return out
}

// POST /internal/v1/users/{uid}/content-deletion {cursor?, limit?} (#28)
func handleContentDeletion(h *contentdeletion.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		uid, err := uuid.Parse(r.PathValue("uid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "user id must be a UUID")
			return
		}
		var body struct {
			Cursor string `json:"cursor"`
			Limit  int    `json:"limit"`
		}
		if r.ContentLength != 0 && !decodeJSON(w, r, &body) {
			return
		}
		res, err := h.Handle(r.Context(), contentdeletion.Input{UserID: uid, Cursor: body.Cursor, Limit: body.Limit})
		if err != nil {
			writeAppError(w, err)
			return
		}
		var next any
		if res.NextCursor != "" {
			next = res.NextCursor
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"tombstoned": res.Tombstoned, "done": res.Done, "next_cursor": next,
		})
	}
}

// POST /internal/v1/channels/{cid}/retention-jobs {community_id, cutoff_at} (M3) → 202
func handleEnqueueRetention(h *retention.Enqueue) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		cid, err := uuid.Parse(r.PathValue("cid"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel id must be a UUID")
			return
		}
		var body struct {
			CommunityID string `json:"community_id"`
			CutoffAt    string `json:"cutoff_at"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		community, err := uuid.Parse(body.CommunityID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "community_id must be a UUID")
			return
		}
		cutoff, err := time.Parse(time.RFC3339Nano, body.CutoffAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "cutoff_at must be RFC 3339")
			return
		}
		job, err := h.Handle(r.Context(), retention.EnqueueInput{CommunityID: community, ChannelID: cid, CutoffAt: cutoff})
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"id": job.ID.String(), "channel_id": job.ChannelID.String(), "community_id": job.CommunityID.String(),
			"cutoff_at": job.CutoffAt.UTC().Format(time.RFC3339Nano), "state": job.State,
			"cursor_seq": job.CursorSeq, "processed_count": job.ProcessedCount,
		})
	}
}

// DELETE /v1/channels/{cid}/messages/{mid}/reactions/{key} (#12, moderator) → 204
func handleClearReaction(h *reaction.Clear) http.HandlerFunc {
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
		if _, err := h.Handle(r.Context(), reaction.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0], MessageID: ids[1], Key: r.PathValue("key"),
		}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
