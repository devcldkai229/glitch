package postgres

import "encoding/json"

type communitySettingsDoc struct {
	Rules []string `json:"rules"`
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

func mergeSettingsRules(existing []byte, rules []string) ([]byte, error) {
	var doc map[string]any
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &doc); err != nil {
			doc = map[string]any{}
		}
	}
	if doc == nil {
		doc = map[string]any{}
	}
	if rules == nil {
		doc["rules"] = []string{}
	} else {
		doc["rules"] = rules
	}
	return json.Marshal(doc)
}
