// Package livebus talks to the Realtime live lane's Redis (redis-live, db 0,
// GL-ADR-041): control frames on rt:live:{broadcast}, viewer counters
// rt:live:{broadcast}:viewers:{node} with a TTL (no roster, no per-heartbeat row).
package livebus

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Bus implements ports.LiveBus.
type Bus struct{ Client *redis.Client }

// Channel is the live lane stream of one broadcast.
func Channel(broadcast uuid.UUID) string { return "rt:live:" + broadcast.String() }

// Publish sends one control frame (ended, moderation, settings).
func (b *Bus) Publish(ctx context.Context, broadcast uuid.UUID, frame map[string]any) error {
	raw, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	return b.Client.Publish(ctx, Channel(broadcast), raw).Err()
}

// Viewers sums the per-node counters that are still alive.
func (b *Bus) Viewers(ctx context.Context, broadcast uuid.UUID) (int, error) {
	var cursor uint64
	total := 0
	for {
		keys, next, err := b.Client.Scan(ctx, cursor, Channel(broadcast)+":viewers:*", 100).Result()
		if err != nil {
			return 0, err
		}
		if len(keys) > 0 {
			vals, err := b.Client.MGet(ctx, keys...).Result()
			if err != nil {
				return 0, err
			}
			for _, v := range vals {
				if s, ok := v.(string); ok {
					n, _ := strconv.Atoi(s)
					total += n
				}
			}
		}
		if next == 0 {
			return total, nil
		}
		cursor = next
	}
}
