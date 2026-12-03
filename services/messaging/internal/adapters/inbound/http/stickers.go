package httpapi

import (
	"io"
	"net/http"
	"strconv"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/sticker"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

func stickerPrincipal(w http.ResponseWriter, r *http.Request, h *sticker.Handler) (sticker.Principal, bool) {
	if h == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "stickers not configured")
		return sticker.Principal{}, false
	}
	p, ok := principal(w, r)
	if !ok {
		return sticker.Principal{}, false
	}
	return sticker.Principal{Issuer: p.Issuer, Subject: p.Subject}, true
}

func stickerItemsJSON(items []ports.StickerItem) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, s := range items {
		out = append(out, map[string]any{
			"id": s.ID.String(), "pack_id": s.PackID.String(), "name": s.Name, "name_vi": s.NameVi,
			"emoji": s.Emoji, "animated": s.Animated, "width": s.Width, "height": s.Height,
		})
	}
	return out
}

// GET /v1/sticker-packs
func handleStickerPacks(h *sticker.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := stickerPrincipal(w, r, h)
		if !ok {
			return
		}
		packs, err := h.Packs(r.Context(), p)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, 0, len(packs))
		for _, pk := range packs {
			var tray any
			if pk.TrayStickerID != nil {
				tray = pk.TrayStickerID.String()
			}
			items = append(items, map[string]any{
				"id": pk.ID.String(), "slug": pk.Slug, "name": pk.Name, "name_vi": pk.NameVi, "kind": pk.Kind,
				"category": pk.Category, "source": pk.Source, "license": pk.License, "attribution": pk.Attribution,
				"source_url": pk.SourceURL, "animated": pk.Animated, "sticker_count": pk.StickerCount,
				"tray_sticker_id": tray,
			})
		}
		// The catalog changes only on an import; a short private cache keeps the picker snappy.
		w.Header().Set("Cache-Control", "private, max-age=300")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// GET /v1/sticker-packs/{packId}/stickers?after=N
func handleStickerPackPage(h *sticker.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := stickerPrincipal(w, r, h)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "packId")
		if !ok {
			return
		}
		after := -1
		if v := r.URL.Query().Get("after"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_input", "after must be an integer")
				return
			}
			after = n
		}
		items, next, err := h.PackPage(r.Context(), p, ids[0], after)
		if err != nil {
			writeAppError(w, err)
			return
		}
		var cursor any
		if next >= 0 {
			cursor = strconv.Itoa(next)
		}
		w.Header().Set("Cache-Control", "private, max-age=300")
		writeJSON(w, http.StatusOK, map[string]any{"items": stickerItemsJSON(items), "next_cursor": cursor})
	}
}

// GET /v1/stickers/search?q=
func handleStickerSearch(h *sticker.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := stickerPrincipal(w, r, h)
		if !ok {
			return
		}
		items, err := h.Search(r.Context(), p, r.URL.Query().Get("q"))
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": stickerItemsJSON(items)})
	}
}

// GET /v1/me/sticker-favorites and GET /v1/me/sticker-recents
func handleStickerList(h *sticker.Handler, recents bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := stickerPrincipal(w, r, h)
		if !ok {
			return
		}
		var items []ports.StickerItem
		var err error
		if recents {
			items, err = h.Recents(r.Context(), p)
		} else {
			items, err = h.Favorites(r.Context(), p)
		}
		if err != nil {
			writeAppError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, map[string]any{"items": stickerItemsJSON(items)})
	}
}

// PUT|DELETE /v1/me/sticker-favorites/{stickerId}
func handleStickerFavorite(h *sticker.Handler, on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := stickerPrincipal(w, r, h)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "stickerId")
		if !ok {
			return
		}
		if err := h.SetFavorite(r.Context(), p, ids[0], on); err != nil {
			writeAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// GET /v1/stickers/{stickerId}/file?variant=full|thumb — the bytes, immutable.
func handleStickerFile(h *sticker.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := stickerPrincipal(w, r, h)
		if !ok {
			return
		}
		ids, ok := pathUUIDs(w, r, "stickerId")
		if !ok {
			return
		}
		thumb := r.URL.Query().Get("variant") == "thumb"
		// CDN mode: the bytes come from CloudFront; only the redirect passes here.
		// A day, not a year: the sticker's key never changes, the CDN domain may.
		if loc, err := h.PublicURL(r.Context(), p, ids[0], thumb); err != nil {
			writeAppError(w, err)
			return
		} else if loc != "" {
			w.Header().Set("Cache-Control", "private, max-age=86400")
			w.Header().Set("Location", loc)
			w.WriteHeader(http.StatusPermanentRedirect)
			return
		}
		body, size, f, err := h.File(r.Context(), p, ids[0], thumb)
		if err != nil {
			writeAppError(w, err)
			return
		}
		defer body.Close()
		etag := `"` + f.SHA256 + `"`
		w.Header().Set("ETag", etag)
		// Object keys are content hashes: a sticker's bytes never change.
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", f.ContentType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if size > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, body)
	}
}
