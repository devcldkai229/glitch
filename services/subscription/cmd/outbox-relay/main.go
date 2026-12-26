package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/cachedstore"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/snspub"
	"github.com/devcldkai229/glitch/services/subscription/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/subscription/internal/relay"
	"github.com/google/uuid"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "subscription", "outbox-relay")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	redisURL := os.Getenv("REDIS_URL")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := pgwatch.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("db ping: %v", err)
	}

	rdb, err := redisx.Open(ctx, redisURL)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	if rdb == nil {
		log.Fatal("REDIS_URL is required for outbox-relay")
	}
	defer func() { _ = rdb.Close() }()

	cache, err := cachex.FromEnvStrict(ctx, "subscription:")
	if err != nil {
		log.Fatalf("cache: %v", err)
	}
	defer func() { _ = cache.Close() }()

	pub := &relay.MultiPublisher{Redis: &relay.RedisPublisher{Client: rdb}, SNS: relay.NoopSNS{}}
	if topic := os.Getenv("SNS_TOPIC_ARN"); topic != "" {
		sp, err := snspub.New(snspub.Config{
			Endpoint: os.Getenv("SNS_ENDPOINT"), Region: os.Getenv("SNS_REGION"), TopicARN: topic,
			AccessKeyID: os.Getenv("SNS_ACCESS_KEY_ID"), SecretAccessKey: os.Getenv("SNS_SECRET_ACCESS_KEY"),
		})
		if err != nil {
			log.Fatalf("sns: %v", err)
		}
		pub.SNS = sp
		log.Printf("sns: durable events → %s", topic)
	} else {
		log.Printf("sns: SNS_TOPIC_ARN unset, Redis-only relay")
	}
	runner := &relay.Runner{
		Pool:         pool,
		Publisher:    pub,
		Claimer:      &relay.Claimer{Pool: pool, Limit: 100, BeforePublish: invalidator(cache)},
		PollInterval: 500 * time.Millisecond,
		CleanupEvery: time.Minute,
		ListenChan:   "subscription_outbox",
	}

	log.Printf("subscription outbox-relay starting (listen=%s)", runner.ListenChan)
	if err := runner.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("relay: %v", err)
	}
	log.Printf("subscription outbox-relay stopped")
}

// invalidator bumps the subscriber's entitlement epoch before publishing.
func invalidator(cache *cachex.Cache) func(context.Context, relay.Envelope) error {
	if cache == nil {
		return nil
	}
	return func(ctx context.Context, env relay.Envelope) error {
		var p struct {
			SubscriberType string `json:"subscriber_type"`
			SubscriberID   string `json:"subscriber_id"`
		}
		_ = json.Unmarshal(env.Payload, &p)
		id, err := uuid.Parse(p.SubscriberID)
		if err != nil {
			return nil
		}
		return cachedstore.Invalidate(ctx, cache, env.EventType, p.SubscriberType, id)
	}
}
