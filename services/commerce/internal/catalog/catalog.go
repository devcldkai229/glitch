// Package catalog embeds the Flares gift list. Each gift names a Cosmetics
// GIFT_EFFECT item by slug; the start-up sync pins (item, revision).
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
)

//go:embed gifts.json
var raw []byte

// Text is a bilingual label.
type Text struct {
	EN string `json:"en"`
	VI string `json:"vi"`
}

// Gift is one catalog entry.
type Gift struct {
	SKU    string `json:"sku"`
	Name   Text   `json:"name"`
	Price  int64  `json:"price"`
	Tier   string `json:"tier"`
	Effect string `json:"effect"`
}

// Catalog is the gift list in display order.
type Catalog struct {
	Schema int    `json:"schema"`
	Gifts  []Gift `json:"gifts"`
}

var sku = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{1,63}$`)

var tiers = map[string]bool{"SMALL": true, "MEDIUM": true, "LARGE": true, "EPIC": true}

// Load parses and validates the embedded catalog.
func Load() (Catalog, error) { return Parse(raw) }

// Parse validates a catalog document against the schema's CHECKs.
func Parse(b []byte) (Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(b, &c); err != nil {
		return Catalog{}, fmt.Errorf("catalog: %w", err)
	}
	if c.Schema != 1 {
		return Catalog{}, fmt.Errorf("catalog: unsupported schema %d", c.Schema)
	}
	seen := map[string]bool{}
	for _, g := range c.Gifts {
		switch {
		case !sku.MatchString(g.SKU) || seen[g.SKU]:
			return Catalog{}, fmt.Errorf("catalog: bad or duplicate sku %q", g.SKU)
		case g.Price <= 0 || g.Price > 100000:
			return Catalog{}, fmt.Errorf("catalog: %s: price", g.SKU)
		case !tiers[g.Tier]:
			return Catalog{}, fmt.Errorf("catalog: %s: tier %q", g.SKU, g.Tier)
		case g.Effect == "" || g.Name.EN == "" || g.Name.VI == "":
			return Catalog{}, fmt.Errorf("catalog: %s: effect and names are required", g.SKU)
		}
		seen[g.SKU] = true
	}
	return c, nil
}

// CheckDesignerGift validates a designer listing against the same CHECKs.
func CheckDesignerGift(slug string, price int64, tier, en, vi string) error {
	switch {
	case !sku.MatchString(slug):
		return fmt.Errorf("catalog: designer sku %q", slug)
	case price <= 0 || price > 100000:
		return fmt.Errorf("catalog: %s: price", slug)
	case !tiers[tier]:
		return fmt.Errorf("catalog: %s: tier %q", slug, tier)
	case en == "" || vi == "":
		return fmt.Errorf("catalog: %s: names are required", slug)
	}
	return nil
}
