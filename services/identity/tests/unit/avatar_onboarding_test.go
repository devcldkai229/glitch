package unit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/devcldkai229/glitch/services/identity/internal/application/avatar"
	"github.com/devcldkai229/glitch/services/identity/internal/application/completeonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/getonboarding"
	"github.com/devcldkai229/glitch/services/identity/internal/application/interests"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/google/uuid"
)

func TestValidDiceBearAllowlist(t *testing.T) {
	t.Parallel()
	if !userprofile.ValidDiceBear("critters", "aurora") {
		t.Fatal("expected allowlisted pair")
	}
	if userprofile.ValidDiceBear("avataaars", "aurora") {
		t.Fatal("style must be critters")
	}
	if userprofile.ValidDiceBear("critters", "not-a-seed") {
		t.Fatal("seed must be curated")
	}
}

func TestDiceBearHandler_RejectsUnknownSeed(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	h := &avatar.DiceBearHandler{Profiles: repo}
	_, err := h.Handle(context.Background(), avatar.DiceBearInput{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
		Style: "critters", Seed: "evil",
	})
	if err != avatar.ErrInvalidInput {
		t.Fatalf("err=%v", err)
	}
}

func TestDiceBearHandler_ClearsObjectKey(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	p := putProfile(repo, "sub-1", "alice")
	key := "avatars/" + p.ID.String() + "/x.png"
	p.AvatarKind = userprofile.AvatarKindObject
	p.AvatarObjectKey = &key
	p.AvatarStyle = nil
	p.AvatarSeed = nil
	_ = repo.Update(context.Background(), p)

	h := &avatar.DiceBearHandler{Profiles: repo}
	out, err := h.Handle(context.Background(), avatar.DiceBearInput{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
		Style: "critters", Seed: "nexus",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.AvatarKind != userprofile.AvatarKindDicebear || out.AvatarObjectKey != nil {
		t.Fatalf("kind=%s key=%v", out.AvatarKind, out.AvatarObjectKey)
	}
}

func TestPutInterests_MaxExceeded(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	catalog := map[string]userprofile.TopicCatalogEntry{}
	keys := make([]string, 0, interests.MaxExplicitInterests+1)
	for i := 0; i < interests.MaxExplicitInterests+1; i++ {
		k := "t" + string(rune('a'+i%26)) + uuid.Must(uuid.NewV7()).String()[:8]
		catalog[k] = userprofile.TopicCatalogEntry{TopicKey: k, Label: k, Active: true}
		keys = append(keys, k)
	}
	ir := &memInterestRepo{catalog: catalog, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}
	h := &interests.PutHandler{Profiles: repo, Interests: ir}
	_, err := h.Handle(context.Background(), interests.PutInput{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1", TopicKeys: keys,
	})
	if err != interests.ErrInvalidInput {
		t.Fatalf("err=%v", err)
	}
}

func TestCompleteOnboarding_RequiresAvatar(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	p := putProfile(repo, "sub-1", "alice")
	p.AvatarKind = userprofile.AvatarKindNone
	p.AvatarStyle = nil
	p.AvatarSeed = nil
	_ = repo.Update(context.Background(), p)

	h := &completeonboarding.Handler{Repo: repo}
	_, err := h.Handle(context.Background(), completeonboarding.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
	})
	if err != completeonboarding.ErrIncomplete {
		t.Fatalf("err=%v", err)
	}
}

func TestGetOnboarding_DerivedSteps(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	p := putProfile(repo, "sub-1", "alice")
	ir := &memInterestRepo{
		catalog: map[string]userprofile.TopicCatalogEntry{"tech": {TopicKey: "tech", Active: true}},
		byUser:  map[uuid.UUID][]userprofile.TopicInterest{},
	}
	h := &getonboarding.Handler{Profiles: repo, Interests: ir}
	out, err := h.Handle(context.Background(), getonboarding.Input{
		Issuer: "https://cognito-idp.example.com/pool", Subject: "sub-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Steps.Profile || !out.Steps.Avatar || out.Steps.Interests {
		t.Fatalf("steps=%+v", out.Steps)
	}
	if !out.CanComplete {
		t.Fatal("can_complete expected true")
	}
	_ = p
}

func TestHTTP_GetOnboardingAndDiceBear(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	ir := &memInterestRepo{catalog: map[string]userprofile.TopicCatalogEntry{}, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}
	mux := onboardingMux(repo, ir)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/me/onboarding", nil)
	req.Header.Set("Authorization", "Bearer tok")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	if body["can_complete"] != true {
		t.Fatalf("body=%v", body)
	}

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/me/avatar/dicebear", strings.NewReader(`{"style":"critters","seed":"flux"}`))
	req.Header.Set("Authorization", "Bearer tok")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("dicebear status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestHTTP_PutInterestsMax(t *testing.T) {
	t.Parallel()
	repo := &memProfileRepo{byOIDC: map[string]userprofile.Profile{}}
	putProfile(repo, "sub-1", "alice")
	catalog := map[string]userprofile.TopicCatalogEntry{}
	keys := make([]string, 0, 21)
	for i := 0; i < 21; i++ {
		k := uuid.Must(uuid.NewV7()).String()
		catalog[k] = userprofile.TopicCatalogEntry{TopicKey: k, Label: k, Active: true}
		keys = append(keys, k)
	}
	ir := &memInterestRepo{catalog: catalog, byUser: map[uuid.UUID][]userprofile.TopicInterest{}}
	payload, _ := json.Marshal(map[string]any{"topic_keys": keys})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/me/interests", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer tok")
	onboardingMux(repo, ir).ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestLooksLikePNG_DecodeConfig(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 2 {
		t.Fatalf("w=%d", cfg.Width)
	}
}
