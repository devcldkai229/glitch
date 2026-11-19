// Package purgeassets deletes the storage objects of attachments whose message
// was tombstoned (user/moderator delete, retention, account deletion — D-M5).
// The tombstone statement queues the asset (PURGE_PENDING); this janitor leases
// due rows, deletes objects outside any transaction, then marks them PURGED.
// A failed delete is retried after the lease; DeleteObject is idempotent.
package purgeassets

import (
	"context"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// Janitor runs one purge pass.
type Janitor struct {
	Repo  ports.PurgeRepository
	Store ports.ObjectDeleter
	Batch int
	Lease time.Duration
}

// RunOnce purges up to Batch objects; it returns how many were purged.
func (j *Janitor) RunOnce(ctx context.Context) (int, error) {
	jobs, err := j.Repo.LeasePurge(ctx, j.Batch, j.Lease)
	if err != nil {
		return 0, fmt.Errorf("purgeassets: lease: %w", err)
	}
	done := make([]uuid.UUID, 0, len(jobs))
	var firstErr error
	for _, job := range jobs {
		if err := j.Store.DeleteObject(ctx, job.ObjectKey); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue // retried after the lease expires
		}
		done = append(done, job.AssetID)
	}
	if err := j.Repo.MarkPurged(ctx, done); err != nil {
		return 0, fmt.Errorf("purgeassets: mark: %w", err)
	}
	if firstErr != nil {
		return len(done), fmt.Errorf("purgeassets: delete object: %w", firstErr)
	}
	return len(done), nil
}
