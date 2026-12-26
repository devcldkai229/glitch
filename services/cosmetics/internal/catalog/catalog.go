// Package catalog embeds the launch catalog (collections, items, decorated
// sets) that cmd/api syncs into the cosmetics schema at start-up. The same
// JSON drives tools/cosmetics-import.mjs, so every asset key here has a
// verified sprite sheet in apps/web/public/cosmetics.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
)

//go:embed catalog.json
var raw []byte

// Text is a bilingual label.
type Text struct {
	EN string `json:"en"`
	VI string `json:"vi"`
}

// Item is one catalog item.
type Item struct {
	Slug   string            `json:"slug"`
	Kind   string            `json:"kind"`
	Slot   string            `json:"slot"`
	Rarity string            `json:"rarity"`
	Name   Text              `json:"name"`
	Render domain.RenderSpec `json:"render"`
}

// Collection groups items around one theme.
type Collection struct {
	Slug        string   `json:"slug"`
	Theme       string   `json:"theme"`
	Sort        int      `json:"sort"`
	Colors      []string `json:"colors"`
	Name        Text     `json:"name"`
	Description Text     `json:"description"`
	Items       []Item   `json:"items"`
}

// Set is a GLITCH Decorated preset: slot → item slug.
type Set struct {
	Slug       string            `json:"slug"`
	Collection string            `json:"collection"`
	Name       Text              `json:"name"`
	Slots      map[string]string `json:"slots"`
}

// GiftEffect is a Live gift visual (GL-ADR-042): an item of kind
// GIFT_EFFECT with no slot and no collection. Commerce pins (item, revision).
type GiftEffect struct {
	Slug   string            `json:"slug"`
	Rarity string            `json:"rarity"`
	Name   Text              `json:"name"`
	Render domain.RenderSpec `json:"render"`
}

// Catalog is the whole launch catalog.
type Catalog struct {
	Schema      int          `json:"schema"`
	Collections []Collection `json:"collections"`
	Sets        []Set        `json:"sets"`
	GiftEffects []GiftEffect `json:"gift_effects"`
}

// Load parses and validates the embedded catalog.
func Load() (Catalog, error) { return Parse(raw) }

// Parse parses and validates a catalog document.
func Parse(b []byte) (Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(b, &c); err != nil {
		return Catalog{}, fmt.Errorf("catalog: %w", err)
	}
	if c.Schema != 1 {
		return Catalog{}, fmt.Errorf("catalog: unsupported schema %d", c.Schema)
	}
	items := map[string]Item{}
	cols := map[string]bool{}
	for _, col := range c.Collections {
		if col.Slug == "" || cols[col.Slug] {
			return Catalog{}, fmt.Errorf("catalog: bad or duplicate collection %q", col.Slug)
		}
		cols[col.Slug] = true
		for _, it := range col.Items {
			if it.Slug == "" || items[it.Slug].Slug != "" {
				return Catalog{}, fmt.Errorf("catalog: bad or duplicate item %q", it.Slug)
			}
			if domain.SlotKind[it.Slot] != it.Kind {
				return Catalog{}, fmt.Errorf("catalog: item %q: slot %q does not take %s", it.Slug, it.Slot, it.Kind)
			}
			if !validRarity(it.Rarity) {
				return Catalog{}, fmt.Errorf("catalog: item %q: rarity %q", it.Slug, it.Rarity)
			}
			if err := it.Render.Validate(); err != nil {
				return Catalog{}, fmt.Errorf("catalog: item %q: %w", it.Slug, err)
			}
			if err := domain.ValidatePremium(it.Slot, it.Rarity, it.Render); err != nil {
				return Catalog{}, fmt.Errorf("catalog: item %q: %w", it.Slug, err)
			}
			items[it.Slug] = it
		}
	}
	for _, g := range c.GiftEffects {
		if g.Slug == "" || items[g.Slug].Slug != "" {
			return Catalog{}, fmt.Errorf("catalog: bad or duplicate gift effect %q", g.Slug)
		}
		if !validRarity(g.Rarity) {
			return Catalog{}, fmt.Errorf("catalog: gift effect %q: rarity %q", g.Slug, g.Rarity)
		}
		if err := g.Render.Validate(); err != nil {
			return Catalog{}, fmt.Errorf("catalog: gift effect %q: %w", g.Slug, err)
		}
		// Gift effects never shake the screen or take it over.
		if err := domain.ValidatePremium("", g.Rarity, g.Render); err != nil {
			return Catalog{}, fmt.Errorf("catalog: gift effect %q: %w", g.Slug, err)
		}
		items[g.Slug] = Item{Slug: g.Slug, Kind: domain.KindGiftEffect}
	}
	for _, s := range c.Sets {
		if !cols[s.Collection] {
			return Catalog{}, fmt.Errorf("catalog: set %q: unknown collection", s.Slug)
		}
		for slot, slug := range s.Slots {
			it, ok := items[slug]
			if !ok || it.Slot != slot {
				return Catalog{}, fmt.Errorf("catalog: set %q: %s=%s does not fit", s.Slug, slot, slug)
			}
		}
	}
	return c, nil
}

func validRarity(r string) bool {
	for _, x := range domain.Rarities {
		if x == r {
			return true
		}
	}
	return false
}
