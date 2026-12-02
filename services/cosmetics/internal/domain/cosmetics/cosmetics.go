// Package cosmetics holds the pure rules of profile cosmetics (GL-ADR-034):
// item kinds, equip slots, render-spec validation and loadout changes. No
// I/O, no SQL, no HTTP.
package cosmetics

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
)

// Kinds of cosmetic items.
const (
	KindAvatarDecoration  = "AVATAR_DECORATION"
	KindNameplate         = "NAMEPLATE"
	KindProfileEffect     = "PROFILE_EFFECT"
	KindProfileFrame      = "PROFILE_FRAME"
	KindCommunityEntrance = "COMMUNITY_ENTRANCE"
	KindFirstMessage      = "FIRST_MESSAGE_EFFECT"
	// KindGiftEffect draws a Live gift (GL-ADR-042). Never equipped: no slot.
	KindGiftEffect = "GIFT_EFFECT"
)

// Equip slots. Each slot holds at most one item.
const (
	SlotAvatarFrame   = "avatar.frame"
	SlotAvatarAura    = "avatar.aura"
	SlotNameplate     = "nameplate.base"
	SlotProfileEffect = "profile.effect"
	SlotProfileFrame  = "profile.frame"
	SlotEntrance      = "community.entrance"
	SlotFirstMessage  = "message.first"
)

// SlotKind maps every slot to the only item kind it accepts.
var SlotKind = map[string]string{
	SlotAvatarFrame:   KindAvatarDecoration,
	SlotAvatarAura:    KindAvatarDecoration,
	SlotNameplate:     KindNameplate,
	SlotProfileEffect: KindProfileEffect,
	SlotProfileFrame:  KindProfileFrame,
	SlotEntrance:      KindCommunityEntrance,
	SlotFirstMessage:  KindFirstMessage,
}

// Slots lists the slot keys in display order.
func Slots() []string {
	return []string{SlotAvatarFrame, SlotAvatarAura, SlotNameplate, SlotProfileFrame, SlotProfileEffect, SlotEntrance, SlotFirstMessage}
}

// Rarities, lowest first.
var Rarities = []string{"COMMON", "RARE", "EPIC", "LEGENDARY"}

// RenderSchemaVersion is the render-spec version this service writes.
const RenderSchemaVersion = 1

var (
	// Bundled PVFX sheets (pvfx/<family>/<effect>[@variant]) or a Designer
	// Studio upload (asset/<uuid>), resolved by the client.
	assetKey = regexp.MustCompile(`^(pvfx/[a-z]+/[a-z0-9-]+(@[a-z]+)?|asset/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)
)

// RenderSpec is what a client needs to draw an item. Only whitelisted data:
// an asset key (resolved by the client to a bundled sprite sheet), up to two
// theme colours and bounded numbers. Never URLs, CSS, scripts or shaders.
//
// Anchor and Offset (Designer Studio) place the sprite on its surface: the
// anchor picks a reference point of the host box, the offset moves it by a
// fraction of the box size (-0.5..0.5 on each axis). Both are optional.
type RenderSpec struct {
	Asset  string   `json:"asset"`
	Colors []string `json:"colors,omitempty"`
	Scale  float64  `json:"scale,omitempty"`
	// Rotate turns the main animation (degrees, -360..360; Designer Studio).
	Rotate  float64     `json:"rotate,omitempty"`
	Opacity float64     `json:"opacity,omitempty"`
	Anchor  string      `json:"anchor,omitempty"`
	Offset  *[2]float64 `json:"offset,omitempty"`
	// Premium entrance (GL-ADR-036): a bounded screen shake and a full-screen
	// intro. Only LEGENDARY community-entrance items may carry them.
	Shake     string `json:"shake,omitempty"`
	Cinematic bool   `json:"cinematic,omitempty"`
	// Reveal orders an entrance: "effect_first" plays the effect, then the
	// avatar and name arrive; "avatar_first" shows them, then the effect
	// plays; "" / "together" starts both at once.
	Reveal string `json:"reveal,omitempty"`
	// RevealMs is the designer's gap between the first and the second part
	// of an ordered entrance (0 = automatic, from the effect's length).
	RevealMs int `json:"reveal_ms,omitempty"`
	// Box sizes an SVGA gift on the player: [width, height] as fractions of
	// the player (each 0.05..1.5), stretched freely; offset places its centre.
	Box *[2]float64 `json:"box,omitempty"`
	// Scene (GL-ADR-037): extra layers composed on the same surface.
	Scene []SceneLayer `json:"scene,omitempty"`
	// Banner (LEGENDARY Live gifts): the platform-wide announcement's
	// artwork and layout, designed in Designer Studio.
	Banner *Banner `json:"banner,omitempty"`
}

// Banner lays out a LEGENDARY gift's announcement on every live. Box places
// the banner on the player and Text places the running line in the banner:
// [x, y, w, h], top-left corner and size as fractions (0..1).
type Banner struct {
	// Asset is an uploaded SVGA / WebM animation ("" = the default artwork).
	Asset string     `json:"asset,omitempty"`
	Box   [4]float64 `json:"box"`
	Text  [4]float64 `json:"text"`
	// Font scales the running line (0.5..2, 0 = 1).
	Font float64 `json:"font,omitempty"`
}

// Validate checks a banner layout.
func (b Banner) Validate() error {
	if b.Asset != "" && !IsAnimationKey(b.Asset) {
		return fmt.Errorf("%w: banner asset must be an uploaded animation", ErrInvalidSpec)
	}
	for _, r := range [...][4]float64{b.Box, b.Text} {
		x, y, w, h := r[0], r[1], r[2], r[3]
		if !within(x, 0, 1) || !within(y, 0, 1) || !within(w, 0.05, 1) || !within(h, 0.03, 1) || x+w > 1.001 || y+h > 1.001 {
			return fmt.Errorf("%w: banner box and text must sit inside their area", ErrInvalidSpec)
		}
	}
	if b.Font != 0 && !within(b.Font, 0.5, 2) {
		return fmt.Errorf("%w: banner font must be 0.5..2", ErrInvalidSpec)
	}
	return nil
}

// Box bounds (fractions of the player).
const (
	MinBox = 0.05
	MaxBox = 1.5
)

// MaxRevealMs bounds the entrance gap so it fits the full-screen intro.
const MaxRevealMs = 2000

// Reveals an entrance may request.
var Reveals = map[string]bool{"together": true, "effect_first": true, "avatar_first": true}

// Shakes a premium entrance may request (viewers can turn shaking off).
var Shakes = map[string]bool{"soft": true, "strong": true}

// Premium reports whether the spec asks for premium entrance effects.
func (s RenderSpec) Premium() bool { return s.Shake != "" || s.Cinematic }

// ErrPremiumNotAllowed: shake or cinematic on an item that may not carry it.
var ErrPremiumNotAllowed = errors.New("cosmetics: screen shake and cinematic intros are for legendary entrance effects")

// ValidatePremium allows premium entrance effects only on LEGENDARY
// community-entrance items.
func ValidatePremium(slot, rarity string, s RenderSpec) error {
	if !s.Premium() {
		return nil
	}
	if slot != SlotEntrance || rarity != "LEGENDARY" {
		return ErrPremiumNotAllowed
	}
	return nil
}

// Anchors a render spec may name.
var Anchors = map[string]bool{"center": true, "top": true, "bottom": true, "left": true, "right": true}

// ErrInvalidSpec: a render spec outside the whitelist.
var ErrInvalidSpec = errors.New("cosmetics: invalid render spec")

// Validate checks a render spec against the whitelist.
func (s RenderSpec) Validate() error {
	// A spec draws a main sprite, a scene, or both.
	if s.Asset == "" && len(s.Scene) == 0 {
		return fmt.Errorf("%w: nothing to draw", ErrInvalidSpec)
	}
	if s.Asset != "" && !assetKey.MatchString(s.Asset) && !IsAnimationKey(s.Asset) {
		return fmt.Errorf("%w: asset %q", ErrInvalidSpec, s.Asset)
	}
	if len(s.Scene) > MaxSceneLayers {
		return fmt.Errorf("%w: at most %d scene layers", ErrInvalidSpec, MaxSceneLayers)
	}
	for i, l := range s.Scene {
		if err := l.Validate(i); err != nil {
			return err
		}
	}
	if len(s.Colors) > 2 {
		return fmt.Errorf("%w: at most 2 colors", ErrInvalidSpec)
	}
	for _, c := range s.Colors {
		if !hexColor.MatchString(c) {
			return fmt.Errorf("%w: color %q", ErrInvalidSpec, c)
		}
	}
	if s.Scale < 0 || s.Scale > 4 {
		return fmt.Errorf("%w: scale", ErrInvalidSpec)
	}
	if s.Opacity < 0 || s.Opacity > 1 {
		return fmt.Errorf("%w: opacity", ErrInvalidSpec)
	}
	if s.Box != nil {
		for _, v := range s.Box {
			if !within(v, MinBox, MaxBox) {
				return fmt.Errorf("%w: box must be %.2f..%.1f of the player", ErrInvalidSpec, MinBox, MaxBox)
			}
		}
	}
	if s.Reveal != "" && !Reveals[s.Reveal] {
		return fmt.Errorf("%w: reveal %q", ErrInvalidSpec, s.Reveal)
	}
	if !within(s.Rotate, -360, 360) {
		return fmt.Errorf("%w: rotate must be -360..360", ErrInvalidSpec)
	}
	if s.RevealMs < 0 || s.RevealMs > MaxRevealMs {
		return fmt.Errorf("%w: reveal_ms must be 0..%d", ErrInvalidSpec, MaxRevealMs)
	}
	if s.Shake != "" && !Shakes[s.Shake] {
		return fmt.Errorf("%w: shake %q", ErrInvalidSpec, s.Shake)
	}
	if s.Banner != nil {
		if err := s.Banner.Validate(); err != nil {
			return err
		}
	}
	if s.Anchor != "" && !Anchors[s.Anchor] {
		return fmt.Errorf("%w: anchor %q", ErrInvalidSpec, s.Anchor)
	}
	if s.Offset != nil {
		for _, v := range s.Offset {
			if !within(v, -MaxOffset, MaxOffset) {
				return fmt.Errorf("%w: offset", ErrInvalidSpec)
			}
		}
	}
	return nil
}

// Item is the part of a catalog item the equip rules need.
type Item struct {
	Slug   string
	Kind   string
	Slots  []string
	Status string // PUBLISHED | RETIRED | REVOKED
	// Designer marks Designer Studio items: one an unpublished pack took off
	// sale (RETIRED) may go back into a pack and returns when it is published.
	Designer bool
}

// Fits reports whether item may go in slot.
func (it Item) Fits(slot string) bool {
	if SlotKind[slot] != it.Kind || it.Status == "REVOKED" {
		return false
	}
	for _, s := range it.Slots {
		if s == slot {
			return true
		}
	}
	return false
}

// Change is one requested slot change: Item empty means clear the slot.
type Change struct {
	Slot string
	Item string
}

// Errors returned by Plan.
var (
	ErrUnknownSlot  = errors.New("cosmetics: unknown slot")
	ErrUnknownItem  = errors.New("cosmetics: unknown item")
	ErrIncompatible = errors.New("cosmetics: item does not fit this slot")
	ErrNotOwned     = errors.New("cosmetics: item not owned")
	ErrTooMany      = errors.New("cosmetics: too many changes")
)

// PlanError names the slot that failed.
type PlanError struct {
	Slot string
	Item string
	Err  error
}

func (e *PlanError) Error() string { return fmt.Sprintf("%s (%s=%s)", e.Err, e.Slot, e.Item) }
func (e *PlanError) Unwrap() error { return e.Err }

// Plan validates every change against the catalog and the owner's
// inventory, all-or-nothing: the first failing slot rejects the whole set.
// Changes are returned sorted by slot so callers write in a stable order.
func Plan(changes []Change, items map[string]Item, owned map[string]bool) ([]Change, error) {
	if len(changes) > len(SlotKind) {
		return nil, ErrTooMany
	}
	seen := make(map[string]bool, len(changes))
	out := make([]Change, 0, len(changes))
	for _, c := range changes {
		if _, ok := SlotKind[c.Slot]; !ok || seen[c.Slot] {
			return nil, &PlanError{Slot: c.Slot, Item: c.Item, Err: ErrUnknownSlot}
		}
		seen[c.Slot] = true
		if c.Item != "" {
			it, ok := items[c.Item]
			if !ok {
				return nil, &PlanError{Slot: c.Slot, Item: c.Item, Err: ErrUnknownItem}
			}
			if !it.Fits(c.Slot) {
				return nil, &PlanError{Slot: c.Slot, Item: c.Item, Err: ErrIncompatible}
			}
			if !owned[c.Item] {
				return nil, &PlanError{Slot: c.Slot, Item: c.Item, Err: ErrNotOwned}
			}
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slot < out[j].Slot })
	return out, nil
}

// Missing returns the set items the user does not own, sorted.
func Missing(setItems []string, owned map[string]bool) []string {
	var out []string
	for _, s := range setItems {
		if !owned[s] {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
