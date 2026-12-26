// Publishing outbox relay (GL-ADR-038 M3b): publishes glint.* events to the
// LocalStack domain-events topic and announces engagement changes of
// discoverable Glints once a minute (glint.engagement → Discovery trending);
// the same tick expires due Signals.
package main

import (
	"context"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/publishing/internal/relay"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "publishing", "outbox-relay")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	topic := os.Getenv("SNS_TOPIC_ARN")
	if topic == "" {
		log.Fatal("SNS_TOPIC_ARN is required: Publishing events have no other consumer path")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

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
	store := &postgres.Store{Pool: pool}

	poll := time.NewTicker(500 * time.Millisecond)
	defer poll.Stop()
	engagement := time.NewTicker(time.Minute)
	defer engagement.Stop()
	cleanup := time.NewTicker(10 * time.Minute)
	defer cleanup.Stop()
	log.Printf("publishing outbox-relay → %s", topic)
	for {
		select {
		case <-ctx.Done():
			log.Printf("publishing outbox-relay stopped")
			return
		case <-poll.C:
			r.Drain(ctx)
		case <-engagement.C:
			// Signals (design §3.1): due ones become EXPIRED and leave every surface.
			if n, err := store.ExpireSignals(ctx, time.Now().UTC(), 500); err != nil {
				log.Printf("relay: expire signals: %v", err)
			} else if n > 0 {
				log.Printf("relay: %d signals expired", n)
			}
			n, err := relay.EmitEngagement(ctx, pool, time.Now().UTC())
			if err != nil {
				log.Printf("relay: engagement: %v", err)
			} else if n > 0 {
				log.Printf("relay: engagement announced for %d glints", n)
			}
		case <-cleanup.C:
			if n, err := r.Cleanup(ctx); err != nil {
				log.Printf("relay: cleanup: %v", err)
			} else if n > 0 {
				log.Printf("relay: cleanup deleted %d events", n)
			}
		}
	}
}
