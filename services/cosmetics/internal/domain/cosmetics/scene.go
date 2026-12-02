package cosmetics

import (
	"fmt"
	"math"
)

// Scene layers (GL-ADR-037): a designer composes one surface (avatar,
// nameplate, profile card, the frame around the card) from several layers:
// extra animations and whitelisted light / shape primitives with optional
// A→B motion. Everything is data drawn by the client; no URL, CSS or script.

// Scene layer types.
const (
	LayerSprite   = "sprite"
	LayerGlow     = "glow"
	LayerVignette = "vignette"
	LayerGradient = "gradient"
	LayerRays     = "rays"
	LayerSparkles = "sparkles"
	LayerBeam     = "beam"
	LayerRing     = "ring"
)

var (
	layerTypes = map[string]bool{LayerSprite: true, LayerGlow: true, LayerVignette: true, LayerGradient: true, LayerRays: true,
		LayerSparkles: true, LayerBeam: true, LayerRing: true}
	blends  = map[string]bool{"normal": true, "screen": true, "lighten": true, "multiply": true, "overlay": true, "soft-light": true, "color-dodge": true}
	anims   = map[string]bool{"none": true, "pulse": true, "spin": true, "float": true, "flicker": true, "sweep": true, "twinkle": true}
	easings = map[string]bool{"linear": true, "ease-in": true, "ease-out": true, "ease-in-out": true}
	repeats = map[string]bool{"loop": true, "pingpong": true, "once": true}
)

// Scene limits.
const (
	MaxSceneLayers = 16
	MaxOffset      = 1.5 // main-sprite offsets: ±150% of the host box
)

// Motion moves a layer from A to B (fractions of the host box).
type Motion struct {
	From       [2]float64 `json:"from"`
	To         [2]float64 `json:"to"`
	DurationMS int        `json:"duration_ms"`
	Easing     string     `json:"easing,omitempty"`
	Repeat     string     `json:"repeat,omitempty"`
	DelayMS    int        `json:"delay_ms,omitempty"`
}

// SceneLayer is one whitelisted layer. Positions are the layer centre as a
// fraction of the host box (-1..2 lets a layer sit outside the box).
type SceneLayer struct {
	Type     string   `json:"type"`
	Asset    string   `json:"asset,omitempty"`
	X        float64  `json:"x"`
	Y        float64  `json:"y"`
	W        float64  `json:"w,omitempty"`
	H        float64  `json:"h,omitempty"`
	Scale    float64  `json:"scale,omitempty"`
	Rotate   float64  `json:"rotate,omitempty"`
	Opacity  float64  `json:"opacity,omitempty"`
	Colors   []string `json:"colors,omitempty"`
	Blend    string   `json:"blend,omitempty"`
	Anim     string   `json:"anim,omitempty"`
	Speed    float64  `json:"speed,omitempty"`
	Count    int      `json:"count,omitempty"`
	Angle    float64  `json:"angle,omitempty"`
	Softness float64  `json:"softness,omitempty"`
	Z        string   `json:"z,omitempty"`
	Flip     bool     `json:"flip,omitempty"`
	Motion   *Motion  `json:"motion,omitempty"`
}

func within(v, lo, hi float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi }

func layerErr(i int, what string) error {
	return fmt.Errorf("%w: scene layer %d: %s", ErrInvalidSpec, i, what)
}

// Validate checks one scene layer against the whitelist.
func (l SceneLayer) Validate(i int) error {
	if !layerTypes[l.Type] {
		return layerErr(i, "unknown type")
	}
	if l.Type == LayerSprite {
		if !assetKey.MatchString(l.Asset) {
			return layerErr(i, "sprite needs a library asset")
		}
	} else if l.Asset != "" {
		return layerErr(i, "only sprite layers carry an asset")
	}
	switch {
	case !within(l.X, -1, 2) || !within(l.Y, -1, 2):
		return layerErr(i, "position")
	case !within(l.W, 0, 3) || !within(l.H, 0, 3):
		return layerErr(i, "size")
	case !within(l.Scale, 0, 6):
		return layerErr(i, "scale")
	case !within(l.Rotate, -360, 360) || !within(l.Angle, -360, 360):
		return layerErr(i, "rotation")
	case !within(l.Opacity, 0, 1) || !within(l.Softness, 0, 1):
		return layerErr(i, "opacity")
	case !within(l.Speed, 0, 5):
		return layerErr(i, "speed")
	case l.Count < 0 || l.Count > 80:
		return layerErr(i, "count")
	case len(l.Colors) > 3:
		return layerErr(i, "at most 3 colours")
	case l.Blend != "" && !blends[l.Blend]:
		return layerErr(i, "blend")
	case l.Anim != "" && !anims[l.Anim]:
		return layerErr(i, "animation")
	case l.Z != "" && l.Z != "front" && l.Z != "back":
		return layerErr(i, "z")
	}
	for _, c := range l.Colors {
		if !hexColor.MatchString(c) {
			return layerErr(i, "colour")
		}
	}
	if m := l.Motion; m != nil {
		for _, v := range [...]float64{m.From[0], m.From[1], m.To[0], m.To[1]} {
			if !within(v, -1, 2) {
				return layerErr(i, "motion point")
			}
		}
		if m.DurationMS < 200 || m.DurationMS > 20000 || m.DelayMS < 0 || m.DelayMS > 10000 {
			return layerErr(i, "motion timing")
		}
		if (m.Easing != "" && !easings[m.Easing]) || (m.Repeat != "" && !repeats[m.Repeat]) {
			return layerErr(i, "motion style")
		}
	}
	return nil
}

// AssetKeys lists every asset a render spec draws (main sprite and scene sprites).
func (s RenderSpec) AssetKeys() []string {
	var out []string
	if s.Asset != "" {
		out = append(out, s.Asset)
	}
	for _, l := range s.Scene {
		if l.Type == LayerSprite && l.Asset != "" {
			out = append(out, l.Asset)
		}
	}
	return out
}

// UploadedAssetIDs lists the Designer Studio uploads a render spec draws.
func (s RenderSpec) UploadedAssetIDs() []string {
	var out []string
	for _, k := range s.AssetKeys() {
		if len(k) > 6 && k[:6] == "asset/" {
			out = append(out, k[6:])
		}
	}
	return out
}
