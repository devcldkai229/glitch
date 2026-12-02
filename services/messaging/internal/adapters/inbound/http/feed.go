package httpapi

import (
	"net/http"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/feed"
	"github.com/google/uuid"
)

type feedBody struct {
	ChannelIDs []uuid.UUID `json:"channel_ids"`
	Kinds      []string    `json:"kinds"`
	PerChannel int         `json:"per_channel"`
	SinceDays  int         `json:"since_days"`
}

// POST /v1/feed/channels → {latest:[…], media:[…], threads:[…]} for readable channels.
func handleFeed(h *feed.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h == nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "handler not configured")
			return
		}
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body feedBody
		if !decodeJSON(w, r, &body) {
			return
		}
		res, err := h.Handle(r.Context(), feed.Input{
			Issuer: p.Issuer, Subject: p.Subject, ChannelIDs: body.ChannelIDs, Kinds: body.Kinds,
			PerChannel: body.PerChannel, SinceDays: body.SinceDays,
		})
		if err != nil {
			writeAppError(w, err)
			return
		}
		ts := func(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
		latest := make([]map[string]any, 0, len(res.Latest))
		for _, m := range res.Latest {
			item := map[string]any{
				"id": m.ID.String(), "channel_id": m.ChannelID.String(), "author_id": m.AuthorID.String(), "seq": m.Seq,
				"body": m.Body, "attachments": m.Attachments, "created_at": ts(m.CreatedAt), "sticker_id": nil,
			}
			if m.StickerID != nil {
				item["sticker_id"] = m.StickerID.String()
			}
			latest = append(latest, item)
		}
		media := make([]map[string]any, 0, len(res.Media))
		for _, m := range res.Media {
			media = append(media, map[string]any{
				"asset_id": m.AssetID.String(), "message_id": m.MessageID.String(), "channel_id": m.ChannelID.String(),
				"author_id": m.AuthorID.String(), "content_type": m.ContentType, "width": m.Width, "height": m.Height,
				"created_at": ts(m.CreatedAt),
			})
		}
		threads := make([]map[string]any, 0, len(res.Threads))
		for _, t := range res.Threads {
			threads = append(threads, map[string]any{
				"id": t.ID.String(), "channel_id": t.ChannelID.String(), "root_message_id": t.RootMessageID.String(),
				"created_by": t.CreatedBy.String(), "name": t.Name, "reply_count": t.ReplyCount, "updated_at": ts(t.UpdatedAt),
			})
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, map[string]any{"latest": latest, "media": media, "threads": threads})
	}
}
