package redisx

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// TypingPublisher sends the ephemeral "typing" event of a DM straight to the
// other participant's private stream (rt:user:{id}); Realtime delivers it as
// an ev frame. Never stored, never on SNS (same contract as channel typing).
type TypingPublisher struct {
	Client *redis.Client
}

// PublishTyping implements ports.TypingPublisher.
func (p *TypingPublisher) PublishTyping(ctx context.Context, to, from, channelID uuid.UUID) error {
	if p == nil || p.Client == nil {
		return nil // typing is best effort
	}
	raw, err := json.Marshal(map[string]any{
		"event_id":       uuid.Must(uuid.NewV7()).String(),
		"event_type":     "typing",
		"schema_version": 1,
		"channel_id":     channelID.String(),
		"occurred_at":    time.Now().UTC().Format(time.RFC3339Nano),
		"payload":        map[string]string{"user_id": from.String(), "channel_id": channelID.String()},
	})
	if err != nil {
		return err
	}
	return p.Client.Publish(ctx, "rt:user:"+to.String(), raw).Err()
}
