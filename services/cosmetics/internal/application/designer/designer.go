// Package designer holds the Designer Studio use cases (GL-ADR-035): the
// designer role check, asset import into the library, designer items,
// collections and priced packs, and publish / retire. Every use case resolves
// the actor from the verified token and requires an active designer grant.
package designer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"strings"

	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Errors mapped by the HTTP adapter.
var (
	ErrInvalidInput = errors.New("designer: invalid input")
	ErrForbidden    = errors.New("designer: not a designer")
	ErrNotFound     = errors.New("designer: not found")
	ErrConflict     = errors.New("designer: version conflict")
	ErrInactive     = errors.New("designer: inactive account")
	ErrUnavailable  = errors.New("designer: unavailable")
)

// Limits.
const (
	DefaultAssetPage = 60
	MaxAssetPage     = 120
)

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// Service wires the ports.
type Service struct {
	Store   ports.DesignerStore
	Users   ports.UserResolver
	Objects ports.ObjectStore // nil: uploads are off (S3 not configured)
	// Video turns transparent WebM uploads into gift variants (nil: video gifts are off).
	Video ports.VideoTranscoder
	// CatalogChanged is called after a publish or retire (drops the catalog cache).
	CatalogChanged func()
}

// Actor resolves the caller and reports whether they are a designer.
func (s *Service) Actor(ctx context.Context, issuer, subject string) (uuid.UUID, bool, error) {
	uid, err := s.Users.Resolve(ctx, issuer, subject)
	switch {
	case errors.Is(err, ports.ErrInactive):
		return uuid.Nil, false, ErrInactive
	case err != nil:
		return uuid.Nil, false, ErrUnavailable
	}
	ok, err := s.Store.IsDesigner(ctx, uid)
	if err != nil {
		return uuid.Nil, false, ErrUnavailable
	}
	return uid, ok, nil
}

func (s *Service) designer(ctx context.Context, issuer, subject string) (uuid.UUID, error) {
	uid, ok, err := s.Actor(ctx, issuer, subject)
	if err != nil {
		return uuid.Nil, err
	}
	if !ok {
		return uuid.Nil, ErrForbidden
	}
	return uid, nil
}

// mapErr turns store and domain errors into use-case errors.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ports.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, ports.ErrConflict):
		return ErrConflict
	case errors.Is(err, domain.ErrInvalidDesign), errors.Is(err, domain.ErrInvalidSpec), errors.Is(err, domain.ErrPremiumNotAllowed),
		errors.Is(err, ports.ErrInvalid):
		return fmt.Errorf("%w: %s", ErrInvalidInput, reason(err))
	}
	return err
}

// reason keeps the human part of a validation error (never SQL text).
func reason(err error) string {
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 {
		return msg[i+2:]
	}
	return msg
}

// ---- assets ----

// ImportInput is one uploaded sprite sheet.
type ImportInput struct {
	Meta  domain.AssetMeta
	Sheet domain.Sheet
	PNG   []byte
}

// ImportAsset validates the PNG and its frame manifest, stores the bytes
// (content addressed) and registers the asset. Re-importing the same sheet
// returns the existing asset (created=false).
func (s *Service) ImportAsset(ctx context.Context, issuer, subject string, in ImportInput) (ports.Asset, bool, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.Asset{}, false, err
	}
	if s.Objects == nil {
		return ports.Asset{}, false, ErrUnavailable
	}
	if err := in.Meta.Validate(); err != nil {
		return ports.Asset{}, false, mapErr(err)
	}
	if len(in.PNG) == 0 || len(in.PNG) > domain.MaxAssetBytes || !bytes.HasPrefix(in.PNG, pngMagic) {
		return ports.Asset{}, false, fmt.Errorf("%w: the sheet must be a PNG of at most 4 MB", ErrInvalidInput)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(in.PNG))
	if err != nil {
		return ports.Asset{}, false, fmt.Errorf("%w: the PNG could not be read", ErrInvalidInput)
	}
	if err := domain.ValidateSheet(in.Sheet, cfg.Width, cfg.Height); err != nil {
		return ports.Asset{}, false, mapErr(err)
	}
	sheetJSON, _ := json.Marshal(in.Sheet)
	pngSum := sha256.Sum256(in.PNG)
	content := sha256.New()
	content.Write(pngSum[:])
	content.Write(sheetJSON)
	key := "cosmetics/assets/" + hex.EncodeToString(pngSum[:]) + ".png"
	// Upload before the row exists: an orphan object is harmless (content
	// addressed); a row without bytes is not. No transaction spans the S3 call.
	if err := s.Objects.Put(ctx, key, "image/png", in.PNG); err != nil {
		return ports.Asset{}, false, ErrUnavailable
	}
	a, created, err := s.Store.CreateAsset(ctx, ports.Asset{
		OwnerID: uid, Name: strings.TrimSpace(in.Meta.Name), Family: in.Meta.Family, PNGSHA256: pngSum[:], ContentHash: content.Sum(nil),
		ObjectKey: key, Bytes: int64(len(in.PNG)), Width: cfg.Width, Height: cfg.Height, FrameW: in.Sheet.W, FrameH: in.Sheet.H,
		FrameCount: len(in.Sheet.Frames), Loop: in.Sheet.Loop, Sheet: sheetJSON, SourcePath: in.Meta.SourcePath,
		License: in.Meta.License, Attribution: strings.TrimSpace(in.Meta.Attribution),
	})
	return a, created, mapErr(err)
}

// Assets pages the library (designers only).
func (s *Service) Assets(ctx context.Context, issuer, subject string, q ports.AssetQuery) ([]ports.Asset, error) {
	if _, err := s.designer(ctx, issuer, subject); err != nil {
		return nil, err
	}
	if q.Limit <= 0 {
		q.Limit = DefaultAssetPage
	}
	if q.Limit > MaxAssetPage {
		q.Limit = MaxAssetPage
	}
	q.Search = strings.TrimSpace(q.Search)
	if len(q.Search) > 80 {
		return nil, ErrInvalidInput
	}
	return s.Store.Assets(ctx, q)
}

// AssetFile returns an asset's sheet manifest and, when withPNG, its bytes.
// Visible to designers, and to any active user once a published item draws
// it; otherwise not found (drafts stay hidden).
func (s *Service) AssetFile(ctx context.Context, issuer, subject string, id uuid.UUID, withPNG bool) (ports.Asset, io.ReadCloser, int64, error) {
	_, isDesigner, err := s.Actor(ctx, issuer, subject)
	if err != nil {
		return ports.Asset{}, nil, 0, err
	}
	a, err := s.Store.Asset(ctx, id)
	if err != nil {
		return ports.Asset{}, nil, 0, mapErr(err)
	}
	if !isDesigner {
		pub, err := s.Store.AssetPublished(ctx, id)
		if err != nil {
			return ports.Asset{}, nil, 0, ErrUnavailable
		}
		if !pub {
			return ports.Asset{}, nil, 0, ErrNotFound
		}
	}
	if !withPNG {
		return a, nil, 0, nil
	}
	if s.Objects == nil {
		return ports.Asset{}, nil, 0, ErrUnavailable
	}
	body, size, err := s.Objects.Get(ctx, a.ObjectKey)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.Asset{}, nil, 0, ErrNotFound
	}
	if err != nil {
		return ports.Asset{}, nil, 0, ErrUnavailable
	}
	return a, body, size, nil
}

// ---- workspace ----

// Workspace returns every designer collection, item and pack.
func (s *Service) Workspace(ctx context.Context, issuer, subject string) (ports.Workspace, error) {
	if _, err := s.designer(ctx, issuer, subject); err != nil {
		return ports.Workspace{}, err
	}
	return s.Store.Workspace(ctx)
}

// SaveItem creates or edits a designer item (one slot, a whitelisted render spec).
func (s *Service) SaveItem(ctx context.Context, issuer, subject string, in ports.ItemInput) (ports.DesignerItem, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.DesignerItem{}, err
	}
	if _, ok := domain.SlotKind[in.Slot]; !ok {
		return ports.DesignerItem{}, fmt.Errorf("%w: unknown slot", ErrInvalidInput)
	}
	if domain.IsAnimationKey(in.Render.Asset) {
		return ports.DesignerItem{}, fmt.Errorf("%w: SVGA and video animations are for Live gifts", ErrInvalidInput)
	}
	if in.Render.Banner != nil {
		return ports.DesignerItem{}, fmt.Errorf("%w: a banner belongs to a LEGENDARY Live gift", ErrInvalidInput)
	}
	if in.Slug != "" && !domain.IsDesignerSlug(in.Slug) {
		return ports.DesignerItem{}, ErrNotFound
	}
	in.NameEN, in.NameVI = strings.TrimSpace(in.NameEN), strings.TrimSpace(in.NameVI)
	for _, err := range []error{domain.ValidateNames(in.NameEN, in.NameVI), domain.ValidateRarity(in.Rarity), in.Render.Validate(),
		domain.ValidatePremium(in.Slot, in.Rarity, in.Render)} {
		if err != nil {
			return ports.DesignerItem{}, mapErr(err)
		}
	}
	it, err := s.Store.SaveItem(ctx, uid, in)
	if err == nil && it.Status != "DRAFT" {
		s.changed()
	}
	return it, mapErr(err)
}

// SaveCollection creates or edits a designer collection (a theme).
func (s *Service) SaveCollection(ctx context.Context, issuer, subject string, in ports.CollectionInput) (ports.DesignerCollection, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.DesignerCollection{}, err
	}
	if in.Slug != "" && !domain.IsDesignerSlug(in.Slug) {
		return ports.DesignerCollection{}, ErrNotFound
	}
	in.NameEN, in.NameVI = strings.TrimSpace(in.NameEN), strings.TrimSpace(in.NameVI)
	in.DescriptionEN, in.DescriptionVI = strings.TrimSpace(in.DescriptionEN), strings.TrimSpace(in.DescriptionVI)
	for _, err := range []error{domain.ValidateNames(in.NameEN, in.NameVI), domain.ValidateDescriptions(in.DescriptionEN, in.DescriptionVI),
		domain.ValidateTheme(in.Theme, in.Colors)} {
		if err != nil {
			return ports.DesignerCollection{}, mapErr(err)
		}
	}
	c, err := s.Store.SaveCollection(ctx, uid, in)
	if err == nil && c.Status != "DRAFT" {
		s.changed()
	}
	return c, mapErr(err)
}

// SaveSet creates or edits a pack with its optional list price.
func (s *Service) SaveSet(ctx context.Context, issuer, subject string, in ports.SetInput) (ports.DesignerSet, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.DesignerSet{}, err
	}
	if (in.Slug != "" && !domain.IsDesignerSlug(in.Slug)) || !domain.IsDesignerSlug(in.Collection) {
		return ports.DesignerSet{}, ErrNotFound
	}
	in.NameEN, in.NameVI = strings.TrimSpace(in.NameEN), strings.TrimSpace(in.NameVI)
	in.DescriptionEN, in.DescriptionVI = strings.TrimSpace(in.DescriptionEN), strings.TrimSpace(in.DescriptionVI)
	for _, err := range []error{domain.ValidateNames(in.NameEN, in.NameVI), domain.ValidateDescriptions(in.DescriptionEN, in.DescriptionVI),
		domain.ValidatePrice(in.Price)} {
		if err != nil {
			return ports.DesignerSet{}, mapErr(err)
		}
	}
	if len(in.Slots) < 2 || len(in.Slots) > domain.MaxPackSlots {
		return ports.DesignerSet{}, fmt.Errorf("%w: a pack holds 2..%d effects", ErrInvalidInput, domain.MaxPackSlots)
	}
	set, err := s.Store.SaveSet(ctx, uid, in)
	if err == nil && set.Status != "DRAFT" {
		s.changed()
	}
	return set, mapErr(err)
}

// Publish makes a collection and its packs visible in the Shop.
func (s *Service) Publish(ctx context.Context, issuer, subject, collection string, expected int64) (ports.PublishResult, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.PublishResult{}, err
	}
	if !domain.IsDesignerSlug(collection) {
		return ports.PublishResult{}, ErrNotFound
	}
	res, err := s.Store.Publish(ctx, uid, collection, expected)
	if err == nil {
		s.changed()
	}
	return res, mapErr(err)
}

// Retire stops offering a collection; owners keep what they have.
func (s *Service) Retire(ctx context.Context, issuer, subject, collection string, expected int64) error {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return err
	}
	if !domain.IsDesignerSlug(collection) {
		return ErrNotFound
	}
	err = s.Store.Retire(ctx, uid, collection, expected)
	if err == nil {
		s.changed()
	}
	return mapErr(err)
}

// UnpublishSet takes one pack off the Shop and back to a draft for editing.
func (s *Service) UnpublishSet(ctx context.Context, issuer, subject, set string, expected int64) (ports.DesignerSet, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.DesignerSet{}, err
	}
	if !domain.IsDesignerSlug(set) {
		return ports.DesignerSet{}, ErrNotFound
	}
	out, err := s.Store.UnpublishSet(ctx, uid, set, expected)
	if err == nil {
		s.changed()
	}
	return out, mapErr(err)
}

func (s *Service) changed() {
	if s.CatalogChanged != nil {
		s.CatalogChanged()
	}
}

// ---- SVGA animations (Live gift effects) ----

// AnimationInput is one uploaded .svga file.
type AnimationInput struct {
	Name, License, Attribution string
	Data                       []byte
}

// ImportAnimation checks an SVGA 2.x file (structure, size, PNG frames),
// stores it content addressed and registers it. The same bytes return the
// existing animation (created=false).
func (s *Service) ImportAnimation(ctx context.Context, issuer, subject string, in AnimationInput) (ports.Animation, bool, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.Animation{}, false, err
	}
	if s.Objects == nil {
		return ports.Animation{}, false, ErrUnavailable
	}
	in.Name, in.Attribution = strings.TrimSpace(in.Name), strings.TrimSpace(in.Attribution)
	if err := domain.ValidateNames(in.Name, in.Name); err != nil {
		return ports.Animation{}, false, mapErr(err)
	}
	if !domain.Licenses[in.License] {
		return ports.Animation{}, false, fmt.Errorf("%w: license must be one of CC0, CC-BY, OWN, LICENSED", ErrInvalidInput)
	}
	if (in.License == "CC-BY" || in.License == "LICENSED") && in.Attribution == "" {
		return ports.Animation{}, false, fmt.Errorf("%w: attribution is required for %s", ErrInvalidInput, in.License)
	}
	// The frame player has no audio: keep each sound as its own MP3 (timed on
	// the movie) and store a frame-only copy of the movie.
	sounds, err := domain.ExtractSVGAAudio(in.Data)
	if err != nil {
		return ports.Animation{}, false, fmt.Errorf("%w: %s", ErrInvalidInput, reason(err))
	}
	data, info, err := domain.SanitizeSVGA(in.Data)
	if err != nil {
		return ports.Animation{}, false, fmt.Errorf("%w: %s", ErrInvalidInput, reason(err))
	}
	in.Data = data
	sum := sha256.Sum256(in.Data)
	base := "cosmetics/animations/" + hex.EncodeToString(sum[:])
	objectName := base + ".svga"
	// Bytes first (content addressed, an orphan is harmless), then the row.
	if err := s.Objects.Put(ctx, objectName, "application/octet-stream", in.Data); err != nil {
		return ports.Animation{}, false, ErrUnavailable
	}
	audio := make([]ports.AnimationAudio, 0, len(sounds))
	for i, snd := range sounds {
		name := fmt.Sprintf("%s-a%d.mp3", base, i)
		if err := s.Objects.Put(ctx, name, "audio/mpeg", snd.Data); err != nil {
			return ports.Animation{}, false, ErrUnavailable
		}
		audio = append(audio, ports.AnimationAudio{N: i, StartMs: snd.StartFrame * 1000 / max(info.FPS, 1), OffsetMs: snd.OffsetMs,
			Bytes: int64(len(snd.Data)), ObjectKey: name})
	}
	a, created, err := s.Store.CreateAnimation(ctx, ports.Animation{
		OwnerID: uid, Name: in.Name, Format: "SVGA", SHA256: sum[:], ObjectKey: objectName, Bytes: int64(len(in.Data)),
		Width: info.Width, Height: info.Height, FPS: info.FPS, Frames: info.Frames, HasAudio: len(audio) > 0,
		License: in.License, Attribution: in.Attribution, Audio: audio,
	})
	// Re-uploading a movie stored before sounds were kept fills them in.
	if err == nil && !created && len(a.Audio) == 0 && len(audio) > 0 {
		a, err = s.Store.SetAnimationAudio(ctx, a.ID, audio)
	}
	return a, created, mapErr(err)
}

// ImportVideo checks a transparent WebM (VP8/VP9 with alpha, <= 15 s),
// makes the variants Live players need (540x960 VP9+alpha WebM, stacked
// H.264 MP4, poster), stores them content addressed by the original and
// registers a VIDEO animation (render key "video/<id>"). The same file
// returns the existing animation (created=false).
func (s *Service) ImportVideo(ctx context.Context, issuer, subject string, in AnimationInput) (ports.Animation, bool, error) {
	uid, err := s.designer(ctx, issuer, subject)
	if err != nil {
		return ports.Animation{}, false, err
	}
	if s.Objects == nil || s.Video == nil {
		return ports.Animation{}, false, ErrUnavailable
	}
	in.Name, in.Attribution = strings.TrimSpace(in.Name), strings.TrimSpace(in.Attribution)
	if err := domain.ValidateNames(in.Name, in.Name); err != nil {
		return ports.Animation{}, false, mapErr(err)
	}
	if !domain.Licenses[in.License] {
		return ports.Animation{}, false, fmt.Errorf("%w: license must be one of CC0, CC-BY, OWN, LICENSED", ErrInvalidInput)
	}
	if (in.License == "CC-BY" || in.License == "LICENSED") && in.Attribution == "" {
		return ports.Animation{}, false, fmt.Errorf("%w: attribution is required for %s", ErrInvalidInput, in.License)
	}
	if len(in.Data) == 0 || len(in.Data) > domain.MaxVideoUploadBytes {
		return ports.Animation{}, false, fmt.Errorf("%w: the video must be at most %d MB", ErrInvalidInput, domain.MaxVideoUploadBytes>>20)
	}
	sum := sha256.Sum256(in.Data)
	prev, err := s.Store.AnimationBySHA(ctx, sum[:])
	if err == nil && (prev.Format != "VIDEO" || prev.Variants["enc"] == domain.VideoEncoder) {
		return prev, false, nil // same upload as before: nothing to transcode
	}
	known := err == nil // stored with older encoder settings: re-encode in place
	v, err := s.Video.Transcode(ctx, in.Data)
	if errors.Is(err, domain.ErrInvalidVideo) {
		return ports.Animation{}, false, fmt.Errorf("%w: %s", ErrInvalidInput, reason(err))
	}
	if err != nil {
		obs.Logf(ctx, "designer: video transcode: %v", err)
		return ports.Animation{}, false, ErrUnavailable
	}
	base := "cosmetics/animations/" + hex.EncodeToString(sum[:])
	for _, o := range []struct {
		key, typ string
		body     []byte
	}{{base + ".webm", "video/webm", v.WebM}, {base + "-alpha.mp4", "video/mp4", v.MP4}, {base + "-poster.png", "image/png", v.Poster}} {
		if err := s.Objects.Put(ctx, o.key, o.typ, o.body); err != nil {
			return ports.Animation{}, false, ErrUnavailable
		}
	}
	variants := map[string]any{"mp4": base + "-alpha.mp4", "poster": base + "-poster.png", "duration_ms": v.DurationMs, "enc": domain.VideoEncoder}
	if known {
		a, err := s.Store.SetVideoVariants(ctx, prev.ID, int64(len(v.WebM)), variants)
		return a, false, mapErr(err)
	}
	a, created, err := s.Store.CreateAnimation(ctx, ports.Animation{
		OwnerID: uid, Name: in.Name, Format: "VIDEO", SHA256: sum[:], ObjectKey: base + ".webm", Bytes: int64(len(v.WebM)),
		Width: v.Width, Height: v.Height, FPS: max(v.FPS, 1), Frames: v.Frames, HasAudio: v.HasAudio,
		License: in.License, Attribution: in.Attribution, Variants: variants,
	})
	return a, created, mapErr(err)
}

// VideoFiles names the stored file of a VIDEO animation a player may ask for.
var VideoFiles = map[string]string{"movie.webm": "video/webm", "alpha.mp4": "video/mp4", "poster.png": "image/png"}

// AnimationVariant streams one stored file of an animation ("movie.webm",
// "alpha.mp4", "poster.png" of a VIDEO), with the same visibility as the movie.
func (s *Service) AnimationVariant(ctx context.Context, issuer, subject string, id uuid.UUID, name string) (ports.Animation, io.ReadCloser, int64, error) {
	if _, ok := VideoFiles[name]; !ok {
		return ports.Animation{}, nil, 0, ErrNotFound
	}
	a, err := s.visibleAnimation(ctx, issuer, subject, id)
	if err != nil {
		return ports.Animation{}, nil, 0, err
	}
	if a.Format != "VIDEO" {
		return ports.Animation{}, nil, 0, ErrNotFound
	}
	key := a.ObjectKey
	switch name {
	case "alpha.mp4":
		key, _ = a.Variants["mp4"].(string)
	case "poster.png":
		key, _ = a.Variants["poster"].(string)
	}
	if key == "" || s.Objects == nil {
		return ports.Animation{}, nil, 0, ErrUnavailable
	}
	body, size, err := s.Objects.Get(ctx, key)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.Animation{}, nil, 0, ErrNotFound
	}
	if err != nil {
		return ports.Animation{}, nil, 0, ErrUnavailable
	}
	return a, body, size, nil
}

// Animations lists the SVGA library (designers only).
func (s *Service) Animations(ctx context.Context, issuer, subject string) ([]ports.Animation, error) {
	if _, err := s.designer(ctx, issuer, subject); err != nil {
		return nil, err
	}
	as, err := s.Store.Animations(ctx, 200)
	return as, mapErr(err)
}

// AnimationMeta returns an animation's public metadata (same visibility as its file).
func (s *Service) AnimationMeta(ctx context.Context, issuer, subject string, id uuid.UUID) (ports.Animation, error) {
	a, err := s.visibleAnimation(ctx, issuer, subject, id)
	return a, err
}

// AnimationAudio streams sound n of an animation (same visibility as its file).
func (s *Service) AnimationAudio(ctx context.Context, issuer, subject string, id uuid.UUID, n int) (ports.Animation, io.ReadCloser, int64, error) {
	a, err := s.visibleAnimation(ctx, issuer, subject, id)
	if err != nil {
		return a, nil, 0, err
	}
	if n < 0 || n >= len(a.Audio) {
		return a, nil, 0, ErrNotFound
	}
	if s.Objects == nil {
		return a, nil, 0, ErrUnavailable
	}
	body, size, err := s.Objects.Get(ctx, a.Audio[n].ObjectKey)
	if errors.Is(err, ports.ErrNotFound) {
		return a, nil, 0, ErrNotFound
	}
	if err != nil {
		return a, nil, 0, ErrUnavailable
	}
	return a, body, size, nil
}

func (s *Service) visibleAnimation(ctx context.Context, issuer, subject string, id uuid.UUID) (ports.Animation, error) {
	_, isDesigner, err := s.Actor(ctx, issuer, subject)
	if err != nil {
		return ports.Animation{}, err
	}
	a, err := s.Store.Animation(ctx, id)
	if err != nil {
		return ports.Animation{}, mapErr(err)
	}
	if !isDesigner {
		pub, err := s.Store.AnimationPublished(ctx, id)
		if err != nil {
			return ports.Animation{}, ErrUnavailable
		}
		if !pub {
			return ports.Animation{}, ErrNotFound
		}
	}
	return a, nil
}

// AnimationFile streams an SVGA: designers always; anyone else once a
// published item draws it (a sent gift, the gift tray).
func (s *Service) AnimationFile(ctx context.Context, issuer, subject string, id uuid.UUID) (ports.Animation, io.ReadCloser, int64, error) {
	_, isDesigner, err := s.Actor(ctx, issuer, subject)
	if err != nil {
		return ports.Animation{}, nil, 0, err
	}
	a, err := s.Store.Animation(ctx, id)
	if err != nil {
		return ports.Animation{}, nil, 0, mapErr(err)
	}
	if !isDesigner {
		pub, err := s.Store.AnimationPublished(ctx, id)
		if err != nil {
			return ports.Animation{}, nil, 0, ErrUnavailable
		}
		if !pub {
			return ports.Animation{}, nil, 0, ErrNotFound
		}
	}
	if s.Objects == nil {
		return ports.Animation{}, nil, 0, ErrUnavailable
	}
	body, size, err := s.Objects.Get(ctx, a.ObjectKey)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.Animation{}, nil, 0, ErrNotFound
	}
	if err != nil {
		return ports.Animation{}, nil, 0, ErrUnavailable
	}
	return a, body, size, nil
}
