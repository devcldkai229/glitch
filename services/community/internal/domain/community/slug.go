package community

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

const (
	SlugMinLen = 2
	SlugMaxLen = 80
)

var (
	ErrSlugInvalid = errors.New("community: invalid slug")
	slugPattern    = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

// NormalizeSlug lowercases, trims, collapses separators to single hyphens,
// and validates [a-z0-9-] within varchar(80) bounds.
func NormalizeSlug(raw string) (string, error) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return "", ErrSlugInvalid
	}
	var b strings.Builder
	b.Grow(len(s))
	prevHyphen := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if r > unicode.MaxASCII {
				return "", ErrSlugInvalid
			}
			b.WriteRune(r)
			prevHyphen = false
		case r == '-' || r == '_' || r == ' ':
			if b.Len() == 0 {
				continue
			}
			if !prevHyphen {
				b.WriteByte('-')
				prevHyphen = true
			}
		default:
			return "", ErrSlugInvalid
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) < SlugMinLen || len(out) > SlugMaxLen {
		return "", ErrSlugInvalid
	}
	if !slugPattern.MatchString(out) {
		return "", ErrSlugInvalid
	}
	return out, nil
}
