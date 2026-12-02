package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/application/designer"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

// TestDesignerGiftEffects (GL-ADR-042): only designers author gift effects;
// a draft with its Flares price is invisible to Commerce until published; a
// published render change is a new revision (the old one still reads); a
// price change moves the listing; retire hides it again; screen takeovers
// and out-of-range prices are refused.
func TestDesignerGiftEffects(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	d := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO cosmetics.designers (user_id, granted_by) VALUES ($1, 'test')`, d); err != nil {
		t.Fatal(err)
	}
	svc := &designer.Service{Store: store, Users: users{d}}
	stranger := &designer.Service{Store: store, Users: users{uuid.New()}}

	in := ports.GiftEffectInput{Rarity: "EPIC", NameEN: "Aurora", NameVI: "Cực quang",
		Render: domain.RenderSpec{Asset: "pvfx/explosions/firework-burst", Colors: []string{"#818cf8"}}, Price: 75, Tier: "MEDIUM"}
	if _, err := stranger.SaveGiftEffect(ctx, "i", "s", in); !errors.Is(err, designer.ErrForbidden) {
		t.Fatalf("non-designer: %v", err)
	}
	for name, bad := range map[string]ports.GiftEffectInput{
		"price 0":     {Rarity: "EPIC", NameEN: "A", NameVI: "B", Render: in.Render, Price: 0, Tier: "SMALL"},
		"price high":  {Rarity: "EPIC", NameEN: "A", NameVI: "B", Render: in.Render, Price: 100001, Tier: "SMALL"},
		"tier":        {Rarity: "EPIC", NameEN: "A", NameVI: "B", Render: in.Render, Price: 5, Tier: "HUGE"},
		"cinematic":   {Rarity: "LEGENDARY", NameEN: "A", NameVI: "B", Render: domain.RenderSpec{Asset: in.Render.Asset, Cinematic: true}, Price: 5, Tier: "EPIC"},
		"no asset":    {Rarity: "EPIC", NameEN: "A", NameVI: "B", Render: domain.RenderSpec{Asset: "asset/" + uuid.NewString()}, Price: 5, Tier: "SMALL"},
		"catalog key": {Slug: "gift-phoenix", Rarity: "EPIC", NameEN: "A", NameVI: "B", Render: in.Render, Price: 5, Tier: "SMALL"},
		// Only a LEGENDARY gift has an announcement banner; its artwork must be an existing upload.
		"banner on EPIC": {Rarity: "EPIC", NameEN: "A", NameVI: "B", Price: 5, Tier: "EPIC", Render: domain.RenderSpec{Asset: in.Render.Asset,
			Banner: &domain.Banner{Box: [4]float64{0, 0, 1, 0.12}, Text: [4]float64{0.1, 0.2, 0.8, 0.6}}}},
		"banner unknown art": {Rarity: "LEGENDARY", NameEN: "A", NameVI: "B", Price: 5, Tier: "EPIC", Render: domain.RenderSpec{Asset: in.Render.Asset,
			Banner: &domain.Banner{Asset: "svga/" + uuid.NewString(), Box: [4]float64{0, 0, 1, 0.12}, Text: [4]float64{0.1, 0.2, 0.8, 0.6}}}},
	} {
		if _, err := svc.SaveGiftEffect(ctx, "i", "s", bad); !errors.Is(err, designer.ErrInvalidInput) && !errors.Is(err, designer.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}

	g, err := svc.SaveGiftEffect(ctx, "i", "s", in)
	if err != nil || g.Status != "DRAFT" || g.Price != 75 || g.Tier != "MEDIUM" || !domain.IsDesignerSlug(g.Slug) {
		t.Fatalf("create: %+v %v", g, err)
	}
	listed := func() *ports.GiftEffect {
		gs, err := store.GiftEffects(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for i := range gs {
			if gs[i].Slug == g.Slug {
				return &gs[i]
			}
		}
		return nil
	}
	if listed() != nil {
		t.Fatal("a draft is not offered to Commerce")
	}
	// A draft edits revision 1 in place.
	in.Slug, in.Expected, in.Render.Scale = g.Slug, g.Version, 1.5
	if g, err = svc.SaveGiftEffect(ctx, "i", "s", in); err != nil || g.Revision != 1 {
		t.Fatalf("draft edit: %+v %v", g, err)
	}
	if _, err := svc.SaveGiftEffect(ctx, "i", "s", in); !errors.Is(err, designer.ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}
	if g, err = svc.PublishGiftEffect(ctx, "i", "s", g.Slug, g.Version); err != nil || g.Status != "PUBLISHED" {
		t.Fatalf("publish: %+v %v", g, err)
	}
	l := listed()
	if l == nil || l.Origin != "DESIGNER" || l.Price == nil || *l.Price != 75 || *l.Tier != "MEDIUM" || l.Revision != 1 {
		t.Fatalf("offered with its listing: %+v", l)
	}

	// Published: a new render is revision 2; a new price moves the listing.
	in.Expected, in.Render.Scale, in.Price, in.Tier = g.Version, 2, 120, "LARGE"
	if g, err = svc.SaveGiftEffect(ctx, "i", "s", in); err != nil || g.Revision != 2 || g.Price != 120 {
		t.Fatalf("published edit: %+v %v", g, err)
	}
	if l = listed(); *l.Price != 120 || l.Revision != 2 {
		t.Fatalf("listing follows: %+v", l)
	}
	old, _ := store.GiftEffectRevisions(ctx, []ports.GiftEffectRef{{ItemID: g.ItemID, Revision: 1}})
	if len(old) != 1 {
		t.Fatal("revision 1 still reads for gifts sent with it")
	}

	if g, err = svc.RetireGiftEffect(ctx, "i", "s", g.Slug, g.Version); err != nil || g.Status != "RETIRED" || listed() != nil {
		t.Fatalf("retire: %+v %v", g, err)
	}
	if _, err := svc.RetireGiftEffect(ctx, "i", "s", g.Slug, g.Version); !errors.Is(err, designer.ErrInvalidInput) {
		t.Fatalf("retire twice: %v", err)
	}
	all, err := svc.GiftEffects(ctx, "i", "s")
	if err != nil || len(all) != 1 || all[0].Slug != g.Slug {
		t.Fatalf("workspace list: %d %v", len(all), err)
	}
	// Never in the shop.
	cat, _ := store.Catalog(ctx)
	for _, it := range cat.Items {
		if it.Slug == g.Slug {
			t.Fatal("gift effects stay out of the shop")
		}
	}
}
