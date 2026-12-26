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
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/saga"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/inbound/sqsconsumer"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/paymentclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/erasure"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/lifecycle"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/payments"
	"github.com/devcldkai229/glitch/services/subscription/internal/sagas"
)

const idlePoll = 15 * time.Second

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "subscription", "worker")
	// Saga metrics (invoicepay.v1 runs here, GL-ADR-059): scraped as unit worker.
	obs.ServeMetrics(obsCtx, "127.0.0.1:9286")
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = flushObs(c)
	}()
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
	pool, err := pgwatch.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("db ping: %v", err)
	}
	store := postgres.NewStore(pool)
	w := &lifecycle.Worker{Store: store, Usage: store, Batch: 100}
	if q := os.Getenv("SQS_QUEUE_URL"); q != "" && *role == "all" {
		c, err := sqsconsumer.New(sqsconsumer.Config{
			Endpoint: os.Getenv("SQS_ENDPOINT"), Region: os.Getenv("SQS_REGION"), QueueURL: q,
			AccessKeyID: os.Getenv("SQS_ACCESS_KEY_ID"), SecretAccessKey: os.Getenv("SQS_SECRET_ACCESS_KEY"),
		})
		if err != nil {
			log.Fatalf("sqs: %v", err)
		}
		erase := &erasure.Consumer{Store: store}
		if pc := paymentclient.New(os.Getenv("PAYMENT_INTERNAL_URL"), os.Getenv("PAYMENT_INTERNAL_API_KEY")); pc != nil {
			erase.Cards = pc
		}
		go func() {
			log.Printf("subscription worker: consuming %s", q)
			_ = c.Run(ctx, erase.HandleMessage, 30*time.Second)
		}()
	}
	// Payments (GL-ADR-059): renewals, saga ticks (retries, deadlines,
	// crash recovery) and the orphan sweep.
	pay := &payments.Handler{Subs: store, Store: store, ReturnURL: os.Getenv("PAYMENT_RETURN_URL")}
	var orch *saga.Orchestrator
	if pc := paymentclient.New(os.Getenv("PAYMENT_INTERNAL_URL"), os.Getenv("PAYMENT_INTERNAL_API_KEY")); pc != nil {
		pay.Payments = pc
		orch = sagas.New(pool, pay, "worker")
	} else {
		log.Printf("subscription worker: Payment Service not configured; renewals off")
	}
	lastSweep := time.Time{}
	log.Printf("subscription worker starting (role=%s)", *role)
	for {
		busy := false
		if *role != "reservations" {
			n, err := w.Lifecycle(ctx)
			if err != nil && ctx.Err() == nil {
				log.Printf("worker: lifecycle: %v", err)
			}
			busy = busy || n > 0
			if orch != nil {
				if n, err := orch.Tick(ctx, 50); err != nil && ctx.Err() == nil {
					log.Printf("worker: sagas: %v", err)
				} else if n > 0 {
					busy = true
				}
				if time.Since(lastSweep) > 30*time.Second {
					lastSweep = time.Now()
					// Paid-but-not-activated gauges (GL-ADR-061).
					if err := saga.ObserveOpen(ctx, orch, "subscription"); err != nil && ctx.Err() == nil {
						log.Printf("worker: saga gauges: %v", err)
					}
					if _, err := pay.SweepOrphans(ctx, 50); err != nil && ctx.Err() == nil {
						log.Printf("worker: orphan attempts: %v", err)
					}
				}
			}
			// Renewals: open invoices are charged to the subscriber's default card.
			if c, err := pay.AutoCharge(ctx, 50); err != nil && ctx.Err() == nil {
				log.Printf("worker: auto-charge: %v", err)
			} else if c > 0 {
				log.Printf("worker: auto-charged %d invoice(s)", c)
			}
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
