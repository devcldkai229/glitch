// Command retention-worker applies channel retention jobs (plan M3, D-M5):
// it leases one job at a time and tombstones messages older than the job's
// cutoff, window by window. Safe to run several instances (SKIP LOCKED claim,
// lease checked on every window).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/retention"
	"github.com/jackc/pgx/v5/pgxpool"
)

const idlePoll = 10 * time.Second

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

	host, _ := os.Hostname()
	w := &retention.Worker{
		Repo:        postgres.NewInternalRepo(pool),
		Owner:       fmt.Sprintf("%s:%d", host, os.Getpid()),
		Lease:       2 * time.Minute,
		Window:      postgres.MaxTombstoneBatch,
		MaxAttempts: 10,
	}
	log.Printf("messaging retention-worker starting (owner=%s)", w.Owner)
	for {
		ran, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("retention-worker: %v", err)
		}
		if ran && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			log.Printf("messaging retention-worker stopped")
			return
		case <-time.After(idlePoll):
		}
	}
}
