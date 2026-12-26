package community

// Languages a community can declare as its main language (ISO 639-1, plus
// "mul" for multilingual). Kept short on purpose: it drives the "Around the
// World" shelves and the language filter of Discover (GL-ADR-033).
var languages = map[string]struct{}{
	"vi": {}, "en": {}, "ja": {}, "ko": {}, "zh": {}, "th": {}, "es": {}, "fr": {}, "de": {},
	"pt": {}, "id": {}, "ms": {}, "ru": {}, "hi": {}, "mul": {},
}

// ValidLanguage reports whether code is an accepted primary language ("" clears it).
func ValidLanguage(code string) bool {
	if code == "" {
		return true
	}
	_, ok := languages[code]
	return ok
}
