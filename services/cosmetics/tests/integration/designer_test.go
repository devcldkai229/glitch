package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/cosmetics/internal/application/cosmetics"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

func TestDesignerStudioFlow(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	d := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO cosmetics.designers (user_id, granted_by) VALUES ($1, 'test')`, d); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.IsDesigner(ctx, d); err != nil || !ok {
		t.Fatalf("designer: %v %v", ok, err)
	}
	if ok, _ := store.IsDesigner(ctx, uuid.New()); ok {
		t.Fatal("stranger is a designer")
	}

	// Asset import is idempotent on content hash.
	sheet, _ := json.Marshal(domain.Sheet{W: 16, H: 16, Loop: true, Frames: [][3]int{{0, 0, 80}}})
	in := ports.Asset{OwnerID: d, Name: "Spark", Family: "fire", PNGSHA256: []byte{1}, ContentHash: []byte{1, 2}, ObjectKey: "cosmetics/assets/01.png",
		Bytes: 10, Width: 16, Height: 16, FrameW: 16, FrameH: 16, FrameCount: 1, Loop: true, Sheet: sheet, License: "CC0"}
	a, created, err := store.CreateAsset(ctx, in)
	if err != nil || !created {
		t.Fatalf("asset: %v %v", created, err)
	}
	again, created, err := store.CreateAsset(ctx, in)
	if err != nil || created || again.ID != a.ID {
		t.Fatalf("re-import: %v %v", created, err)
	}
	if list, err := store.Assets(ctx, ports.AssetQuery{Search: "spa", Limit: 10}); err != nil || len(list) != 1 {
		t.Fatalf("library search: %d %v", len(list), err)
	}

	col, err := store.SaveCollection(ctx, d, ports.CollectionInput{Theme: "ember", NameEN: "Ember", NameVI: "Than hồng", Colors: []string{"#ff6600"}})
	if err != nil || col.Status != "DRAFT" || !domain.IsDesignerSlug(col.Slug) {
		t.Fatalf("collection: %+v %v", col, err)
	}
	off := [2]float64{0, 0.2}
	frame, err := store.SaveItem(ctx, d, ports.ItemInput{Slot: "avatar.frame", Collection: col.Slug, Rarity: "EPIC", NameEN: "Ember ring", NameVI: "Vòng than",
		Render: domain.RenderSpec{Asset: "asset/" + a.ID.String(), Anchor: "center", Offset: &off}})
	if err != nil {
		t.Fatal(err)
	}
	// A second upload used only inside a scene layer (GL-ADR-037).
	in2 := in
	in2.ContentHash, in2.ObjectKey, in2.Name = []byte{9, 9}, "cosmetics/assets/02.png", "Ember mote"
	b, _, err := store.CreateAsset(ctx, in2)
	if err != nil {
		t.Fatal(err)
	}
	plate, err := store.SaveItem(ctx, d, ports.ItemInput{Slot: "nameplate.base", Collection: col.Slug, Rarity: "RARE", NameEN: "Ember plate", NameVI: "Bảng than",
		Render: domain.RenderSpec{Scene: []domain.SceneLayer{
			{Type: "gradient", X: 0.5, Y: 0.5, Colors: []string{"#f97316", "#7c2d12"}, Angle: 90},
			{Type: "sprite", Asset: "asset/" + b.ID.String(), X: 0.8, Y: 0.5, Scale: 1},
		}}})
	if err != nil {
		t.Fatal(err)
	}
	// An unknown uploaded asset is refused.
	if _, err := store.SaveItem(ctx, d, ports.ItemInput{Slot: "avatar.aura", Rarity: "RARE", NameEN: "x", NameVI: "x",
		Render: domain.RenderSpec{Asset: "asset/" + uuid.New().String()}}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("unknown asset: %v", err)
	}
	// Drafts stay hidden from the public asset check and catalog.
	if pub, _ := store.AssetPublished(ctx, a.ID); pub {
		t.Fatal("draft asset published")
	}

	// Publish needs a pack; a one-slot pack is refused by the pack rules.
	if _, err := store.Publish(ctx, d, col.Slug, col.Version); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("publish without packs: %v", err)
	}
	if _, err := store.SaveSet(ctx, d, ports.SetInput{Collection: col.Slug, NameEN: "Solo", NameVI: "Solo", Slots: map[string]string{"community.entrance": frame.Slug}}); !errors.Is(err, domain.ErrInvalidDesign) {
		t.Fatalf("one-slot pack: %v", err)
	}
	// A pack without an entrance effect is refused (GL-ADR-036).
	if _, err := store.SaveSet(ctx, d, ports.SetInput{Collection: col.Slug, NameEN: "No entrance", NameVI: "Không xuất hiện",
		Slots: map[string]string{"avatar.frame": frame.Slug, "nameplate.base": plate.Slug}}); !errors.Is(err, domain.ErrInvalidDesign) {
		t.Fatalf("pack without entrance: %v", err)
	}
	enter, err := store.SaveItem(ctx, d, ports.ItemInput{Slot: "community.entrance", Collection: col.Slug, Rarity: "LEGENDARY", NameEN: "Ember arrival",
		NameVI: "Than hồng xuất hiện", Render: domain.RenderSpec{Asset: "pvfx/fire/phoenix-burst", Shake: "strong", Cinematic: true}})
	if err != nil {
		t.Fatal(err)
	}
	pack, err := store.SaveSet(ctx, d, ports.SetInput{Collection: col.Slug, NameEN: "Ember pack", NameVI: "Gói than",
		Slots: map[string]string{"avatar.frame": frame.Slug, "nameplate.base": plate.Slug, "community.entrance": enter.Slug},
		Price: &domain.Price{AmountMinor: 499, Currency: "USD"}})
	if err != nil || pack.Price == nil || pack.Price.AmountMinor != 499 {
		t.Fatalf("pack: %+v %v", pack, err)
	}
	// Stale version → conflict.
	if _, err := store.Publish(ctx, d, col.Slug, col.Version+5); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale publish: %v", err)
	}
	res, err := store.Publish(ctx, d, col.Slug, col.Version)
	if err != nil || res.Items != 3 || res.Sets != 1 {
		t.Fatalf("publish: %+v %v", res, err)
	}
	if pub, _ := store.AssetPublished(ctx, a.ID); !pub {
		t.Fatal("asset of a published item must be visible")
	}
	if pub, _ := store.AssetPublished(ctx, b.ID); !pub {
		t.Fatal("an asset used only in a published scene layer must be visible")
	}

	cat, err := store.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var listed *ports.CatalogSet
	for i := range cat.Sets {
		if cat.Sets[i].Slug == pack.Slug {
			listed = &cat.Sets[i]
		}
	}
	if listed == nil || !listed.Price.Priced() || listed.Origin != "DESIGNER" || len(listed.Slots) != 3 {
		t.Fatalf("catalog pack: %+v", listed)
	}

	// Priced pack cannot be claimed; the service refuses before any grant.
	buyer := &app.Service{Store: store, Users: users{uuid.New()}}
	if _, err := buyer.Claim(ctx, "i", "s", nil, pack.Slug); !errors.Is(err, app.ErrNotForSale) {
		t.Fatalf("claim priced pack: %v", err)
	}

	// Sold for Coins through Commerce (GL-ADR-057): $4.99 → 124,750 đ → 329 Coins.
	customer, order := uuid.New(), uuid.New()
	offer, err := buyer.PackOffer(ctx, pack.Slug, customer)
	if err != nil || offer.Coins != 329 || offer.Items != 3 || offer.Owned != 0 || offer.Status != "PUBLISHED" {
		t.Fatalf("offer: %+v %v", offer, err)
	}
	if _, err := buyer.PackOffer(ctx, "no-such-pack", customer); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("unknown pack offer: %v", err)
	}
	for i := 0; i < 2; i++ { // a repeated grant (saga retry) grants nothing new
		n, err := buyer.GrantPack(ctx, pack.Slug, customer, order)
		if err != nil || n != map[int]int{0: 3, 1: 0}[i] {
			t.Fatalf("grant #%d: %d %v", i, n, err)
		}
	}
	if offer, _ = buyer.PackOffer(ctx, pack.Slug, customer); offer.Owned != 3 {
		t.Fatalf("owned after the grant: %+v", offer)
	}
	if inv, _ := store.Inventory(ctx, customer); len(inv) != 3 {
		t.Fatalf("inventory: %+v", inv)
	}
	var orderGrants int
	_ = store.Pool.QueryRow(ctx, `SELECT count(*) FROM cosmetics.grants WHERE user_id = $1 AND source_type = 'ORDER'`, customer).Scan(&orderGrants)
	if orderGrants != 3 {
		t.Fatalf("grants by order: %d", orderGrants)
	}
	// Saga compensation (GL-ADR-058): a rolled-back order's grants are
	// revoked, idempotently; an item another order still covers stays owned.
	order2 := uuid.New()
	if n, _ := buyer.GrantPack(ctx, pack.Slug, customer, order2); n != 3 {
		t.Fatalf("a second order grants again: %d", n)
	}
	if n, err := buyer.RevokeOrder(ctx, customer, order2, "PACK_REFUNDED"); err != nil || n != 3 {
		t.Fatalf("revoke the second order: %d %v", n, err)
	}
	if inv, _ := store.Inventory(ctx, customer); len(inv) != 3 {
		t.Fatalf("the first order still covers the items: %+v", inv)
	}
	other, order3 := uuid.New(), uuid.New()
	if n, err := buyer.GrantPack(ctx, pack.Slug, other, order3); err != nil || n != 3 {
		t.Fatalf("grant for the rolled-back buyer: %d %v", n, err)
	}
	for i := 0; i < 2; i++ {
		n, err := buyer.RevokeOrder(ctx, other, order3, "PACK_REFUNDED")
		if err != nil || n != map[int]int{0: 3, 1: 0}[i] {
			t.Fatalf("revoke #%d: %d %v", i, n, err)
		}
	}
	if inv, _ := store.Inventory(ctx, other); len(inv) != 0 {
		t.Fatalf("revoked items leave the inventory: %+v", inv)
	}
	if n, _ := buyer.RevokeOrder(ctx, customer, uuid.New(), "PACK_REFUNDED"); n != 0 {
		t.Fatal("an order with no grants revokes nothing")
	}

	// Editing a published item's art creates a new revision.
	ws, _ := store.Workspace(ctx)
	var cur ports.DesignerItem
	for _, it := range ws.Items {
		if it.Slug == frame.Slug {
			cur = it
		}
	}
	edited, err := store.SaveItem(ctx, d, ports.ItemInput{Slug: frame.Slug, Slot: "avatar.frame", Collection: col.Slug, Rarity: "EPIC",
		NameEN: "Ember ring", NameVI: "Vòng than", Render: domain.RenderSpec{Asset: "pvfx/fire/campfire", Scale: 1.5}, Expected: cur.Version})
	if err != nil || edited.Revision != 2 || edited.Status != "PUBLISHED" {
		t.Fatalf("edit published: %+v %v", edited, err)
	}
	if _, err := store.SaveItem(ctx, d, ports.ItemInput{Slug: frame.Slug, Slot: "avatar.aura", Rarity: "EPIC", NameEN: "x", NameVI: "x",
		Render: domain.RenderSpec{Asset: "pvfx/fire/campfire"}, Expected: edited.Version}); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("published item changed slot: %v", err)
	}

	// Retire: the pack leaves the catalog.
	ws, _ = store.Workspace(ctx)
	var colNow ports.DesignerCollection
	for _, c := range ws.Collections {
		if c.Slug == col.Slug {
			colNow = c
		}
	}
	if err := store.Retire(ctx, d, col.Slug, colNow.Version); err != nil {
		t.Fatal(err)
	}
	cat, _ = store.Catalog(ctx)
	for _, s := range cat.Sets {
		if s.Slug == pack.Slug {
			t.Fatal("retired pack still listed")
		}
	}
	// A retired pack is not sold to a new order, but the paid order's grant stands.
	if _, err := buyer.GrantPack(ctx, pack.Slug, uuid.New(), uuid.New()); !errors.Is(err, app.ErrNotForSale) {
		t.Fatalf("grant of a retired pack for a new order: %v", err)
	}
	if n, err := buyer.GrantPack(ctx, pack.Slug, customer, order); err != nil || n != 0 {
		t.Fatalf("the paid order's grant still answers (idempotent): %d %v", n, err)
	}

	// A retired pack reopens as a draft, is edited and published again.
	packNow := func() ports.DesignerSet {
		ws, _ := store.Workspace(ctx)
		for _, s := range ws.Sets {
			if s.Slug == pack.Slug {
				return s
			}
		}
		t.Fatal("pack gone")
		return ports.DesignerSet{}
	}
	if _, err := store.UnpublishSet(ctx, d, pack.Slug, packNow().Version+7); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}
	reopened, err := store.UnpublishSet(ctx, d, pack.Slug, packNow().Version)
	if err != nil || reopened.Status != "DRAFT" {
		t.Fatalf("reopen retired: %+v %v", reopened, err)
	}
	if _, err := store.UnpublishSet(ctx, d, pack.Slug, reopened.Version); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("a draft cannot be unpublished: %v", err)
	}
	if _, err := store.SaveSet(ctx, d, ports.SetInput{Slug: pack.Slug, Collection: col.Slug, NameEN: "Ember pack II", NameVI: "Gói than II",
		Slots: reopened.Slots, Expected: reopened.Version}); err != nil {
		t.Fatalf("edit reopened pack: %v", err)
	}
	ws, _ = store.Workspace(ctx)
	for _, c := range ws.Collections {
		if c.Slug == col.Slug {
			colNow = c
		}
	}
	if _, err := store.Publish(ctx, d, col.Slug, colNow.Version); err != nil {
		t.Fatalf("publish again: %v", err)
	}
	listedAgain := func() bool {
		cat, _ := store.Catalog(ctx)
		for _, s := range cat.Sets {
			if s.Slug == pack.Slug {
				return true
			}
		}
		return false
	}
	itemStatus := func(slug string) string {
		var st string
		_ = pool.QueryRow(ctx, `SELECT status FROM cosmetics.items WHERE slug = $1`, slug).Scan(&st)
		return st
	}
	if !listedAgain() || packNow().Status != "PUBLISHED" || itemStatus(frame.Slug) != "PUBLISHED" {
		t.Fatalf("republished: listed=%v pack=%s item=%s", listedAgain(), packNow().Status, itemStatus(frame.Slug))
	}

	// Unpublishing a published pack takes it and its own items off the Shop; owners keep them.
	if _, err := store.UnpublishSet(ctx, d, pack.Slug, packNow().Version); err != nil {
		t.Fatal(err)
	}
	if listedAgain() || itemStatus(frame.Slug) != "RETIRED" {
		t.Fatalf("unpublished: listed=%v item=%s", listedAgain(), itemStatus(frame.Slug))
	}
	ws, _ = store.Workspace(ctx)
	for _, c := range ws.Collections {
		if c.Slug == col.Slug && c.Status != "DRAFT" {
			t.Fatalf("collection without published packs: %s", c.Status)
		}
	}
	if _, err := store.UnpublishSet(ctx, uuid.New(), "nope-"+pack.Slug, 1); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("unknown pack: %v", err)
	}
}
