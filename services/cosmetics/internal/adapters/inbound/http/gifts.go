package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

// MaxGiftEffectRefs bounds one render-spec read.
const MaxGiftEffectRefs = 50

func giftJSON(g ports.GiftEffect) map[string]any {
	return map[string]any{"item_id": g.ItemID, "slug": g.Slug, "revision": g.Revision, "rarity": g.Rarity,
		"name": map[string]string{"en": g.NameEN, "vi": g.NameVI}, "render": g.Render, "origin": g.Origin,
		"price": g.Price, "tier": g.Tier}
}

// GET /v1/gift-effects?refs=<item>:<rev>,… — the pinned render specs an
// overlay draws. Revisions are immutable, so clients may cache them.
func giftEffectRevisions(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(r.URL.Query().Get("refs"))
		if raw == "" {
			writeError(w, http.StatusBadRequest, "invalid_input", "refs is required")
			return
		}
		parts := strings.Split(raw, ",")
		if len(parts) > MaxGiftEffectRefs {
			writeError(w, http.StatusBadRequest, "invalid_input", "too many refs")
			return
		}
		refs := make([]ports.GiftEffectRef, 0, len(parts))
		for _, p := range parts {
			id, rev, ok := strings.Cut(strings.TrimSpace(p), ":")
			item, err := uuid.Parse(id)
			n, err2 := strconv.Atoi(rev)
			if !ok || err != nil || err2 != nil || n < 1 {
				writeError(w, http.StatusBadRequest, "invalid_input", "refs must be <item uuid>:<revision>")
				return
			}
			refs = append(refs, ports.GiftEffectRef{ItemID: item, Revision: n})
		}
		gs, err := d.Service.GiftEffectRevisions(r.Context(), refs)
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, len(gs))
		for i, g := range gs {
			items[i] = giftJSON(g)
		}
		w.Header().Set("Cache-Control", "private, max-age=3600")
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// GET /internal/v1/gift-effects — published gift effects at their current
// revision (Commerce's catalog sync pins these).
func giftEffects(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		gs, err := d.Service.GiftEffects(r.Context())
		if err != nil {
			writeAppError(w, err)
			return
		}
		items := make([]map[string]any, len(gs))
		for i, g := range gs {
			items[i] = giftJSON(g)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}
