package mentions

import (
	"regexp"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

var (
	reUser     = regexp.MustCompile(`<@([0-9a-fA-F-]{36})>`)
	reRole     = regexp.MustCompile(`<@&([0-9a-fA-F-]{36})>`)
	reEveryone = regexp.MustCompile(`@everyone`)
)

// Parse extracts user/role/everyone mentions from body text.
func Parse(body string) []ports.ParsedMention {
	seen := map[string]struct{}{}
	var out []ports.ParsedMention
	for _, m := range reUser.FindAllStringSubmatch(body, -1) {
		id, err := uuid.Parse(m[1])
		if err != nil {
			continue
		}
		key := "u:" + id.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		uid := id
		out = append(out, ports.ParsedMention{Type: message.MentionTypeUser, UserID: &uid})
	}
	for _, m := range reRole.FindAllStringSubmatch(body, -1) {
		id, err := uuid.Parse(m[1])
		if err != nil {
			continue
		}
		key := "r:" + id.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		rid := id
		out = append(out, ports.ParsedMention{Type: message.MentionTypeRole, RoleID: &rid})
	}
	if reEveryone.MatchString(body) {
		if _, ok := seen["everyone"]; !ok {
			seen["everyone"] = struct{}{}
			out = append(out, ports.ParsedMention{Type: message.MentionTypeEveryone})
		}
	}
	return out
}

// NeedsEveryone reports whether body contains @everyone.
func NeedsEveryone(ments []ports.ParsedMention) bool {
	for _, m := range ments {
		if m.Type == message.MentionTypeEveryone {
			return true
		}
	}
	return false
}
