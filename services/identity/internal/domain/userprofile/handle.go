package userprofile

import (
	"strings"
	"unicode"
)

// NormalizeHandle validates and normalizes a public handle (3–32 chars, [a-z0-9_]).
func NormalizeHandle(raw string) (handle, normalized string, ok bool) {
	s := strings.TrimSpace(raw)
	if len(s) < 3 || len(s) > 32 {
		return "", "", false
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		return "", "", false
	}
	normalized = b.String()
	if normalized == "" {
		return "", "", false
	}
	return normalized, normalized, true
}
