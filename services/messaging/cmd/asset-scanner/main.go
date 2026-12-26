// Command asset-scanner is the D-M3 attachment scanner STUB for local/dev.
// It is NOT an antivirus: MIME sniff + allowlist + image header only.
// It also runs the D-M5 purge janitor: storage objects of attachments whose
// message was tombstoned are deleted and their assets marked PURGED.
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

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/purgeassets"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/scanasset"
	"github.com/devcldkai229/glitch/services/messaging/internal/config"
)

const idlePoll = 2 * time.Second

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "messaging", "asset-scanner")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
	storage := config.LoadStorage()
	if !storage.Configured() {
		// Attachments are optional locally (the API answers 503 on upload routes),
		// so a missing S3 config disables the scanner instead of failing run-all.
		log.Printf("asset-scanner: S3_ENDPOINT/S3_BUCKET unset, scanner disabled")
		return
	}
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
	store, err := s3store.New(s3store.Config{
		Mode: storage.Mode, Profile: storage.Profile, Endpoint: storage.Endpoint, PresignEndpoint: storage.PresignEndpoint, Region: storage.Region,
		Bucket: storage.Bucket, AccessKeyID: storage.AccessKeyID, SecretAccessKey: storage.SecretAccessKey,
		PresignTTL: storage.PresignTTL,
	})
	if err != nil {
		log.Fatalf("s3: %v", err)
	}

	h := &scanasset.Handler{Repo: postgres.NewAssetRepo(pool), Store: store}
	janitor := &purgeassets.Janitor{Repo: postgres.NewInternalRepo(pool), Store: store, Batch: 50, Lease: 5 * time.Minute}
	log.Printf("asset-scanner starting — STUB, NOT antivirus (MIME sniff + allowlist only, D-M3); purge janitor on")
	for {
		n, err := h.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("asset-scanner: %v", err)
		}
		purged, perr := janitor.RunOnce(ctx)
		if perr != nil && ctx.Err() == nil {
			log.Printf("asset-scanner: purge: %v", perr)
		}
		if (n > 0 && err == nil) || (purged > 0 && perr == nil) {
			continue // drain the backlog without waiting
		}
		select {
		case <-ctx.Done():
			log.Printf("asset-scanner stopped")
			return
		case <-time.After(idlePoll):
		}
	}
}
