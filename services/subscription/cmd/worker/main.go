// Command worker runs the Subscription background roles (plan §3.3):
//
//	worker --role=lifecycle      trial end, renewal, scheduled changes, dunning, expiry
//	worker --role=reservations   expire quota leases
//	worker --role=all            both (default; local development)
//
// Several instances are safe: each subscription is re-decided on its locked
// row and reservations are claimed with SKIP LOCKED.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/lifecycle"
	"github.com/jackc/pgx/v5/pgxpool"
)

const idlePoll = 15 * time.Second

func main() {
	role := flag.String("role", "all", "lifecycle | reservations | all")
	flag.Parse()
	if *role != "lifecycle" && *role != "reservations" && *role != "all" {
		log.Fatalf("unknown --role=%q", *role)
	}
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
	store := postgres.NewStore(pool)
	w := &lifecycle.Worker{Store: store, Usage: store, Batch: 100}
	log.Printf("subscription worker starting (role=%s)", *role)
	for {
		busy := false
		if *role != "reservations" {
			n, err := w.Lifecycle(ctx)
			if err != nil && ctx.Err() == nil {
				log.Printf("worker: lifecycle: %v", err)
			}
			busy = busy || n > 0
		}
		if *role != "lifecycle" {
			n, err := w.Reservations(ctx)
			if err != nil && ctx.Err() == nil {
				log.Printf("worker: reservations: %v", err)
			}
			busy = busy || n > 0
		}
		if busy {
			continue
		}
		select {
		case <-ctx.Done():
			log.Printf("subscription worker stopped")
			return
		case <-time.After(idlePoll):
		}
	}
}
