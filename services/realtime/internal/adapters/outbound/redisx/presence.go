package redisx

import (
	"context"
	"encoding/json"
	"time"

	"github.com/devcldkai229/glitch/services/realtime/internal/ports"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// PresenceTTL outlives two refreshes (PresenceRefresh), so a live user never
// flickers offline, and a crashed node's counts disappear within it.
const (
	PresenceTTL     = 75 * time.Second
	PresenceRefresh = 30 * time.Second
)

func presenceKey(id uuid.UUID) string { return "pres:u:" + id.String() }

// Presence implements ports.Presence and ports.Ephemeral on Redis.
type Presence struct{ Client *redis.Client }

var (
	_ ports.Presence  = (*Presence)(nil)
	_ ports.Ephemeral = (*Presence)(nil)
)

var decrScript = redis.NewScript(`local n = redis.call("DECR", KEYS[1]) if n <= 0 then redis.call("DEL", KEYS[1]) end return n`)

// Connect counts one more connection.
func (p *Presence) Connect(ctx context.Context, id uuid.UUID) error {
	pipe := p.Client.TxPipeline()
	pipe.Incr(ctx, presenceKey(id))
	pipe.Expire(ctx, presenceKey(id), PresenceTTL)
	_, err := pipe.Exec(ctx)
	return err
}

// Refresh extends the TTL while the connection lives.
func (p *Presence) Refresh(ctx context.Context, id uuid.UUID) error {
	return p.Client.Expire(ctx, presenceKey(id), PresenceTTL).Err()
}

// Disconnect counts one connection fewer (the key goes at zero).
func (p *Presence) Disconnect(ctx context.Context, id uuid.UUID) error {
	return decrScript.Run(ctx, p.Client, []string{presenceKey(id)}).Err()
}

// Online is one MGET for up to 100 users.
func (p *Presence) Online(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = presenceKey(id)
	}
	vals, err := p.Client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	for i, v := range vals {
		out[ids[i]] = v != nil
	}
	return out, nil
}

// PublishTyping fans a typing event out on the channel stream; it goes
// through the same hub path as stored events but is never persisted.
func (p *Presence) PublishTyping(ctx context.Context, channelID, userID uuid.UUID) error {
	payload, _ := json.Marshal(map[string]string{"channel_id": channelID.String(), "user_id": userID.String()})
	env, _ := json.Marshal(map[string]any{
		"event_id": uuid.Must(uuid.NewV7()).String(), "event_type": protocol.EventTyping,
		"channel_id": channelID.String(), "payload": json.RawMessage(payload),
	})
	return p.Client.Publish(ctx, protocol.ChannelName(channelID), env).Err()
}
