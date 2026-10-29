package userprofile

import "strings"

// DiceBearStyleAllowlist matches the web onboarding Critters style.
const DiceBearStyleAllowlist = "critters"

// DiceBearSeedAllowlist is the curated seed set used by apps/web onboarding.
var DiceBearSeedAllowlist = map[string]struct{}{
	"aurora": {}, "nexus": {}, "orbit": {}, "pulse": {},
	"quartz": {}, "signal": {}, "vertex": {}, "willow": {},
	"zenith": {}, "cascade": {}, "ember": {}, "flux": {},
	"glyph": {}, "harbor": {}, "ivory": {}, "jade": {},
}

// ValidDiceBear reports whether style and seed are allowlisted.
func ValidDiceBear(style, seed string) bool {
	if strings.ToLower(strings.TrimSpace(style)) != DiceBearStyleAllowlist {
		return false
	}
	_, ok := DiceBearSeedAllowlist[strings.TrimSpace(seed)]
	return ok
}

// HasValidAvatar reports whether the profile has a usable avatar for onboarding.
func HasValidAvatar(p Profile) bool {
	switch p.AvatarKind {
	case AvatarKindDicebear:
		style := ""
		seed := ""
		if p.AvatarStyle != nil {
			style = *p.AvatarStyle
		}
		if p.AvatarSeed != nil {
			seed = *p.AvatarSeed
		}
		return ValidDiceBear(style, seed)
	case AvatarKindObject:
		return p.AvatarObjectKey != nil && strings.TrimSpace(*p.AvatarObjectKey) != ""
	default:
		return false
	}
}
