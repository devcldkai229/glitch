// Command outbox-relay publishes notification.outbox_events to the
// recipient's Redis stream rt:user:{uid} (in-app push, N4). Notification has
// no durable SNS consumers, so it is Redis-only.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/notification/internal/relay"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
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

	runner := &relay.Runner{
		Pool:         pool,
		Publisher:    &relay.MultiPublisher{Redis: &relay.RedisPublisher{Client: rdb}, SNS: relay.NoopSNS{}},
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
