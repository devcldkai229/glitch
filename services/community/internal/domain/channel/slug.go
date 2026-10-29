package channel

import (
	"errors"
	"strings"
	"unicode"
)

var ErrInvalidSlug = errors.New("channel: invalid slug")

// NormalizeSlug lowercases and validates a channel slug ([a-z0-9-], 1–100).
// Empty input returns ErrInvalidSlug; callers may derive from name first.
func NormalizeSlug(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", ErrInvalidSlug
	}
	var b strings.Builder
	b.Grow(len(s))
	prevHyphen := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevHyphen = false
		case r == '-' || r == '_' || unicode.IsSpace(r):
			if b.Len() == 0 || prevHyphen {
				continue
			}
			b.WriteByte('-')
			prevHyphen = true
		default:
			return "", ErrInvalidSlug
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" || len(out) > 100 {
		return "", ErrInvalidSlug
	}
	return out, nil
}

// SlugFromName derives a slug candidate from a display name.
func SlugFromName(name string) (string, error) {
	return NormalizeSlug(name)
}
