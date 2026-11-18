// Package lifecycle is the cmd/worker roles (plan §3.3):
//   - lifecycle: due subscriptions (idx_subscriptions_due) move through trial
//     end, renewal, scheduled downgrade/cancel, dunning, grace and expiry;
//   - reservations: expired quota leases return their units.
//
// Each subscription is decided again on the locked row, so two workers (or a
// worker racing an API call) never apply the same transition twice.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/transition"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
)

// Worker runs one pass of a role.
type Worker struct {
	Store ports.SubscriptionStore
	Usage ports.UsageStore
	Batch int
	Now   func() time.Time
}

func (w *Worker) now() time.Time {
	if w.Now != nil {
		return w.Now().UTC()
	}
	return time.Now().UTC()
}

func (w *Worker) batch() int {
	if w.Batch <= 0 {
		return 100
	}
	return w.Batch
}

// Lifecycle applies every due transition once; it returns how many changed.
func (w *Worker) Lifecycle(ctx context.Context) (int, error) {
	now := w.now()
	ids, err := w.Store.DueSubscriptionIDs(ctx, now, w.batch())
	if err != nil {
		return 0, fmt.Errorf("lifecycle: due: %w", err)
	}
	changed := 0
	var firstErr error
	for _, id := range ids {
		applied := false
		_, err := w.Store.Mutate(ctx, id, nil, func(st ports.SubState) (ports.SubChange, error) {
			monthly := st.Plan.Monthly()
			if st.Sub.ScheduledPlanVersionID != nil && st.ScheduledPlan != nil {
				monthly = st.ScheduledPlan.Monthly()
			}
			step, err := subscription.Due(st.Sub, monthly, st.OpenInvoice != nil, now)
			if err != nil {
				return ports.SubChange{}, err
			}
			applied = true
			return transition.FromStep(st, step, now), nil
		})
		if err != nil && !errors.Is(err, ports.ErrNotFound) {
			if firstErr == nil {
				firstErr = fmt.Errorf("lifecycle: %s: %w", id, err)
			}
			continue
		}
		if applied {
			changed++
		}
	}
	return changed, firstErr
}

// Reservations expires stale quota leases.
func (w *Worker) Reservations(ctx context.Context) (int, error) {
	return w.Usage.ExpireReservations(ctx, w.now(), w.batch())
}
