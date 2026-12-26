// Broadcast outbox relay (GL-ADR-040): publishes broadcast.started /
// broadcast.ended to the LocalStack domain-events topic.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"github.com/devcldkai229/glitch/services/broadcast/internal/relay"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	topic := os.Getenv("SNS_TOPIC_ARN")
	if topic == "" {
		log.Fatal("SNS_TOPIC_ARN is required: Broadcast events have no other consumer path")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	flush := obs.Setup(ctx, "broadcast", "outbox-relay")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flush(c)
	}()
	obs.ServeMetrics(ctx, "127.0.0.1:9293")

	pcfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	pcfg.MaxConns = 4
	pool, err := pgwatch.Open(ctx, pcfg)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("db ping: %v", err)
	}
	pub, err := relay.NewSNS(relay.SNSConfig{
		Endpoint: os.Getenv("SNS_ENDPOINT"), Region: os.Getenv("SNS_REGION"), TopicARN: topic,
		AccessKeyID: os.Getenv("SNS_ACCESS_KEY_ID"), SecretAccessKey: os.Getenv("SNS_SECRET_ACCESS_KEY"),
	})
	if err != nil {
		log.Fatalf("sns: %v", err)
	}
	r := &relay.Relay{Pool: pool, Publisher: pub, Limit: 100}

	poll := time.NewTicker(500 * time.Millisecond)
	defer poll.Stop()
	cleanup := time.NewTicker(10 * time.Minute)
	defer cleanup.Stop()
	log.Printf("broadcast outbox-relay → %s", topic)
	for {
		select {
		case <-ctx.Done():
			log.Printf("broadcast outbox-relay stopped")
			return
		case <-poll.C:
			r.Drain(ctx)
		case <-cleanup.C:
			if n, err := r.Cleanup(ctx); err != nil {
				log.Printf("relay: cleanup: %v", err)
			} else if n > 0 {
				log.Printf("relay: cleanup deleted %d events", n)
			}
		}
	}
}
