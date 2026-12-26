// Command outbox-relay publishes identity.outbox_events to Redis (rt:user)
// and, for durable types, to SNS (LocalStack): the account erasure saga.
package main

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/snspub"
	"github.com/devcldkai229/glitch/services/identity/internal/relay"
	"github.com/redis/go-redis/v9"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "identity", "outbox-relay")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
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

	pub := &relay.MultiPublisher{SNS: relay.NoopSNS{}}
	if raw := os.Getenv("REDIS_URL"); raw != "" {
		opt, err := redis.ParseURL(raw)
		if err != nil {
			log.Fatalf("redis: %v", err)
		}
		rdb := redis.NewClient(opt)
		defer func() { _ = rdb.Close() }()
		pub.Redis = &relay.RedisPublisher{Client: rdb}
	}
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
		log.Printf("sns: SNS_TOPIC_ARN unset; erasure events stay local (saga will not progress)")
	}
	runner := &relay.Runner{
		Pool:         pool,
		Publisher:    pub,
		Claimer:      &relay.Claimer{Pool: pool, Limit: 100},
		PollInterval: 500 * time.Millisecond,
		CleanupEvery: time.Minute,
		ListenChan:   "identity_outbox",
	}
	log.Printf("identity outbox-relay starting (listen=%s)", runner.ListenChan)
	if err := runner.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("relay: %v", err)
	}
	log.Printf("identity outbox-relay stopped")
}
