// Package erasure is Messaging's step of the account erasure saga: on
// identity.user.deletion_started it queues one purge job, and the worker
// tombstones the user's messages in short, paced, resumable batches, then
// answers messaging.user_erasure_completed.
package erasure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

func now(f func() time.Time) time.Time {
	if f != nil {
		return f().UTC()
	}
	return time.Now().UTC()
}

// Consumer turns deletion_started events into purge jobs (idempotent).
type Consumer struct {
	Repo ports.ErasureRepository
	Now  func() time.Time
}

// HandleMessage processes one SQS body (relay envelope, raw delivery).
func (c *Consumer) HandleMessage(ctx context.Context, body []byte) error {
	var env struct {
		EventType string          `json:"event_type"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.EventType != "identity.user.deletion_started" {
		return nil // not ours: drop
	}
	var p struct {
		UserID    uuid.UUID `json:"user_id"`
		RequestID uuid.UUID `json:"request_id"`
		Services  []string  `json:"services"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil || p.UserID == uuid.Nil || p.RequestID == uuid.Nil {
		return nil
	}
	if len(p.Services) > 0 && !slices.Contains(p.Services, "messaging") {
		return nil // a re-emission for other services' pending steps
	}
	state, err := c.Repo.EnqueuePurge(ctx, p.UserID, p.RequestID, now(c.Now))
	if err != nil {
		return fmt.Errorf("erasure: enqueue: %w", err)
	}
	obs.Logf(ctx, "erasure: purge job for request %s is %s", p.RequestID, state)
	return nil
}

// Worker runs purge jobs. Batches are short transactions with a pause in
// between, so live traffic on the same channels is never starved.
type Worker struct {
	Repo        ports.ErasureRepository
	Owner       string
	Lease       time.Duration
	Batch       int           // ≤ 500
	Pause       time.Duration // between batches
	MaxAttempts int
	Now         func() time.Time
}

// RunOnce claims one job and runs it to completion (or failure).
func (w *Worker) RunOnce(ctx context.Context) (ran bool, err error) {
	job, ok, err := w.Repo.ClaimPurge(ctx, w.Owner, w.Lease, now(w.Now))
	if err != nil || !ok {
		return false, err
	}
	for {
		if err := ctx.Err(); err != nil {
			return true, w.fail(job.ID, "interrupted")
		}
		ids := make([]uuid.UUID, w.Batch)
		for i := range ids {
			ids[i] = uuid.Must(uuid.NewV7())
		}
		res, err := w.Repo.PurgeBatch(ctx, ports.ErasureBatchInput{
			JobID: job.ID, Owner: w.Owner, Limit: w.Batch, Lease: w.Lease, EventIDs: ids,
			CompletionEventID: uuid.Must(uuid.NewV7()), Now: now(w.Now),
		})
		if errors.Is(err, ports.ErrLeaseLost) {
			return true, nil
		}
		if err != nil {
			_ = w.fail(job.ID, "batch_failed")
			return true, fmt.Errorf("erasure: batch: %w", err)
		}
		if res.Done {
			obs.Logf(ctx, "erasure: request %s purged (%d messages)", job.RequestID, res.Total)
			return true, nil
		}
		if w.Pause > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(w.Pause):
			}
		}
	}
}

func (w *Worker) fail(jobID uuid.UUID, code string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return w.Repo.FailPurge(ctx, jobID, w.Owner, w.MaxAttempts, code)
}
