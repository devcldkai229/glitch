// Command deletion-worker runs Identity's part of the account erasure saga:
// it starts requests whose grace period ended (legal hold excluded), re-emits
// stale ones, and consumes the owning services' completion events from SQS
// (glitch-local-identity) to finalise the profile as DELETED.
package main

import (
	"context"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/inbound/sqsconsumer"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cachedrepo"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/erasure"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/cachex"
)

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "identity", "deletion-worker")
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

	db, err := postgres.Open(ctx, postgres.OpenConfig{DatabaseURL: databaseURL, MaxConns: 4})
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()
	cache, err := cachex.FromEnvStrict(ctx, "identity:")
	if err != nil {
		log.Fatalf("cache: %v", err)
	}
	defer func() { _ = cache.Close() }()

	profiles := postgres.NewProfileRepo(db)
	host, _ := os.Hostname()
	p := &erasure.Processor{
		Store:    postgres.NewDeletionRepo(db),
		Profiles: profiles,
		Evict:    &cachedrepo.Profiles{ProfileRepository: profiles, Cache: cache},
		Owner:    fmt.Sprintf("%s-%d", host, os.Getpid()),
		Batch:    20,
	}

	if q := os.Getenv("SQS_QUEUE_URL"); q != "" {
		c, err := sqsconsumer.New(sqsconsumer.Config{
			Endpoint: os.Getenv("SQS_ENDPOINT"), Region: os.Getenv("SQS_REGION"), QueueURL: q,
			AccessKeyID: os.Getenv("SQS_ACCESS_KEY_ID"), SecretAccessKey: os.Getenv("SQS_SECRET_ACCESS_KEY"),
		})
		if err != nil {
			log.Fatalf("sqs: %v", err)
		}
		go func() {
			log.Printf("deletion-worker: consuming completions from %s", q)
			_ = c.Run(ctx, p.HandleMessage, 30*time.Second)
		}()
	} else {
		log.Printf("deletion-worker: SQS_QUEUE_URL unset; requests start but never complete")
	}

	start := time.NewTicker(15 * time.Second)
	defer start.Stop()
	reemit := time.NewTicker(5 * time.Minute)
	defer reemit.Stop()
	log.Printf("identity deletion-worker started")
	for {
		if _, err := p.StartDue(ctx); err != nil {
			log.Printf("deletion-worker: %v", err)
		}
		select {
		case <-ctx.Done():
			log.Printf("identity deletion-worker stopped")
			return
		case <-reemit.C:
			if err := p.Reemit(ctx); err != nil {
				log.Printf("deletion-worker: reemit: %v", err)
			}
		case <-start.C:
		}
	}
}
