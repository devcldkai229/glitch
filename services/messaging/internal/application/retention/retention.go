// Package retention implements channel message retention (plan M3, D-M5).
//
// Enqueue serves POST /internal/v1/channels/{cid}/retention-jobs: Community (or
// an operator tool) asks Messaging to tombstone the channel's messages older
// than cutoff_at. Worker runs in cmd/retention-worker and applies a leased job
// window by window on uq_messages_channel_seq; each window is one statement
// (tombstones + revision wipe + pin removal + attachment purge queue + one
// message.deleted event per message). Messages are tombstoned, never hard
// deleted, so the self-referencing reply/thread FKs stay valid (D-M5).
package retention

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// MinAge keeps retention away from live conversation: the cutoff must be at
// least this far in the past (guards against a mistyped "now").
const MinAge = time.Hour

// EnqueueInput is the request body plus path.
type EnqueueInput struct {
	CommunityID uuid.UUID
	ChannelID   uuid.UUID
	CutoffAt    time.Time
}

// Enqueue creates (or tightens) the channel's open job.
type Enqueue struct {
	Repo ports.RetentionRepository
	Now  func() time.Time
}

func now(f func() time.Time) time.Time {
	if f != nil {
		return f().UTC()
	}
	return time.Now().UTC()
}

// Handle validates and enqueues. community_id comes from the trusted internal caller.
func (h *Enqueue) Handle(ctx context.Context, in EnqueueInput) (ports.RetentionJob, error) {
	at := now(h.Now)
	if in.CommunityID == uuid.Nil || in.ChannelID == uuid.Nil || in.CutoffAt.IsZero() || in.CutoffAt.After(at.Add(-MinAge)) {
		return ports.RetentionJob{}, apperrors.ErrInvalidInput
	}
	job, err := h.Repo.EnqueueRetention(ctx, ports.EnqueueRetentionInput{
		JobID: uuid.Must(uuid.NewV7()), CommunityID: in.CommunityID, ChannelID: in.ChannelID,
		CutoffAt: in.CutoffAt.UTC(), Now: at,
	})
	if errors.Is(err, ports.ErrNotFound) {
		// The channel (or its open job) belongs to another community; nothing was written.
		return ports.RetentionJob{}, apperrors.ErrNotFound
	}
	if err != nil {
		return ports.RetentionJob{}, fmt.Errorf("retention: enqueue: %w", err)
	}
	return job, nil
}

// Worker processes one leased job at a time.
type Worker struct {
	Repo        ports.RetentionRepository
	Owner       string        // unique per process (host:pid)
	Lease       time.Duration // renewed by every window
	Window      int           // messages per statement (≤ 500)
	MaxAttempts int
	Now         func() time.Time
}

// RunOnce claims one due job and drives it to DONE, or until ctx ends or the
// lease is lost. ran=false means no job was due.
func (w *Worker) RunOnce(ctx context.Context) (ran bool, err error) {
	job, ok, err := w.Repo.ClaimRetention(ctx, w.Owner, w.Lease, now(w.Now))
	if err != nil || !ok {
		return false, err
	}
	for {
		if err := ctx.Err(); err != nil {
			return true, w.fail(job.ID, "interrupted")
		}
		ids := make([]uuid.UUID, w.Window)
		for i := range ids {
			ids[i] = uuid.Must(uuid.NewV7())
		}
		res, err := w.Repo.RetentionBatch(ctx, ports.RetentionBatchInput{
			JobID: job.ID, Owner: w.Owner, Window: w.Window, Lease: w.Lease, EventIDs: ids, Now: now(w.Now),
		})
		if errors.Is(err, ports.ErrLeaseLost) {
			return true, nil // another worker owns it now
		}
		if err != nil {
			_ = w.fail(job.ID, "batch_failed")
			return true, fmt.Errorf("retention: batch: %w", err)
		}
		if res.Done {
			return true, nil
		}
	}
}

func (w *Worker) fail(jobID uuid.UUID, code string) error {
	// Fresh context: the caller's may already be cancelled (shutdown).
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return w.Repo.FailRetention(ctx, jobID, w.Owner, w.MaxAttempts, code)
}
