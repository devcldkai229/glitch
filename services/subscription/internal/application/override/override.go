// Package override grants or extends a plan outside billing (GL-ADR-068,
// four-eyes): no invoice, and a granted plan ends by itself.
package override

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
)

// MaxDays bounds one override.
const MaxDays = 365

// Handler grants plans.
type Handler struct {
	Store ports.SubscriptionStore
	Now   func() time.Time
}

// Input is one approved override. Key makes it happen once.
type Input struct {
	SubscriberType string
	SubscriberID   uuid.UUID
	PlanCode       string
	Days           int
	Key            uuid.UUID
}

// Grant extends the current subscription when it is on the plan, or starts
// one that ends after Days. A subscriber on another plan, or one that owes
// money, is a conflict: billing decides there.
func (h *Handler) Grant(ctx context.Context, in Input) (ports.SubState, error) {
	if in.SubscriberID == uuid.Nil || in.Key == uuid.Nil || in.Days < 1 || in.Days > MaxDays {
		return ports.SubState{}, apperrors.ErrInvalidInput
	}
	plan, err := h.Store.PlanByCode(ctx, in.PlanCode)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.SubState{}, apperrors.ErrInvalidInput
	}
	if err != nil {
		return ports.SubState{}, err
	}
	if plan.Scope != in.SubscriberType || plan.PriceMinor == 0 {
		return ports.SubState{}, apperrors.ErrInvalidInput
	}
	now := time.Now().UTC()
	if h.Now != nil {
		now = h.Now().UTC()
	}
	cur, err := h.Store.CurrentFor(ctx, in.SubscriberType, in.SubscriberID)
	if err != nil && !errors.Is(err, ports.ErrNotFound) {
		return ports.SubState{}, err
	}
	if cur != nil {
		return h.Store.Mutate(ctx, cur.Sub.ID, nil, func(st ports.SubState) (ports.SubChange, error) {
			s := st.Sub
			if st.Plan.VersionID != plan.VersionID || st.OpenInvoice != nil ||
				(s.Status != subscription.StatusActive && s.Status != subscription.StatusTrialing) {
				return ports.SubChange{}, apperrors.ErrConflict
			}
			end := s.CurrentPeriodEnd.AddDate(0, 0, in.Days)
			deadline := end
			if !s.CancelAtPeriodEnd {
				deadline = subscription.EntitlementDeadline(end)
			}
			ch := ports.SubChange{Status: s.Status, Cause: subscription.TransitionCauseRenewal, EventID: in.Key, Now: now,
				PeriodEnd: &end, NextTransitionAt: &end, Snapshot: ports.SnapshotRebuild, SnapshotExpiresAt: &deadline}
			if s.Status == subscription.StatusTrialing {
				ch.TrialEnd = &end
			}
			return ch, nil
		})
	}
	end := now.AddDate(0, 0, in.Days)
	yes := true
	st, _, err := h.Store.Subscribe(ctx, ports.SubscribeInput{
		SubscriptionID: uuid.Must(uuid.NewV7()), IdempotencyKey: in.Key,
		SubscriberType: in.SubscriberType, SubscriberID: in.SubscriberID, Plan: plan,
		Change: ports.SubChange{Status: subscription.StatusActive, Cause: subscription.TransitionCauseSubscribe, EventID: in.Key, Now: now,
			PeriodStart: &now, PeriodEnd: &end, NextTransitionAt: &end, CancelAtPeriodEnd: &yes,
			Snapshot: ports.SnapshotRebuild, SnapshotExpiresAt: &end},
	})
	if errors.Is(err, ports.ErrCurrentExists) {
		return ports.SubState{}, apperrors.ErrConflict
	}
	return st, err
}
