// Package settle is the one domain path from a payment outcome to the
// subscription state (used by the simulator, PayOS and the card vault): the
// invoice is paid or the subscription enters dunning, in the same
// transaction as the outbox events (Store.PaymentEvent).
package settle

import (
	"errors"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/transition"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// Outcomes.
const (
	Succeeded = "SUCCEEDED"
	Failed    = "FAILED"
)

// Decide returns the PaymentEvent decision for outcome at now.
func Decide(outcome string, now time.Time) func(ports.SubState, ports.Invoice) (ports.SubChange, error) {
	return func(st ports.SubState, open ports.Invoice) (ports.SubChange, error) {
		if st.OpenInvoice == nil || st.OpenInvoice.ID != open.ID {
			return ports.SubChange{}, subscription.ErrNoChange
		}
		if outcome == Failed {
			step, err := subscription.PaymentFailed(st.Sub, now)
			if err != nil {
				return ports.SubChange{}, err
			}
			return transition.FromStep(st, step, now), nil
		}
		step, err := subscription.PaymentSucceeded(st.Sub, st.Plan.Monthly(), now)
		if errors.Is(err, subscription.ErrNoChange) {
			// Paid on time: the invoice is settled, the state is unchanged.
			// The first paid invoice is what grants a new subscription's
			// entitlements (Subscribe keeps FREE until then).
			return ports.SubChange{Status: st.Sub.Status, Cause: subscription.TransitionCausePayment,
				EventID: uuid.Must(uuid.NewV7()), PayOpenInvoice: true, Now: now,
				Snapshot: ports.SnapshotRebuild, SnapshotExpiresAt: transition.Deadline(st.Sub)}, nil
		}
		if err != nil {
			return ports.SubChange{}, err
		}
		ch := transition.FromStep(st, step, now)
		ch.PayOpenInvoice = true
		return ch, nil
	}
}
