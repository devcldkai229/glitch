// Package sticker holds the sticker catalog rules shared by the picker API.
package sticker

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	// PageSize is the picker grid page (lazy-loaded per pack).
	PageSize = 48
	// MaxSearchResults caps one search answer.
	MaxSearchResults = 60
	// MaxFavorites caps a user's favorites.
	MaxFavorites = 100
	// MaxRecents is how many recently used stickers are kept per user.
	MaxRecents = 30
	// MaxQueryRunes bounds the search query.
	MaxQueryRunes = 64
)

// Fold lowercases and strips diacritics (Vietnamese đ → d) so "meo", "mèo"
// and "MÈO" match the same catalog keywords (folded the same way at import).
func Fold(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("đ", "d", "Đ", "d").Replace(s)
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Terms splits a folded query into search words (deduplicated, ≤ 6).
func Terms(q string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range strings.Fields(Fold(q)) {
		if !seen[w] && len(out) < 6 {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}
