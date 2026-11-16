// Package reaction defines the reaction key: a namespaced, extensible identifier
// stored in message_reactions.emoji_key / message_reaction_counts.emoji_key
// (varchar(100)) as "<kind>:<value>".
//
// Kinds are a registry (Open/Closed): a new emoji set or sticker pack adds one
// entry with its validator; use cases, SQL and indexes do not change.
//
//	u:<unicode emoji>            v1, enabled        u:👍  u:❤  u:👨‍👩‍👧
//	c:<custom emoji uuid>        community emoji    reserved (needs a catalog)
//	p:<pack uuid>:<item uuid>    shared packs, stickers (Facebook/Zalo style) reserved
package reaction

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Kind is the key namespace.
type Kind string

const (
	KindUnicode Kind = "u"
	KindCustom  Kind = "c"
	KindPack    Kind = "p"
)

// MaxKeyBytes matches the emoji_key column (varchar(100)).
const MaxKeyBytes = 100

const maxUnicodeBytes = 64

var (
	// ErrInvalid means the raw value is not a well-formed key.
	ErrInvalid = errors.New("reaction: invalid key")
	// ErrUnsupported means the kind is known but not enabled yet.
	ErrUnsupported = errors.New("reaction: kind not enabled")
)

// Key is a parsed, canonical reaction key.
type Key struct {
	Kind  Kind
	Value string
}

// String is the stored and wire form.
func (k Key) String() string { return string(k.Kind) + ":" + k.Value }

type spec struct {
	enabled bool
	// canonical validates value and returns its canonical form.
	canonical func(value string) (string, error)
}

var registry = map[Kind]spec{
	KindUnicode: {enabled: true, canonical: canonicalUnicode},
	KindCustom:  {enabled: false, canonical: canonicalUUIDs(1)},
	KindPack:    {enabled: false, canonical: canonicalUUIDs(2)},
}

// Parse accepts "<kind>:<value>" or a bare Unicode emoji (shorthand for "u:").
func Parse(raw string) (Key, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > MaxKeyBytes || !utf8.ValidString(raw) {
		return Key{}, ErrInvalid
	}
	kind, value := KindUnicode, raw
	if len(raw) > 2 && raw[1] == ':' {
		if _, known := registry[Kind(raw[:1])]; known {
			kind, value = Kind(raw[:1]), raw[2:]
		}
	}
	s := registry[kind]
	canon, err := s.canonical(value)
	if err != nil {
		return Key{}, err
	}
	if !s.enabled {
		return Key{}, ErrUnsupported
	}
	k := Key{Kind: kind, Value: canon}
	if len(k.String()) > MaxKeyBytes {
		return Key{}, ErrInvalid
	}
	return k, nil
}

func canonicalUUIDs(n int) func(string) (string, error) {
	return func(v string) (string, error) {
		parts := strings.Split(v, ":")
		if len(parts) != n {
			return "", ErrInvalid
		}
		for i, p := range parts {
			id, err := uuid.Parse(p)
			if err != nil || id == uuid.Nil {
				return "", ErrInvalid
			}
			parts[i] = id.String()
		}
		return strings.Join(parts, ":"), nil
	}
}

const (
	zwj           = 0x200D
	variationSel  = 0xFE0F // emoji presentation; stripped so ❤ and ❤️ are one key
	textSel       = 0xFE0E
	keycap        = 0x20E3
	tagFirst      = 0xE0020 // subdivision flags (🏴 + tags + cancel tag)
	tagLast       = 0xE007F
	maxEmojiRunes = 16
)

// canonicalUnicode accepts one emoji sequence (base, modifiers, ZWJ joins, flags,
// keycaps, tag sequences) and strips variation selectors. It rejects plain text.
func canonicalUnicode(v string) (string, error) {
	if len(v) > maxUnicodeBytes {
		return "", ErrInvalid
	}
	var b strings.Builder
	runes, bases := 0, 0
	hasKeycap := strings.ContainsRune(v, keycap)
	prevZWJ := true // a sequence cannot start with ZWJ
	for _, r := range v {
		runes++
		switch {
		case r == variationSel || r == textSel:
			continue
		case r == zwj:
			if prevZWJ {
				return "", ErrInvalid
			}
			prevZWJ = true
		case r == keycap || (r >= tagFirst && r <= tagLast):
			prevZWJ = false
		case hasKeycap && (r == '#' || r == '*' || (r >= '0' && r <= '9')):
			bases++
			prevZWJ = false
		case isEmojiBase(r):
			bases++
			prevZWJ = false
		default:
			return "", ErrInvalid
		}
		b.WriteRune(r)
	}
	if bases == 0 || runes > maxEmojiRunes || prevZWJ {
		return "", ErrInvalid
	}
	return b.String(), nil
}

// isEmojiBase covers emoji code points (incl. skin-tone modifiers and regional
// indicators, both inside 1F000–1FAFF) and the legacy BMP symbols used as emoji.
func isEmojiBase(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF:
		return true
	case r >= 0x2600 && r <= 0x27BF, r >= 0x2190 && r <= 0x21FF, r >= 0x2300 && r <= 0x23FF,
		r >= 0x25A0 && r <= 0x25FF, r >= 0x2900 && r <= 0x297F, r >= 0x2B00 && r <= 0x2BFF:
		return true
	case r == 0x00A9, r == 0x00AE, r == 0x203C, r == 0x2049, r == 0x2122, r == 0x2139,
		r == 0x24C2, r == 0x3030, r == 0x303D, r == 0x3297, r == 0x3299:
		return true
	}
	return false
}
