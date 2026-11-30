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

// TestSVGAAnimations: an SVGA registers once per content; a gift effect may
// draw it only when it is in the library; nobody but designers can load it
// until a published gift uses it; regular cosmetics cannot use SVGA.
func TestSVGAAnimations(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	d := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO cosmetics.designers (user_id, granted_by) VALUES ($1, 'test')`, d); err != nil {
		t.Fatal(err)
	}
	svc := &designer.Service{Store: store, Users: users{d}}

	in := ports.Animation{OwnerID: d, Name: "White pegasus", Format: "SVGA", SHA256: []byte{1, 2, 3}, ObjectKey: "cosmetics/animations/010203.svga",
		Bytes: 5966144, Width: 750, Height: 1624, FPS: 10, Frames: 80, License: "OWN"}
	a, created, err := store.CreateAnimation(ctx, in)
	if err != nil || !created || a.Width != 750 || len(a.Audio) != 0 {
		t.Fatalf("create: %+v %v %v", a, created, err)
	}
	// Sounds stored later (a re-upload) are recorded with their timing.
	withSound, err := store.SetAnimationAudio(ctx, a.ID, []ports.AnimationAudio{
		{N: 0, StartMs: 0, OffsetMs: 0, Bytes: 87977, ObjectKey: "cosmetics/animations/010203-a0.mp3"},
		{N: 1, StartMs: 5100, OffsetMs: 0, Bytes: 55795, ObjectKey: "cosmetics/animations/010203-a1.mp3"},
	})
	if err != nil || !withSound.HasAudio || len(withSound.Audio) != 2 || withSound.Audio[1].StartMs != 5100 {
		t.Fatalf("audio: %+v %v", withSound.Audio, err)
	}
	again, created, err := store.CreateAnimation(ctx, in)
	if err != nil || created || again.ID != a.ID {
		t.Fatalf("same bytes, same animation: %v %v", created, err)
	}
	if list, err := svc.Animations(ctx, "i", "s"); err != nil || len(list) != 1 {
		t.Fatalf("library: %d %v", len(list), err)
	}

	key := "svga/" + a.ID.String()
	if _, err := svc.SaveGiftEffect(ctx, "i", "s", ports.GiftEffectInput{Rarity: "LEGENDARY", NameEN: "Pegasus", NameVI: "Thiên mã",
		Render: domain.RenderSpec{Asset: "svga/" + uuid.NewString()}, Price: 500, Tier: "EPIC"}); !errors.Is(err, designer.ErrInvalidInput) {
		t.Fatalf("unknown animation refused: %v", err)
	}
	g, err := svc.SaveGiftEffect(ctx, "i", "s", ports.GiftEffectInput{Rarity: "LEGENDARY", NameEN: "Pegasus", NameVI: "Thiên mã",
		Render: domain.RenderSpec{Asset: key}, Price: 500, Tier: "EPIC"})
	if err != nil {
		t.Fatalf("svga gift: %v", err)
	}
	if pub, _ := store.AnimationPublished(ctx, a.ID); pub {
		t.Fatal("a draft does not expose the file")
	}
	if _, err := svc.PublishGiftEffect(ctx, "i", "s", g.Slug, g.Version); err != nil {
		t.Fatal(err)
	}
	if pub, _ := store.AnimationPublished(ctx, a.ID); !pub {
		t.Fatal("a published gift exposes its animation to viewers")
	}
	if _, err := svc.SaveItem(ctx, "i", "s", ports.ItemInput{Slot: "avatar.aura", Rarity: "RARE", NameEN: "x", NameVI: "y",
		Render: domain.RenderSpec{Asset: key}}); !errors.Is(err, designer.ErrInvalidInput) {
		t.Fatalf("regular cosmetics cannot draw an SVGA: %v", err)
	}

	// A transparent video gift: VIDEO animation with its variants, drawn as video/<id>.
	vid, created, err := store.CreateAnimation(ctx, ports.Animation{OwnerID: d, Name: "Athena", Format: "VIDEO", SHA256: []byte{7, 7, 7},
		ObjectKey: "cosmetics/animations/070707.webm", Bytes: 1500000, Width: 540, Height: 960, FPS: 30, Frames: 299, HasAudio: true,
		License: "OWN", Variants: map[string]any{"mp4": "cosmetics/animations/070707-alpha.mp4", "poster": "cosmetics/animations/070707-poster.png", "duration_ms": 9969}})
	if err != nil || !created || vid.Format != "VIDEO" || vid.Variants["mp4"] != "cosmetics/animations/070707-alpha.mp4" {
		t.Fatalf("video: %+v %v", vid, err)
	}
	if again, err := store.AnimationBySHA(ctx, []byte{7, 7, 7}); err != nil || again.ID != vid.ID {
		t.Fatalf("by sha: %v", err)
	}
	if _, err := svc.SaveGiftEffect(ctx, "i", "s", ports.GiftEffectInput{Rarity: "LEGENDARY", NameEN: "Athena", NameVI: "Athena",
		Render: domain.RenderSpec{Asset: "svga/" + vid.ID.String()}, Price: 99, Tier: "EPIC"}); !errors.Is(err, designer.ErrInvalidInput) {
		t.Fatalf("an svga key cannot name a video: %v", err)
	}
	vg, err := svc.SaveGiftEffect(ctx, "i", "s", ports.GiftEffectInput{Rarity: "LEGENDARY", NameEN: "Athena", NameVI: "Athena",
		Render: domain.RenderSpec{Asset: "video/" + vid.ID.String()}, Price: 99, Tier: "EPIC"})
	if err != nil {
		t.Fatalf("video gift: %v", err)
	}
	if pub, _ := store.AnimationPublished(ctx, vid.ID); pub {
		t.Fatal("a draft video gift does not expose the files")
	}
	if _, err := svc.PublishGiftEffect(ctx, "i", "s", vg.Slug, vg.Version); err != nil {
		t.Fatal(err)
	}
	if pub, _ := store.AnimationPublished(ctx, vid.ID); !pub {
		t.Fatal("a published video gift exposes its files to viewers")
	}
	if _, err := svc.SaveItem(ctx, "i", "s", ports.ItemInput{Slot: "avatar.aura", Rarity: "RARE", NameEN: "x", NameVI: "y",
		Render: domain.RenderSpec{Asset: "video/" + vid.ID.String()}}); !errors.Is(err, designer.ErrInvalidInput) {
		t.Fatalf("regular cosmetics cannot draw a video: %v", err)
	}
}
