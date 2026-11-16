package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/messaging/internal/relay"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	redisURL := os.Getenv("REDIS_URL")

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

	rdb, err := redisx.Open(ctx, redisURL)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	if rdb == nil {
		log.Fatal("REDIS_URL is required for outbox-relay")
	}
	defer func() { _ = rdb.Close() }()

	pub := &relay.MultiPublisher{
		Redis: &relay.RedisPublisher{Client: rdb},
		SNS:   relay.NoopSNS{},
	}
	runner := &relay.Runner{
		Pool:         pool,
		Publisher:    pub,
		Claimer:      &relay.Claimer{Pool: pool, Limit: 100},
		PollInterval: 500 * time.Millisecond,
		CleanupEvery: time.Minute,
		ListenChan:   "messaging_outbox",
	}

	log.Printf("messaging outbox-relay starting (listen=%s)", runner.ListenChan)
	if err := runner.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("relay: %v", err)
	}
	log.Printf("messaging outbox-relay stopped")
}
