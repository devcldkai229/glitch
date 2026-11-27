package access

import (
	"context"

	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// RedactModerated withholds the body and attachments of messages whose
// moderation_state is not VISIBLE (plan §5.2) from viewers who are neither the
// author nor a moderator of the channel. MANAGE_MESSAGES is asked for only when
// the page holds such a message (one cached Community call per channel). An
// authz error redacts (fail closed) instead of failing the whole read.
func RedactModerated(ctx context.Context, authz ports.AuthzChecker, viewerID uuid.UUID, dtos []ports.MessageDTO) {
	need := map[uuid.UUID][]int{}
	for i, d := range dtos {
		if d.Deleted || d.ModerationState == "" || d.ModerationState == string(message.ModerationVisible) {
			continue
		}
		if d.AuthorID != nil && *d.AuthorID == viewerID {
			continue
		}
		need[d.ChannelID] = append(need[d.ChannelID], i)
	}
	for channelID, idxs := range need {
		if az, err := authz.Check(ctx, viewerID, channelID, []string{"VIEW_CHANNEL", "MANAGE_MESSAGES"}); err == nil && az.Allowed {
			continue
		}
		for _, i := range idxs {
			dtos[i].Body = nil
			dtos[i].Attachments = []ports.AttachmentDTO{}
			dtos[i].Sticker = nil
			dtos[i].Redacted = true
		}
	}
}
