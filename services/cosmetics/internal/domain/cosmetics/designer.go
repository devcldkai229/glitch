package cosmetics

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Designer Studio rules (GL-ADR-035): what an uploaded sprite sheet, a
// designer item, a collection and a pack must satisfy. Pure checks only.

// Sheet is the compact frame manifest stored with an asset and served to the
// web renderer as sheet.json.
type Sheet struct {
	W      int      `json:"w"`
	H      int      `json:"h"`
	Pivot  [2]int   `json:"pivot"`
	Loop   bool     `json:"loop"`
	Frames [][3]int `json:"frames"` // [x, y, duration_ms]
}

// Asset limits.
const (
	MaxAssetBytes   = 4 << 20
	MaxSheetSide    = 4096
	MaxFrameSide    = 1024
	MaxFrames       = 512
	MinFrameMS      = 16
	MaxFrameMS      = 5000
	MaxNameRunes    = 80
	MaxDescRunes    = 280
	MaxPathRunes    = 300
	MaxAttribRunes  = 200
	MaxPackSlots    = 7
	MaxPriceMinor   = 100_000_000
	DesignerSlugPre = "dz-"
)

// Licenses an uploaded asset may declare.
var Licenses = map[string]bool{"CC0": true, "CC-BY": true, "OWN": true, "LICENSED": true}

// ErrInvalidDesign is returned for any input outside the designer rules.
var ErrInvalidDesign = errors.New("cosmetics: invalid design")

var (
	familyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	themeRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidDesign}, a...)...)
}

// ValidateSheet checks a frame manifest against the decoded PNG size.
func ValidateSheet(s Sheet, pngW, pngH int) error {
	if pngW <= 0 || pngH <= 0 || pngW > MaxSheetSide || pngH > MaxSheetSide {
		return invalid("sheet image must be at most %dx%d px", MaxSheetSide, MaxSheetSide)
	}
	if s.W <= 0 || s.H <= 0 || s.W > MaxFrameSide || s.H > MaxFrameSide {
		return invalid("frame size must be 1..%d px", MaxFrameSide)
	}
	if len(s.Frames) == 0 || len(s.Frames) > MaxFrames {
		return invalid("1..%d frames", MaxFrames)
	}
	for i, f := range s.Frames {
		if f[0] < 0 || f[1] < 0 || f[0]+s.W > pngW || f[1]+s.H > pngH {
			return invalid("frame %d lies outside the image", i)
		}
		if f[2] < MinFrameMS || f[2] > MaxFrameMS {
			return invalid("frame %d duration must be %d..%d ms", i, MinFrameMS, MaxFrameMS)
		}
	}
	if s.Pivot[0] < 0 || s.Pivot[1] < 0 || s.Pivot[0] > s.W || s.Pivot[1] > s.H {
		return invalid("pivot must be inside the frame")
	}
	return nil
}

// AssetMeta is what a designer declares about an upload.
type AssetMeta struct {
	Name        string
	Family      string
	SourcePath  string
	License     string
	Attribution string
}

// Validate checks the declared asset metadata.
func (m AssetMeta) Validate() error {
	if err := text("name", m.Name, 1, MaxNameRunes); err != nil {
		return err
	}
	if !familyRe.MatchString(m.Family) {
		return invalid("family must be a lowercase slug")
	}
	if utf8.RuneCountInString(m.SourcePath) > MaxPathRunes {
		return invalid("source path too long")
	}
	if !Licenses[m.License] {
		return invalid("license must be one of CC0, CC-BY, OWN, LICENSED")
	}
	if (m.License == "CC-BY" || m.License == "LICENSED") && strings.TrimSpace(m.Attribution) == "" {
		return invalid("attribution is required for %s", m.License)
	}
	if utf8.RuneCountInString(m.Attribution) > MaxAttribRunes {
		return invalid("attribution too long")
	}
	return nil
}

func text(field, v string, min, max int) error {
	n := utf8.RuneCountInString(strings.TrimSpace(v))
	if n < min || n > max {
		return invalid("%s must be %d..%d characters", field, min, max)
	}
	return nil
}

// Bilingual names: both languages required.
func ValidateNames(en, vi string) error {
	if err := text("English name", en, 1, MaxNameRunes); err != nil {
		return err
	}
	return text("Vietnamese name", vi, 1, MaxNameRunes)
}

// ValidateDescriptions allows empty descriptions.
func ValidateDescriptions(en, vi string) error {
	if err := text("English description", en, 0, MaxDescRunes); err != nil {
		return err
	}
	return text("Vietnamese description", vi, 0, MaxDescRunes)
}

// ValidateRarity checks the rarity enum.
func ValidateRarity(r string) error {
	for _, x := range Rarities {
		if x == r {
			return nil
		}
	}
	return invalid("unknown rarity %q", r)
}

// ValidateTheme checks a collection theme key and colours.
func ValidateTheme(theme string, colors []string) error {
	if !themeRe.MatchString(theme) {
		return invalid("theme must be a lowercase slug")
	}
	if len(colors) == 0 || len(colors) > 2 {
		return invalid("1 or 2 theme colours")
	}
	for _, c := range colors {
		if !hexColor.MatchString(c) {
			return invalid("colour %q", c)
		}
	}
	return nil
}

// Price is a list price in minor units (cents). A nil price or 0 is free.
type Price struct {
	AmountMinor int64  `json:"amount_minor"`
	Currency    string `json:"currency"`
}

// ValidatePrice checks a pack price.
func ValidatePrice(p *Price) error {
	if p == nil {
		return nil
	}
	if p.AmountMinor < 0 || p.AmountMinor > MaxPriceMinor {
		return invalid("price out of range")
	}
	if p.Currency != "USD" && p.Currency != "VND" {
		return invalid("currency must be USD or VND")
	}
	return nil
}

// Priced reports whether a price asks for money.
func (p *Price) Priced() bool { return p != nil && p.AmountMinor > 0 }

// Coin prices (GL-ADR-057). Packs are listed in VND or USD; they are bought
// with Coins (simulated credits, GL-ADR-043: CoinVND đồng each). USD lists
// convert at the fixed USDVND rate. Rounded up, so a pack never sells below
// its list price.
const (
	CoinVND = 380
	USDVND  = 25000
)

// Coins is the Coin price of a priced pack (0 when free).
func (p *Price) Coins() int64 {
	if !p.Priced() {
		return 0
	}
	vnd := p.AmountMinor // VND has no minor unit
	if p.Currency == "USD" {
		vnd = p.AmountMinor * USDVND / 100
	}
	return (vnd + CoinVND - 1) / CoinVND
}

// ValidatePack checks a pack's slot → item mapping against the items it names.
// Every slot must exist, hold an item of the slot's kind, and the pack needs
// at least two slots (a single effect is sold on its own, not as a pack).
func ValidatePack(slots map[string]string, items map[string]Item) error {
	if len(slots) < 2 || len(slots) > MaxPackSlots {
		return invalid("a pack holds 2..%d slots", MaxPackSlots)
	}
	// Every pack brings an entrance effect: it also plays when the owner
	// joins a voice channel (GL-ADR-036).
	if slots[SlotEntrance] == "" {
		return invalid("every pack needs an entrance effect")
	}
	for slot, slug := range slots {
		if _, ok := SlotKind[slot]; !ok {
			return invalid("unknown slot %q", slot)
		}
		it, ok := items[slug]
		if !ok {
			return invalid("unknown item %q", slug)
		}
		if it.Status == "REVOKED" || (it.Status == "RETIRED" && !it.Designer) {
			return invalid("item %q is not offered", slug)
		}
		if !it.Fits(slot) {
			return invalid("item %q does not fit %s", slug, slot)
		}
	}
	return nil
}

// IsDesignerSlug reports whether a slug was minted by Designer Studio.
func IsDesignerSlug(slug string) bool { return strings.HasPrefix(slug, DesignerSlugPre) }
