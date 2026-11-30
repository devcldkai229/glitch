package httpapi

import (
	"net/http"
	"time"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

// registerDesignerGifts wires the designer's Live gift effects (GL-ADR-042):
// author an effect, list it for a price in simulated Flares, publish, retire.
func registerDesignerGifts(mux *http.ServeMux, d Deps, authMW func(http.Handler) http.Handler) {
	h := func(pattern string, f func(Deps) http.HandlerFunc) { mux.Handle(pattern, authMW(f(d))) }
	h("GET /v1/designer/gift-effects", listGiftEffects)
	h("POST /v1/designer/gift-effects", saveGiftEffect)
	h("PUT /v1/designer/gift-effects/{slug}", saveGiftEffect)
	h("POST /v1/designer/gift-effects/{slug}/publish", giftEffectStatus(true))
	h("POST /v1/designer/gift-effects/{slug}/retire", giftEffectStatus(false))
}

func designerGiftJSON(g ports.DesignerGiftEffect) map[string]any {
	return map[string]any{
		"item_id": g.ItemID, "slug": g.Slug, "status": g.Status, "rarity": g.Rarity,
		"name": map[string]string{"en": g.NameEN, "vi": g.NameVI}, "revision": g.Revision, "render": g.Render,
		"price": g.Price, "tier": g.Tier, "version": g.Version, "updated_at": g.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func listGiftEffects(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		gs, err := d.Designer.GiftEffects(r.Context(), p.Issuer, p.Subject)
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		items := make([]map[string]any, len(gs))
		for i, g := range gs {
			items[i] = designerGiftJSON(g)
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// POST /v1/designer/gift-effects | PUT /v1/designer/gift-effects/{slug}
func saveGiftEffect(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var body struct {
			Rarity          string            `json:"rarity"`
			Name            bilingual         `json:"name"`
			Render          domain.RenderSpec `json:"render"`
			Price           int               `json:"price"`
			Tier            string            `json:"tier"`
			ExpectedVersion int64             `json:"expected_version"`
		}
		if !decode(w, r, &body) {
			return
		}
		g, err := d.Designer.SaveGiftEffect(r.Context(), p.Issuer, p.Subject, ports.GiftEffectInput{
			Slug: r.PathValue("slug"), Rarity: body.Rarity, NameEN: body.Name.EN, NameVI: body.Name.VI, Render: body.Render,
			Price: body.Price, Tier: body.Tier, Expected: body.ExpectedVersion,
		})
		if err != nil {
			writeDesignerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, designerGiftJSON(g))
	}
}

func giftEffectStatus(publish bool) func(Deps) http.HandlerFunc {
	return func(d Deps) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			p, ok := principal(w, r)
			if !ok {
				return
			}
			v, ok := versionBody(w, r)
			if !ok {
				return
			}
			fn := d.Designer.RetireGiftEffect
			if publish {
				fn = d.Designer.PublishGiftEffect
			}
			g, err := fn(r.Context(), p.Issuer, p.Subject, r.PathValue("slug"), v)
			if err != nil {
				writeDesignerError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, designerGiftJSON(g))
		}
	}
}
