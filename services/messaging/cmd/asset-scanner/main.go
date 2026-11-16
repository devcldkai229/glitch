// Command asset-scanner is the D-M3 attachment scanner STUB for local/dev.
// It is NOT an antivirus: MIME sniff + allowlist + image header only.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/s3store"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/scanasset"
	"github.com/devcldkai229/glitch/services/messaging/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

const idlePoll = 2 * time.Second

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	storage := config.LoadStorage()
	if !storage.Configured() {
		log.Fatal("S3_ENDPOINT and S3_BUCKET are required for asset-scanner")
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
	store, err := s3store.New(s3store.Config{
		Endpoint: storage.Endpoint, PresignEndpoint: storage.PresignEndpoint, Region: storage.Region,
		Bucket: storage.Bucket, AccessKeyID: storage.AccessKeyID, SecretAccessKey: storage.SecretAccessKey,
		PresignTTL: storage.PresignTTL,
	})
	if err != nil {
		log.Fatalf("s3: %v", err)
	}

	h := &scanasset.Handler{Repo: postgres.NewAssetRepo(pool), Store: store}
	log.Printf("asset-scanner starting — STUB, NOT antivirus (MIME sniff + allowlist only, D-M3)")
	for {
		n, err := h.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("asset-scanner: %v", err)
		}
		if n > 0 && err == nil {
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
