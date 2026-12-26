// Command outbox-relay publishes notification.outbox_events to the
// recipient's Redis stream rt:user:{uid} (in-app push, N4). Notification has
// one durable SNS event (the account erasure answer); the rest is Redis-only.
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

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/snspub"
	"github.com/devcldkai229/glitch/services/notification/internal/relay"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "notification", "outbox-relay")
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
	rdb, err := redisx.Open(ctx, os.Getenv("REDIS_URL"))
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	if rdb == nil {
		log.Fatal("REDIS_URL is required for outbox-relay")
	}
	defer func() { _ = rdb.Close() }()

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
	}
	runner := &relay.Runner{
		Pool:         pool,
		Publisher:    pub,
		Claimer:      &relay.Claimer{Pool: pool, Limit: 100},
		PollInterval: 500 * time.Millisecond,
		CleanupEvery: time.Minute,
		ListenChan:   "notification_outbox",
	}
	log.Printf("notification outbox-relay starting (listen=%s)", runner.ListenChan)
	if err := runner.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("relay: %v", err)
	}
	log.Printf("notification outbox-relay stopped")
}
