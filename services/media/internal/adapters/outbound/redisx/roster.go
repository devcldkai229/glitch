// Package redisx publishes ephemeral voice roster deltas to the Realtime
// broker: PUBLISH rt:ch:{voice_channel_id} with the same envelope Realtime's
// own typing events use. Realtime only delivers it to sockets subscribed to
// that channel, which Realtime authorized with Community (VIEW_CHANNEL).
package redisx

import (
	"context"
	"encoding/json"
	"time"

	"github.com/devcldkai229/glitch/services/media/internal/ports"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// Publisher implements ports.Publisher. A nil client drops events (the
// sidebar converges on its next snapshot); a publish never blocks a join.
type Publisher struct {
	Client *redis.Client
}

// Publish sends one voice.state event, best effort with a 500ms budget.
func (p *Publisher) Publish(ctx context.Context, ev ports.RosterEvent) {
	if p == nil || p.Client == nil {
		return
	}
	raw, err := json.Marshal(map[string]any{
		"event_id":       uuid.Must(uuid.NewV7()).String(),
		"event_type":     "voice.state",
		"schema_version": 1,
		"channel_id":     ev.ChannelID.String(),
		"occurred_at":    time.Now().UTC().Format(time.RFC3339Nano),
		"payload": map[string]any{
			"channel_id": ev.ChannelID.String(), "user_id": ev.UserID.String(), "state": ev.State,
			"self_mute": ev.SelfMute, "self_deaf": ev.SelfDeaf,
			"server_mute": ev.ServerMute, "server_deaf": ev.ServerDeaf, "can_speak": ev.CanSpeak,
			"fence": ev.Fence, "camera": ev.Camera, "screen": ev.Screen,
			"room_active_since": ev.RoomActiveSince.UTC().Format(time.RFC3339Nano),
		},
	})
	if err != nil {
		return
	}
	pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 500*time.Millisecond)
	defer cancel()
	if err := p.Client.Publish(pctx, "rt:ch:"+ev.ChannelID.String(), raw).Err(); err != nil {
		obs.Logf(ctx, "media: roster publish failed: %v", err)
	}
}
