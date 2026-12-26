package httpapi

import (
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/lensasset"
	"github.com/google/uuid"
)

// Lens routes (AI-9, GL-ADR-066), behind MESSAGING_LENS_KEY.

func handleLensAttachments(h *lensasset.Handler) http.HandlerFunc {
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
			AfterSeq int64 `json:"after_seq"`
			Limit    int   `json:"limit"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		page, err := h.List(r.Context(), lensasset.ListInput{ChannelID: cid, AfterSeq: body.AfterSeq, Limit: body.Limit})
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(page.Items))
		for _, a := range page.Items {
			items = append(items, map[string]any{
				"asset_id": a.AssetID.String(), "message_id": a.MessageID.String(), "seq": a.ChannelSeq,
				"filename": a.Filename, "content_type": a.ContentType, "size": a.SizeBytes,
				"scan_state": a.ScanState, "created_at": a.CreatedAt.UTC().Format(time.RFC3339Nano),
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_after_seq": page.NextAfterSeq})
	}
}

func handleLensDownloadURL(h *lensasset.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		cid, err1 := uuid.Parse(r.PathValue("cid"))
		aid, err2 := uuid.Parse(r.PathValue("aid"))
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "invalid_input", "channel and asset ids must be UUIDs")
			return
		}
		out, err := h.URL(r.Context(), lensasset.URLInput{ChannelID: cid, AssetID: aid})
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"url": out.URL, "expires_at": out.ExpiresAt.Format(time.RFC3339),
			"content_type": out.ContentType, "filename": out.Filename, "size": out.SizeBytes,
		})
	}
}
