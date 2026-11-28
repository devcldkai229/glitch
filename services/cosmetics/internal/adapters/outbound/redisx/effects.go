// Package redisx claims effect opportunities (SET NX with TTL) and publishes
// cosmetic.trigger events on the Realtime broker (rt:comm:{id} / rt:ch:{id}).
// Realtime delivers them only to sockets it already authorized for that
// community or channel.
package redisx

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/redis/go-redis/v9"
)

// ErrNoRedis: Redis is not configured (effects are off, fail closed).
var ErrNoRedis = errors.New("redisx: not configured")

// Effects implements ports.Effects.
type Effects struct {
	Client *redis.Client
}

// Claim sets key=1 with ttl only when absent.
func (e *Effects) Claim(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if e == nil || e.Client == nil {
		return false, ErrNoRedis
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	return e.Client.SetNX(ctx, key, 1, ttl).Result()
}

// Publish sends one cosmetic.trigger envelope (the relay format Realtime fans out).
func (e *Effects) Publish(ctx context.Context, stream string, t ports.Trigger) error {
	if e == nil || e.Client == nil {
		return ErrNoRedis
	}
	payload := map[string]any{
		"trigger_id": t.ID.String(), "kind": t.Kind, "user_id": t.UserID.String(),
		"community_id": t.CommunityID.String(), "item": t.Item, "revision": t.Revision,
		"render": t.Render, "expires_at": t.ExpiresAt.UTC().Format(time.RFC3339Nano),
	}
	env := map[string]any{
		"event_id": t.ID.String(), "event_type": "cosmetic.trigger", "schema_version": 1,
		"occurred_at": time.Now().UTC().Format(time.RFC3339Nano), "payload": payload,
	}
	if t.Kind == "voice_join" {
		// The voice channel rides in the payload only: the event is a community
		// stream event (rt:comm), not a channel one.
		payload["channel_id"] = t.ChannelID.String()
	}
	if t.Kind == "first_message" {
		payload["channel_id"] = t.ChannelID.String()
		payload["message_id"] = t.MessageID.String()
		env["channel_id"] = t.ChannelID.String()
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	return e.Client.Publish(ctx, stream, raw).Err()
}
