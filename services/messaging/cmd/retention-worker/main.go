// Command retention-worker applies channel retention jobs (plan M3, D-M5):
// it leases one job at a time and tombstones messages older than the job's
// cutoff, window by window. Safe to run several instances (SKIP LOCKED claim,
// lease checked on every window).
package main

import (
	"context"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/obs"
	"github.com/devcldkai229/glitch/libs/go/platform/obs/pgwatch"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/sqsconsumer"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/erasure"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/retention"
	"github.com/jackc/pgx/v5/pgxpool"
)

const idlePoll = 10 * time.Second

func main() {
	// Observability (GL-ADR-049/050): JSON logs, traces when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	obsCtx, obsStop := context.WithCancel(context.Background())
	defer obsStop()
	flushObs := obs.Setup(obsCtx, "messaging", "retention-worker")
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

	pool, err := pgwatch.New(ctx, databaseURL)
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
	// Account erasure (identity.user.deletion_started): same binary, its own
	// job table and loop, so retention and erasure never block each other.
	ew := &erasure.Worker{
		Repo:        postgres.NewErasureRepo(postgres.NewInternalRepo(pool)),
		Owner:       w.Owner,
		Lease:       2 * time.Minute,
		Batch:       postgres.MaxTombstoneBatch,
		Pause:       100 * time.Millisecond,
		MaxAttempts: 10,
	}
	go runErasure(ctx, ew)
	if q := os.Getenv("ERASURE_SQS_QUEUE_URL"); q != "" {
		c, err := sqsconsumer.New(sqsconsumer.Config{
			Endpoint: os.Getenv("SQS_ENDPOINT"), Region: os.Getenv("SQS_REGION"), QueueURL: q,
			AccessKeyID: os.Getenv("SQS_ACCESS_KEY_ID"), SecretAccessKey: os.Getenv("SQS_SECRET_ACCESS_KEY"),
		})
		if err != nil {
			log.Fatalf("sqs: %v", err)
		}
		consumer := &erasure.Consumer{Repo: ew.Repo}
		go func() {
			log.Printf("erasure: consuming deletion_started from %s", q)
			_ = c.Run(ctx, consumer.HandleMessage, 30*time.Second)
		}()
	} else {
		log.Printf("erasure: ERASURE_SQS_QUEUE_URL unset; no account erasure jobs will be queued")
	}
	go purgeEvidence(ctx, pool)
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

// purgeEvidence removes report evidence that expired, or whose author was
// erased while no report of it is open (hourly).
func purgeEvidence(ctx context.Context, pool *pgxpool.Pool) {
	for {
		if _, err := pool.Exec(ctx, `DELETE FROM messaging.report_evidence e WHERE e.purge_after < now()
			OR (EXISTS (SELECT 1 FROM messaging.user_content_purge_jobs j WHERE j.user_id = e.author_user_id AND j.state = 'DONE')
			    AND NOT EXISTS (SELECT 1 FROM messaging.message_reports r WHERE r.message_id = e.message_id AND r.state = 'OPEN'))`); err != nil && ctx.Err() == nil {
			obs.Logf(ctx, "report evidence purge: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

func runErasure(ctx context.Context, w *erasure.Worker) {
	for {
		ran, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			obs.Logf(ctx, "erasure-worker: %v", err)
		}
		if ran && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(idlePoll):
		}
	}
}
