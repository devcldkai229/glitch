package postgres

import (
	"encoding/json"

	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

type communitySettingsDoc struct {
	Rules     []string        `json:"rules"`
	AI        *aiSettingsJSON `json:"ai"`
	TopicKeys []string        `json:"topic_keys"`
	// OpsAIDisabled is the platform's AI switch for the community (GL-ADR-068).
	OpsAIDisabled bool `json:"ops_ai_disabled"`
}

// aiSettingsJSON is the stored shape of settings.ai.
type aiSettingsJSON struct {
	Enabled            bool     `json:"enabled"`
	DisabledChannelIDs []string `json:"disabled_channel_ids"`
}

func rulesFromSettings(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var doc communitySettingsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if doc.Rules == nil {
		return nil, nil
	}
	return doc.Rules, nil
}

// aiFromSettings reads settings.ai. Missing or malformed → disabled (fail closed).
func aiFromSettings(raw []byte) ports.AISettings {
	if len(raw) == 0 {
		return ports.AISettings{}
	}
	var doc communitySettingsDoc
	if err := json.Unmarshal(raw, &doc); err != nil || doc.AI == nil {
		return ports.AISettings{}
	}
	// The platform's switch wins over the owner's (GL-ADR-068).
	out := ports.AISettings{Enabled: doc.AI.Enabled && !doc.OpsAIDisabled}
	for _, s := range doc.AI.DisabledChannelIDs {
		if id, err := uuid.Parse(s); err == nil {
			out.DisabledChannelIDs = append(out.DisabledChannelIDs, id)
		}
	}
	return out
}

// headerSettings fills the settings-derived fields of a header.
func headerSettings(h *ports.CommunityHeader, raw []byte) error {
	rules, err := rulesFromSettings(raw)
	if err != nil {
		return err
	}
	h.Rules = rules
	h.AI = aiFromSettings(raw)
	h.TopicKeys = topicsFromSettings(raw)
	return nil
}

// topicsFromSettings reads settings.topic_keys. Missing or malformed → none.
func topicsFromSettings(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var doc communitySettingsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	return doc.TopicKeys
}

func mergeSettingsTopics(existing []byte, keys []string) ([]byte, error) {
	doc := settingsDoc(existing)
	if keys == nil {
		keys = []string{}
	}
	doc["topic_keys"] = keys
	return json.Marshal(doc)
}

func settingsDoc(existing []byte) map[string]any {
	var doc map[string]any
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &doc); err != nil {
			doc = map[string]any{}
		}
	}
	if doc == nil {
		doc = map[string]any{}
	}
	return doc
}

func mergeSettingsRules(existing []byte, rules []string) ([]byte, error) {
	doc := settingsDoc(existing)
	if rules == nil {
		doc["rules"] = []string{}
	} else {
		doc["rules"] = rules
	}
	return json.Marshal(doc)
}

func mergeSettingsAI(existing []byte, ai ports.AISettings) ([]byte, error) {
	doc := settingsDoc(existing)
	ids := make([]string, 0, len(ai.DisabledChannelIDs))
	for _, id := range ai.DisabledChannelIDs {
		ids = append(ids, id.String())
	}
	doc["ai"] = aiSettingsJSON{Enabled: ai.Enabled, DisabledChannelIDs: ids}
	return json.Marshal(doc)
}

// createSettings is the initial settings document; NULL when there is nothing to store.
func createSettings(topicKeys []string) []byte {
	if len(topicKeys) == 0 {
		return nil
	}
	b, _ := json.Marshal(map[string]any{"topic_keys": topicKeys})
	return b
}
