package unit_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/domain/community"
)

func TestNormalizeTopicKeys(t *testing.T) {
	t.Parallel()
	got, err := community.NormalizeTopicKeys([]string{" gaming.rpg ", "tech"})
	if err != nil || len(got) != 2 || got[0] != "gaming.rpg" || got[1] != "tech" {
		t.Fatalf("valid keys: %v %v", got, err)
	}
	if got, err := community.NormalizeTopicKeys(nil); err != nil || len(got) != 0 {
		t.Fatalf("empty: %v %v", got, err)
	}
	for name, in := range map[string][]string{
		"unknown":   {"gaming.chess"},
		"duplicate": {"tech.ai", "tech.ai"},
		"too many":  {"tech", "gaming", "design.3d", "lifestyle.food"},
		"blank":     {""},
	} {
		if _, err := community.NormalizeTopicKeys(in); !errors.Is(err, community.ErrInvalidTopics) {
			t.Errorf("%s: want ErrInvalidTopics, got %v", name, err)
		}
	}
}

// The web catalog is the UI's source of topic labels and artwork; both lists must match.
func TestTopicCatalogMatchesWebCatalog(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "apps", "web", "src", "data", "onboarding", "topics.ts"))
	if err != nil {
		t.Skipf("web catalog not available: %v", err)
	}
	keys := regexp.MustCompile(`key: "([a-z0-9.-]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(keys) != community.TopicCatalogSize() {
		t.Fatalf("web has %d topics, community allowlist %d", len(keys), community.TopicCatalogSize())
	}
	for _, k := range keys {
		if _, err := community.NormalizeTopicKeys([]string{k[1]}); err != nil {
			t.Errorf("web topic %q missing from the community allowlist", k[1])
		}
	}
}
