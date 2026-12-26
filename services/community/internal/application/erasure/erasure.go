// Package erasure is Community's step of the account erasure saga: on
// identity.user.deletion_started it removes the user from every community
// (short batches), archives communities they still own, cancels pending
// ownership transfers and answers community.user_erasure_completed.
package erasure

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// maxSteps bounds one message's work (~200 memberships per step).
const maxSteps = 500

// Consumer handles deletion_started. Idempotent: a replay finds nothing left
// to remove and answers again; Identity ignores duplicate answers.
type Consumer struct {
	Repo  ports.ErasureRepository
	Pause time.Duration
	Now   func() time.Time
}

func (c *Consumer) now() time.Time {
	if c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

// HandleMessage processes one SQS body (relay envelope, raw delivery).
func (c *Consumer) HandleMessage(ctx context.Context, body []byte) error {
	var env struct {
		EventType string          `json:"event_type"`
		Payload   json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.EventType != "identity.user.deletion_started" {
		return nil
	}
	var p struct {
		UserID    uuid.UUID `json:"user_id"`
		RequestID uuid.UUID `json:"request_id"`
		Services  []string  `json:"services"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil || p.UserID == uuid.Nil || p.RequestID == uuid.Nil {
		return nil
	}
	if len(p.Services) > 0 && !slices.Contains(p.Services, "community") {
		return nil
	}
	for i := 0; i < maxSteps; i++ {
		done, err := c.Repo.EraseUserStep(ctx, p.UserID, p.RequestID, c.now())
		if err != nil {
			return fmt.Errorf("erasure: step: %w", err) // redelivered; steps are idempotent
		}
		if done {
			obs.Logf(ctx, "erasure: request %s: memberships removed", p.RequestID)
			return nil
		}
		if c.Pause > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.Pause):
			}
		}
	}
	return fmt.Errorf("erasure: request %s not finished after %d steps", p.RequestID, maxSteps)
}
