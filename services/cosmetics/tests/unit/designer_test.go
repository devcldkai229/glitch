package unit_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"testing"

	app "github.com/devcldkai229/glitch/services/cosmetics/internal/application/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/application/designer"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"
)

func TestRenderSpecDesignerFields(t *testing.T) {
	t.Parallel()
	off := [2]float64{0.25, -0.5}
	ok := domain.RenderSpec{Asset: "asset/01a2b3c4-0000-7000-8000-000000000001", Anchor: "bottom", Offset: &off}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	if ids := ok.UploadedAssetIDs(); len(ids) != 1 || ids[0] != "01a2b3c4-0000-7000-8000-000000000001" {
		t.Fatal("asset id")
	}
	far := [2]float64{1.6, 0}
	for _, s := range []domain.RenderSpec{
		{Asset: "asset/not-a-uuid"},
		{Asset: "asset/01A2B3C4-0000-7000-8000-000000000001"},
		{Asset: "pvfx/a/b", Anchor: "middle"},
		{Asset: "pvfx/a/b", Offset: &far},
	} {
		if s.Validate() == nil {
			t.Fatalf("accepted %+v", s)
		}
	}
}

func TestSheetValidation(t *testing.T) {
	t.Parallel()
	good := domain.Sheet{W: 32, H: 32, Pivot: [2]int{16, 30}, Loop: true, Frames: [][3]int{{0, 0, 80}, {32, 0, 80}}}
	if err := domain.ValidateSheet(good, 64, 32); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]domain.Sheet{
		"no frames":      {W: 32, H: 32},
		"outside image":  {W: 32, H: 32, Frames: [][3]int{{40, 0, 80}}},
		"too fast":       {W: 32, H: 32, Frames: [][3]int{{0, 0, 1}}},
		"pivot outside":  {W: 32, H: 32, Pivot: [2]int{40, 0}, Frames: [][3]int{{0, 0, 80}}},
		"frame too wide": {W: 2000, H: 32, Frames: [][3]int{{0, 0, 80}}},
	} {
		if domain.ValidateSheet(s, 64, 32) == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	if domain.ValidateSheet(good, 5000, 32) == nil {
		t.Fatal("oversized image accepted")
	}
}

func TestAssetMetaAndPrice(t *testing.T) {
	t.Parallel()
	if err := (domain.AssetMeta{Name: "Fire", Family: "fire", License: "CC0"}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, m := range []domain.AssetMeta{
		{Name: "", Family: "fire", License: "CC0"},
		{Name: "Fire", Family: "Fire Stuff", License: "CC0"},
		{Name: "Fire", Family: "fire", License: "GPL"},
		{Name: "Fire", Family: "fire", License: "CC-BY"}, // attribution required
	} {
		if m.Validate() == nil {
			t.Fatalf("accepted %+v", m)
		}
	}
	if domain.ValidatePrice(&domain.Price{AmountMinor: 499, Currency: "USD"}) != nil || domain.ValidatePrice(nil) != nil {
		t.Fatal("valid price refused")
	}
	for _, p := range []*domain.Price{{AmountMinor: -1, Currency: "USD"}, {AmountMinor: 100, Currency: "EUR"}, {AmountMinor: domain.MaxPriceMinor + 1, Currency: "USD"}} {
		if domain.ValidatePrice(p) == nil {
			t.Fatalf("accepted price %+v", p)
		}
	}
	var none *domain.Price
	if none.Priced() || (&domain.Price{Currency: "USD"}).Priced() || !(&domain.Price{AmountMinor: 1, Currency: "USD"}).Priced() {
		t.Fatal("Priced")
	}
}

func TestPackRules(t *testing.T) {
	t.Parallel()
	items := map[string]domain.Item{
		"frame": {Slug: "frame", Kind: domain.KindAvatarDecoration, Slots: []string{"avatar.frame"}, Status: "DRAFT"},
		"plate": {Slug: "plate", Kind: domain.KindNameplate, Slots: []string{"nameplate.base"}, Status: "PUBLISHED"},
		"old":   {Slug: "old", Kind: domain.KindNameplate, Slots: []string{"nameplate.base"}, Status: "RETIRED"},
		"enter": {Slug: "enter", Kind: domain.KindCommunityEntrance, Slots: []string{"community.entrance"}, Status: "DRAFT"},
		"mine":  {Slug: "mine", Kind: domain.KindNameplate, Slots: []string{"nameplate.base"}, Status: "RETIRED", Designer: true},
	}
	if err := domain.ValidatePack(map[string]string{"avatar.frame": "frame", "nameplate.base": "plate", "community.entrance": "enter"}, items); err != nil {
		t.Fatal(err)
	}
	// A designer item an unpublished pack took off sale may go back into a pack.
	if err := domain.ValidatePack(map[string]string{"avatar.frame": "frame", "nameplate.base": "mine", "community.entrance": "enter"}, items); err != nil {
		t.Fatalf("designer item off sale: %v", err)
	}
	if domain.ValidatePack(map[string]string{"avatar.frame": "frame", "nameplate.base": "plate"}, items) == nil {
		t.Fatal("pack without an entrance effect accepted")
	}
	for name, slots := range map[string]map[string]string{
		"one slot":     {"avatar.frame": "frame"},
		"wrong slot":   {"avatar.aura": "plate", "avatar.frame": "frame"},
		"unknown item": {"avatar.frame": "frame", "nameplate.base": "nope"},
		"retired item": {"avatar.frame": "frame", "nameplate.base": "old"},
		"unknown slot": {"avatar.frame": "frame", "hat": "plate"},
	} {
		if domain.ValidatePack(slots, items) == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

// --- designer fakes ---------------------------------------------------------

type designerStore struct {
	ports.DesignerStore
	designers map[uuid.UUID]bool
	assets    []ports.Asset
	published bool
}

func (s *designerStore) IsDesigner(_ context.Context, id uuid.UUID) (bool, error) {
	return s.designers[id], nil
}
func (s *designerStore) CreateAsset(_ context.Context, a ports.Asset) (ports.Asset, bool, error) {
	a.ID = uuid.New()
	s.assets = append(s.assets, a)
	return a, true, nil
}
func (s *designerStore) Asset(_ context.Context, id uuid.UUID) (ports.Asset, error) {
	for _, a := range s.assets {
		if a.ID == id {
			return a, nil
		}
	}
	return ports.Asset{}, ports.ErrNotFound
}
func (s *designerStore) AssetPublished(context.Context, uuid.UUID) (bool, error) {
	return s.published, nil
}
func (s *designerStore) Workspace(context.Context) (ports.Workspace, error) {
	return ports.Workspace{}, nil
}

type objects struct{ puts map[string][]byte }

func (o *objects) Put(_ context.Context, key, _ string, body []byte) error {
	o.puts[key] = body
	return nil
}
func (o *objects) Get(_ context.Context, key string) (io.ReadCloser, int64, error) {
	b, ok := o.puts[key]
	if !ok {
		return nil, 0, ports.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(b)), int64(len(b)), nil
}

func tinyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDesignerRoleIsRequired(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	someone := uuid.New()
	svc := &designer.Service{Store: &designerStore{designers: map[uuid.UUID]bool{}}, Users: users{someone}, Objects: &objects{puts: map[string][]byte{}}}
	if _, err := svc.Workspace(ctx, "i", "s"); !errors.Is(err, designer.ErrForbidden) {
		t.Fatalf("workspace: %v", err)
	}
	if _, _, err := svc.ImportAsset(ctx, "i", "s", designer.ImportInput{}); !errors.Is(err, designer.ErrForbidden) {
		t.Fatalf("import: %v", err)
	}
	if _, err := svc.Publish(ctx, "i", "s", "dz-abc", 1); !errors.Is(err, designer.ErrForbidden) {
		t.Fatalf("publish: %v", err)
	}
	if _, ok, err := svc.Actor(ctx, "i", "s"); ok || err != nil {
		t.Fatalf("actor: %v %v", ok, err)
	}
}

func TestImportAssetValidatesAndStores(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := uuid.New()
	st := &designerStore{designers: map[uuid.UUID]bool{d: true}}
	obj := &objects{puts: map[string][]byte{}}
	svc := &designer.Service{Store: st, Users: users{d}, Objects: obj}
	meta := domain.AssetMeta{Name: "Spark", Family: "fire", License: "CC0"}
	sheet := domain.Sheet{W: 16, H: 16, Loop: true, Frames: [][3]int{{0, 0, 80}, {16, 0, 80}}}

	if _, _, err := svc.ImportAsset(ctx, "i", "s", designer.ImportInput{Meta: meta, Sheet: sheet, PNG: []byte("GIF89a....")}); !errors.Is(err, designer.ErrInvalidInput) {
		t.Fatalf("non-PNG: %v", err)
	}
	if _, _, err := svc.ImportAsset(ctx, "i", "s", designer.ImportInput{Meta: meta, Sheet: sheet, PNG: tinyPNG(t, 20, 16)}); !errors.Is(err, designer.ErrInvalidInput) {
		t.Fatalf("frames outside the image: %v", err)
	}
	a, created, err := svc.ImportAsset(ctx, "i", "s", designer.ImportInput{Meta: meta, Sheet: sheet, PNG: tinyPNG(t, 32, 16)})
	if err != nil || !created || a.Width != 32 || a.FrameCount != 2 || len(obj.puts) != 1 {
		t.Fatalf("import: %+v %v %v", a, created, err)
	}

	// Another user sees a draft asset only once a published item draws it.
	other := &designer.Service{Store: st, Users: users{uuid.New()}, Objects: obj}
	if _, _, _, err := other.AssetFile(ctx, "i", "s", a.ID, true); !errors.Is(err, designer.ErrNotFound) {
		t.Fatalf("unpublished asset visible: %v", err)
	}
	st.published = true
	_, body, size, err := other.AssetFile(ctx, "i", "s", a.ID, true)
	if err != nil || size == 0 {
		t.Fatalf("published asset: %v", err)
	}
	_ = body.Close()
}

// Catalog store fake for claim rules.
type catalogStore struct {
	ports.Store
	view    ports.CatalogView
	granted []string
}

func (s *catalogStore) Catalog(context.Context) (ports.CatalogView, error) { return s.view, nil }
func (s *catalogStore) GrantLaunchGifts(_ context.Context, _ uuid.UUID, slugs []string) ([]string, error) {
	s.granted = append(s.granted, slugs...)
	return slugs, nil
}

func TestClaimRefusesPricedPacksAndDesignerSingles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := &catalogStore{view: ports.CatalogView{
		Items: []ports.CatalogItem{{Slug: "gift", Origin: "CATALOG"}, {Slug: "dz-a", Origin: "DESIGNER"}, {Slug: "dz-b", Origin: "DESIGNER"}},
		Sets: []ports.CatalogSet{
			{Slug: "dz-paid", Origin: "DESIGNER", Slots: map[string]string{"avatar.frame": "dz-a", "nameplate.base": "dz-b"},
				Price: &domain.Price{AmountMinor: 499, Currency: "USD"}},
			{Slug: "dz-free", Origin: "DESIGNER", Slots: map[string]string{"avatar.frame": "dz-a", "nameplate.base": "dz-b"},
				Price: &domain.Price{AmountMinor: 0, Currency: "USD"}},
		},
	}}
	svc := &app.Service{Store: st, Users: users{uuid.New()}}
	if _, err := svc.Claim(ctx, "i", "s", []string{"dz-a"}, ""); !errors.Is(err, app.ErrNotForSale) {
		t.Fatalf("designer single: %v", err)
	}
	if _, err := svc.Claim(ctx, "i", "s", nil, "dz-paid"); !errors.Is(err, app.ErrNotForSale) {
		t.Fatalf("priced pack: %v", err)
	}
	if got, err := svc.Claim(ctx, "i", "s", nil, "dz-free"); err != nil || len(got) != 2 {
		t.Fatalf("free pack: %v %v", got, err)
	}
	if _, err := svc.Claim(ctx, "i", "s", []string{"gift"}, ""); err != nil {
		t.Fatalf("catalog gift: %v", err)
	}
}

func TestPremiumEntranceRules(t *testing.T) {
	t.Parallel()
	spec := domain.RenderSpec{Asset: "pvfx/fire/phoenix-burst", Shake: "strong", Cinematic: true}
	if err := spec.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := domain.ValidatePremium("community.entrance", "LEGENDARY", spec); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(domain.ValidatePremium("community.entrance", "EPIC", spec), domain.ErrPremiumNotAllowed) {
		t.Fatal("premium on an epic entrance accepted")
	}
	if !errors.Is(domain.ValidatePremium("avatar.frame", "LEGENDARY", domain.RenderSpec{Asset: "pvfx/a/b", Cinematic: true}), domain.ErrPremiumNotAllowed) {
		t.Fatal("cinematic on an avatar frame accepted")
	}
	if (domain.RenderSpec{Asset: "pvfx/a/b", Shake: "earthquake"}).Validate() == nil {
		t.Fatal("unknown shake accepted")
	}
}

func TestSceneLayers(t *testing.T) {
	t.Parallel()
	good := domain.RenderSpec{Scene: []domain.SceneLayer{
		{Type: "glow", X: 0.5, Y: 0.2, W: 0.8, Colors: []string{"#fde68a"}, Blend: "screen", Anim: "pulse", Opacity: 0.7},
		{Type: "vignette", X: 0.5, Y: 0.5, Softness: 0.6, Colors: []string{"#000000"}},
		{Type: "sprite", Asset: "asset/01a2b3c4-0000-7000-8000-000000000001", X: -0.3, Y: 1.4, Scale: 2, Z: "back",
			Motion: &domain.Motion{From: [2]float64{-0.3, 1.4}, To: [2]float64{1.2, -0.2}, DurationMS: 4000, Easing: "ease-in-out", Repeat: "pingpong"}},
		{Type: "sparkles", X: 0.5, Y: 0.5, W: 1, H: 1, Count: 40, Anim: "twinkle"},
	}}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	if keys := good.AssetKeys(); len(keys) != 1 || len(good.UploadedAssetIDs()) != 1 {
		t.Fatalf("asset keys %v", keys)
	}
	off := [2]float64{1.2, -1.4}
	if err := (domain.RenderSpec{Asset: "pvfx/a/b", Offset: &off}).Validate(); err != nil {
		t.Fatalf("offset up to ±1.5: %v", err)
	}
	bad := []domain.SceneLayer{
		{Type: "iframe", X: 0.5, Y: 0.5},
		{Type: "glow", Asset: "pvfx/a/b", X: 0.5, Y: 0.5},
		{Type: "sprite", Asset: "https://evil/x.png", X: 0.5, Y: 0.5},
		{Type: "glow", X: 3, Y: 0.5},
		{Type: "glow", X: 0.5, Y: 0.5, Blend: "difference;background:url(x)"},
		{Type: "glow", X: 0.5, Y: 0.5, Colors: []string{"red"}},
		{Type: "sparkles", X: 0.5, Y: 0.5, Count: 500},
		{Type: "glow", X: 0.5, Y: 0.5, Motion: &domain.Motion{To: [2]float64{0.5, 0.5}, DurationMS: 50}},
	}
	for i, l := range bad {
		if (domain.RenderSpec{Scene: []domain.SceneLayer{l}}).Validate() == nil {
			t.Fatalf("bad layer %d accepted", i)
		}
	}
	if (domain.RenderSpec{}).Validate() == nil {
		t.Fatal("empty spec accepted")
	}
	many := make([]domain.SceneLayer, domain.MaxSceneLayers+1)
	for i := range many {
		many[i] = domain.SceneLayer{Type: "glow", X: 0.5, Y: 0.5}
	}
	if (domain.RenderSpec{Scene: many}).Validate() == nil {
		t.Fatal("too many layers accepted")
	}
}
