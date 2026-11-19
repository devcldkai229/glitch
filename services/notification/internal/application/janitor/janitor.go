// Package janitor applies retention (D-N3): rows older than 90 days are
// deleted, unread rows older than 30 days are marked read. Batched so one
// sweep never holds long locks.
package janitor

import (
	"context"
	"time"

	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

// Policy (D-N3, placeholder until the owner confirms).
const (
	Retention = 90 * 24 * time.Hour
	AutoRead  = 30 * 24 * time.Hour
	Batch     = 1000
	// MaxBatchesPerSweep bounds one sweep; the next sweep continues.
	MaxBatchesPerSweep = 50
)

// Janitor sweeps the inbox.
type Janitor struct {
	Store ports.Store
	Now   func() time.Time
}

// Sweep runs one retention pass and reports rows deleted and auto-read.
func (j *Janitor) Sweep(ctx context.Context) (deleted, autoRead int64, err error) {
	now := time.Now().UTC()
	if j.Now != nil {
		now = j.Now().UTC()
	}
	for i := 0; i < MaxBatchesPerSweep; i++ {
		n, err := j.Store.DeleteOlderThan(ctx, now.Add(-Retention), Batch)
		if err != nil {
			return deleted, autoRead, err
		}
		deleted += n
		if n < Batch {
			break
		}
	}
	for i := 0; i < MaxBatchesPerSweep; i++ {
		n, err := j.Store.AutoReadOlderThan(ctx, now.Add(-AutoRead), Batch, now)
		if err != nil {
			return deleted, autoRead, err
		}
		autoRead += n
		if n < Batch {
			break
		}
	}
	return deleted, autoRead, nil
}
