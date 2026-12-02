package relay

import (
	"context"
	"encoding/json"

	"github.com/redis/go-redis/v9"
)

// Publisher fans out an envelope to ephemeral and durable buses.
type Publisher interface {
	Publish(ctx context.Context, redisChannel string, env Envelope) error
}

// RedisPublisher PUBLISHes JSON envelopes to Redis Pub/Sub channels.
type RedisPublisher struct {
	Client *redis.Client
}

// Publish implements Publisher.
func (p *RedisPublisher) Publish(ctx context.Context, redisChannel string, env Envelope) error {
	if p == nil || p.Client == nil {
		return ErrRedisUnavailable
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return p.Client.Publish(ctx, redisChannel, raw).Err()
}

// NoopSNS is used when SNS_TOPIC_ARN is unset (Redis-only relay).
type NoopSNS struct{}

// PublishSNS is intentionally a no-op.
func (NoopSNS) PublishSNS(context.Context, Envelope) error { return nil }

// MultiPublisher publishes to Redis (realtime) and then SNS (durable consumers).
// Either failure fails the event, which the claimer retries with backoff. Redis
// goes first so an SNS/LocalStack outage never delays live delivery; the retry
// re-publishes to Redis, which is harmless (clients dedupe by seq, consumers by
// event_id).
type MultiPublisher struct {
	Redis Publisher
	SNS   interface {
		PublishSNS(ctx context.Context, env Envelope) error
	}
}

// Publish implements Publisher.
func (m *MultiPublisher) Publish(ctx context.Context, redisChannel string, env Envelope) error {
	if m.Redis != nil {
		if err := m.Redis.Publish(ctx, redisChannel, env); err != nil {
			return err
		}
	}
	if m.SNS != nil {
		if err := m.SNS.PublishSNS(ctx, env); err != nil {
			return err
		}
	}
	return nil
}

// FanoutPublisher publishes one event to several Redis channels but to the
// durable bus only once (DM events go to both participants' streams).
type FanoutPublisher interface {
	PublishFanout(ctx context.Context, redisChannels []string, env Envelope) error
}

// PublishFanout implements FanoutPublisher.
func (m *MultiPublisher) PublishFanout(ctx context.Context, redisChannels []string, env Envelope) error {
	if m.Redis != nil {
		for _, ch := range redisChannels {
			if err := m.Redis.Publish(ctx, ch, env); err != nil {
				return err
			}
		}
	}
	if m.SNS != nil {
		return m.SNS.PublishSNS(ctx, env)
	}
	return nil
}

// ErrRedisUnavailable is returned when Redis is not configured.
var ErrRedisUnavailable = errRedisUnavailable{}

type errRedisUnavailable struct{}

func (errRedisUnavailable) Error() string { return "relay: redis unavailable" }

// RecordingPublisher captures publishes for tests.
type RecordingPublisher struct {
	Calls []struct {
		Channel  string
		Envelope Envelope
	}
	Err error
}

// Publish records the call.
func (r *RecordingPublisher) Publish(_ context.Context, redisChannel string, env Envelope) error {
	if r.Err != nil {
		return r.Err
	}
	r.Calls = append(r.Calls, struct {
		Channel  string
		Envelope Envelope
	}{Channel: redisChannel, Envelope: env})
	return nil
}
