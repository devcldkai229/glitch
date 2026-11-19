// Command worker consumes Community's SQS queue (glitch-local-community):
// the account erasure saga step (identity.user.deletion_started).
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/sqsconsumer"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/erasure"
)

func main() {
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
	erase := &erasure.Consumer{Repo: postgres.NewCommunityRepo(db), Pause: 50 * time.Millisecond}
	handle := func(ctx context.Context, body []byte) error {
		return erase.HandleMessage(ctx, body)
	}
	log.Printf("community worker: consuming %s", q)
	if err := c.Run(ctx, handle, 2*time.Minute); err != nil && ctx.Err() == nil {
		log.Fatalf("worker: %v", err)
	}
	log.Printf("community worker stopped")
}
