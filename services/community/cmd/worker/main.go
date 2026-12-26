// Command worker consumes Community's SQS queues:
//   - glitch-local-community: the account erasure saga step
//     (identity.user.deletion_started) and plan member limits (entitlement.changed);
//   - glitch-local-community-discovery: message/thread/member events folded
//     into the Home & Discover read models (GL-ADR-033), plus the scorer.
package main

import (
	"context"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/sqsconsumer"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/subscriptionclient"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovery"
	"github.com/devcldkai229/glitch/services/community/internal/application/erasure"
	"github.com/devcldkai229/glitch/services/community/internal/application/planlimits"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "community", "worker")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	q := os.Getenv("SQS_QUEUE_URL")
	if q == "" {
		log.Fatal("SQS_QUEUE_URL is required (glitch-local-community)")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := postgres.Open(ctx, postgres.OpenConfig{DatabaseURL: databaseURL, MaxConns: 4})
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()
	c, err := sqsconsumer.New(sqsconsumer.Config{
		Endpoint: os.Getenv("SQS_ENDPOINT"), Region: os.Getenv("SQS_REGION"), QueueURL: q,
		AccessKeyID: os.Getenv("SQS_ACCESS_KEY_ID"), SecretAccessKey: os.Getenv("SQS_SECRET_ACCESS_KEY"),
	})
	if err != nil {
		log.Fatalf("sqs: %v", err)
	}
	repo := postgres.NewCommunityRepo(db)
	erase := &erasure.Consumer{Repo: repo, Pause: 50 * time.Millisecond}
	var limits *planlimits.Consumer
	if u := os.Getenv("SUBSCRIPTION_INTERNAL_URL"); u != "" {
		limits = &planlimits.Consumer{Store: repo, Plans: &subscriptionclient.Client{
			BaseURL: strings.TrimRight(u, "/"), InternalKey: os.Getenv("SUBSCRIPTION_INTERNAL_API_KEY"),
			HTTP: obs.BreakerClient(3*time.Second, obs.NewBreaker("community", "subscription"))}}
	} else {
		log.Printf("community worker: SUBSCRIPTION_INTERNAL_URL unset; member limits not synced")
	}
	// Each handler ignores event types that are not its own.
	handle := func(ctx context.Context, body []byte) error {
		if err := erase.HandleMessage(ctx, body); err != nil {
			return err
		}
		if limits != nil {
			return limits.HandleMessage(ctx, body)
		}
		return nil
	}
	// Discovery: its own queue (never delays the erasure saga) and the scorer.
	if os.Getenv("DISCOVERY_DISABLED") != "1" {
		dq := os.Getenv("SQS_DISCOVERY_QUEUE_URL")
		if dq == "" {
			dq = strings.TrimRight(q, "/") + "-discovery"
		}
		dc, err := sqsconsumer.New(sqsconsumer.Config{
			Endpoint: os.Getenv("SQS_ENDPOINT"), Region: os.Getenv("SQS_REGION"), QueueURL: dq,
			AccessKeyID: os.Getenv("SQS_ACCESS_KEY_ID"), SecretAccessKey: os.Getenv("SQS_SECRET_ACCESS_KEY"),
		})
		if err != nil {
			log.Fatalf("discovery sqs: %v", err)
		}
		drepo := postgres.NewDiscoveryRepo(db)
		ingest := &discovery.Consumer{Repo: drepo, Guest: &discovery.GuestCatalog{Repo: repo, TTL: 5 * time.Minute}}
		go func() {
			log.Printf("community worker: consuming %s", dq)
			if err := dc.Run(ctx, ingest.HandleMessage, 2*time.Minute); err != nil && ctx.Err() == nil {
				log.Printf("discovery consumer stopped: %v", err)
			}
		}()
		go (&discovery.Scorer{Repo: drepo}).Run(ctx)
	}

	log.Printf("community worker: consuming %s", q)
	if err := c.Run(ctx, handle, 2*time.Minute); err != nil && ctx.Err() == nil {
		log.Fatalf("worker: %v", err)
	}
	log.Printf("community worker stopped")
}
