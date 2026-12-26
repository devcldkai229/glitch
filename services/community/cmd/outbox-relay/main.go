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

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/cachedrepo"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/snspub"
	"github.com/devcldkai229/glitch/services/community/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/community/internal/relay"
	"github.com/google/uuid"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "community", "outbox-relay")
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

	// Invalidation must not silently stop while the API keeps caching:
	// a configured but unreachable cache tier is a startup failure.
	cache, err := cachex.FromEnvStrict(ctx, "community:")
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
		ListenChan:   "community_outbox",
	}

	log.Printf("community outbox-relay starting (listen=%s)", runner.ListenChan)
	if err := runner.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("relay: %v", err)
	}
	log.Printf("community outbox-relay stopped")
}

// invalidator bumps cache epochs for each event before it is published, so a
// client refetching after the realtime event reads fresh data.
func invalidator(cache *cachex.Cache) func(context.Context, relay.Envelope) error {
	if cache == nil {
		return nil
	}
	return func(ctx context.Context, env relay.Envelope) error {
		var p struct {
			UserID      string `json:"user_id"`
			OwnerUserID string `json:"owner_user_id"`
			FromUserID  string `json:"from_user_id"`
			ToUserID    string `json:"to_user_id"`
			Slug        string `json:"slug"`
		}
		_ = json.Unmarshal(env.Payload, &p)
		cid, _ := uuid.Parse(env.CommunityID)
		var users []uuid.UUID
		for _, raw := range []string{p.UserID, p.OwnerUserID, p.FromUserID, p.ToUserID} {
			if id, err := uuid.Parse(raw); err == nil {
				users = append(users, id)
			}
		}
		slug := ""
		if env.EventType == "community.created" {
			slug = p.Slug
		}
		return cachedrepo.Invalidate(ctx, cache, env.EventType, cid, users, slug)
	}
}
