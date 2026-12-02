package discovery

import (
	"strings"

	"github.com/devcldkai229/glitch/services/community/internal/domain/community"
)

// Category is one of the 7 topic groups (the prefix of a catalog key; "tech"
// and "gaming" are themselves top-level keys).
func Category(topicKey string) string {
	head, _, _ := strings.Cut(topicKey, ".")
	switch head {
	case "tech":
		return "technology"
	case "gaming", "design", "entertainment", "learning", "lifestyle", "building":
		return head
	}
	return ""
}

// Intent is what someone wants right now (Drop In / Radar). It maps to real
// data only: topics (keys or whole categories) and optionally a language.
// The UI says "rooms in <topics> communities"; nothing is inferred about
// behaviour.
type Intent struct {
	Key        string
	Categories []string
	Topics     []string
	Language   string
}

// Intents for Drop In (voice rooms) and Radar (communities).
var Intents = map[string]Intent{
	"chill":    {Key: "chill", Categories: []string{"lifestyle", "entertainment"}},
	"study":    {Key: "study", Categories: []string{"learning"}},
	"coding":   {Key: "coding", Topics: []string{"tech.programming", "tech.cloud-devops", "tech.opensource", "gaming.gamedev", "tech.ai"}},
	"gaming":   {Key: "gaming", Categories: []string{"gaming"}},
	"creative": {Key: "creative", Categories: []string{"design"}},
	"language": {Key: "language", Topics: []string{"learning.languages"}, Language: "mul"},
	// Radar
	"inspiration": {Key: "inspiration", Categories: []string{"design", "entertainment"}},
	"learn":       {Key: "learn", Categories: []string{"learning"}, Topics: []string{"tech.ai", "tech.programming"}},
	"teammates":   {Key: "teammates", Categories: []string{"building"}, Topics: []string{"gaming.esports", "gaming.gamedev", "tech.opensource"}},
}

// Matches reports whether a community with these topics/language fits the intent.
func (in Intent) Matches(topicKeys []string, language string) bool {
	if in.Language != "" && language == in.Language {
		return true
	}
	for _, k := range topicKeys {
		for _, t := range in.Topics {
			if k == t {
				return true
			}
		}
		c := Category(k)
		for _, want := range in.Categories {
			if c == want {
				return true
			}
		}
	}
	return false
}

// TopicKeys expands the intent to catalog keys (for an indexed `?|` filter).
func (in Intent) TopicKeys(catalog []string) []string {
	out := append([]string(nil), in.Topics...)
	for _, k := range catalog {
		c := Category(k)
		for _, want := range in.Categories {
			if c == want {
				out = append(out, k)
			}
		}
	}
	return out
}

// CatalogKeys is the platform topic catalog (49 keys).
func CatalogKeys() []string { return community.TopicKeys() }
