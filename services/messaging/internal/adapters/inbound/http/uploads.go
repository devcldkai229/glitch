package httpapi

import (
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/upload"
)

type uploadBody struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

// POST /v1/channels/{cid}/uploads → 201 {asset_id, upload_url, method, headers, expires_at}.
func handleCreateUpload(h *upload.Create) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage not configured")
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
		var body uploadBody
		if !decodeJSON(w, r, &body) {
			return
		}
		out, err := h.Handle(r.Context(), upload.CreateInput{
			Issuer: p.Issuer, Subject: p.Subject, ChannelID: ids[0],
			Filename: body.Filename, ContentType: body.ContentType, Size: body.Size,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, map[string]any{
			"asset_id": out.AssetID.String(), "upload_url": out.UploadURL, "method": http.MethodPut,
			// The signature binds both headers: the client must send exactly these.
			"headers":    map[string]any{"Content-Type": out.ContentType, "Content-Length": out.Size},
			"expires_at": out.ExpiresAt.Format(time.RFC3339),
		})
	}
}

// POST /v1/uploads/{assetId}/complete → 204.
func handleCompleteUpload(h *upload.Complete) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage not configured")
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "assetId")
		if !ok {
			return
		}
		if err := h.Handle(r.Context(), upload.CompleteInput{Issuer: p.Issuer, Subject: p.Subject, AssetID: ids[0]}); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /v1/attachments/{assetId}/url → 200 {url, expires_at}.
func handleAttachmentURL(h *upload.URL) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "object storage not configured")
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "assetId")
		if !ok {
			return
		}
		out, err := h.Handle(r.Context(), upload.URLInput{Issuer: p.Issuer, Subject: p.Subject, AssetID: ids[0]})
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, map[string]any{"url": out.URL, "expires_at": out.ExpiresAt.Format(time.RFC3339)})
	}
}
