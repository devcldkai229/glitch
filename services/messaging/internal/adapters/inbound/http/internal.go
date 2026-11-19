package httpapi

import (
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/batchget"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/channelactivity"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/contentdeletion"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/reaction"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/retention"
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
