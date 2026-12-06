package postgres

import (
	"encoding/json"

	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

type communitySettingsDoc struct {
	Rules []string        `json:"rules"`
	AI    *aiSettingsJSON `json:"ai"`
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
	out := ports.AISettings{Enabled: doc.AI.Enabled}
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
	return nil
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
