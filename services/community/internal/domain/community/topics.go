package community

import (
	"errors"
	"sort"
	"strings"
)

// MaxTopicKeys caps settings.topic_keys: a community's identity, not a tag cloud.
const MaxTopicKeys = 3

// ErrInvalidTopics is returned for unknown, duplicate or too many topic keys.
var ErrInvalidTopics = errors.New("community: invalid topic keys")

// topicCatalog is the platform topic taxonomy (the same 49 keys as
// identity.topic_catalog and the web catalog). Community keeps its own copy
// because it never reads another service's schema; a new topic is added here,
// in Identity's catalog migration and in the web catalog together.
var topicCatalog = map[string]struct{}{}

func init() {
	for _, k := range []string{
		"building.content", "building.entrepreneurship", "building.finance", "building.marketing",
		"building.products", "building.startups",
		"design.3d", "design.animation", "design.architecture", "design.digital-art", "design.graphic",
		"design.photography", "design.uiux",
		"entertainment.anime", "entertainment.books", "entertainment.kpop", "entertainment.movies",
		"entertainment.music", "entertainment.podcasts", "entertainment.tv",
		"gaming", "gaming.console", "gaming.esports", "gaming.gamedev", "gaming.indie", "gaming.pc", "gaming.rpg",
		"learning.astronomy", "learning.education", "learning.history", "learning.languages",
		"learning.mathematics", "learning.physics", "learning.science",
		"lifestyle.fashion", "lifestyle.fitness", "lifestyle.food", "lifestyle.outdoors", "lifestyle.pets",
		"lifestyle.sports", "lifestyle.travel",
		"tech", "tech.ai", "tech.cloud-devops", "tech.cybersecurity", "tech.gadgets", "tech.opensource",
		"tech.programming", "tech.robotics",
	} {
		topicCatalog[k] = struct{}{}
	}
}

// TopicKeys lists the catalog keys (sorted).
func TopicKeys() []string {
	out := make([]string, 0, len(topicCatalog))
	for k := range topicCatalog {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TopicCatalogSize is exposed for tests that check parity with other catalogs.
func TopicCatalogSize() int { return len(topicCatalog) }

// NormalizeTopicKeys trims and validates topic keys, keeping the caller's
// order (the first key is the primary topic). nil/empty means "no topics".
func NormalizeTopicKeys(keys []string) ([]string, error) {
	if len(keys) > MaxTopicKeys {
		return nil, ErrInvalidTopics
	}
	out := make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if _, ok := topicCatalog[k]; !ok {
			return nil, ErrInvalidTopics
		}
		if _, dup := seen[k]; dup {
			return nil, ErrInvalidTopics
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	return out, nil
}
