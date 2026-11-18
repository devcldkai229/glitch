// Package manage serves the paid-state commands: #4 subscribe, #5 change plan,
// #6 cancel, #7 resume (subscription-api-plan §3.1, §4.2). Every command is
// authorized for the subscriber (access.Manage), decided on the locked state
// and applied in one transaction by the store.
package manage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/access"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/transition"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/google/uuid"
)

// Handler holds the dependencies of all four commands.
type Handler struct {
	Users     ports.UserResolver
	Community ports.CommunityAuthz
	Store     ports.SubscriptionStore
	Now       func() time.Time
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func mapStoreErr(err error) error {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return apperrors.ErrNotFound
	case errors.Is(err, ports.ErrVersion):
		return apperrors.ErrVersion
	case errors.Is(err, ports.ErrCurrentExists):
		return apperrors.ErrAlreadyCurrent
	case errors.Is(err, ports.ErrIdempotencyMismatch):
		return apperrors.ErrIdempotencyMismatch
	case errors.Is(err, ports.ErrTrialUsed):
		// HasHistory raced a concurrent subscribe; the client retries and gets
		// the paid (no-trial) path.
		return apperrors.ErrConflict
	}
	return err
}

// SubscribeInput is #4. IdempotencyKey comes from the Idempotency-Key header.
type SubscribeInput struct {
	Issuer, Subject string
	SubscriberType  string
	SubscriberID    uuid.UUID
	PlanCode        string
	IdempotencyKey  uuid.UUID
}

// Subscribe starts a paid subscription: TRIALING when the plan has a trial
// and the subscriber never had a subscription, otherwise ACTIVE with an
// ISSUED invoice. created=false is an idempotent replay of the same request.
func (h *Handler) Subscribe(ctx context.Context, in SubscribeInput) (ports.SubState, bool, error) {
	if in.IdempotencyKey == uuid.Nil || in.SubscriberID == uuid.Nil || in.PlanCode == "" {
		return ports.SubState{}, false, apperrors.ErrInvalidInput
	}
	actor, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return ports.SubState{}, false, err
	}
	if err := access.Subscriber(ctx, h.Community, actor, in.SubscriberType, in.SubscriberID, access.Manage); err != nil {
		return ports.SubState{}, false, err
	}
	plan, err := h.Store.PlanByCode(ctx, in.PlanCode)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.SubState{}, false, apperrors.ErrInvalidInput
	}
	if err != nil {
		return ports.SubState{}, false, err
	}
	if plan.Scope != in.SubscriberType || plan.PriceMinor == 0 {
		return ports.SubState{}, false, apperrors.ErrInvalidInput // FREE is the default, not a subscription
	}
	hadOne, err := h.Store.HasHistory(ctx, in.SubscriberType, in.SubscriberID)
	if err != nil {
		return ports.SubState{}, false, err
	}
	now := h.now()
	ch := ports.SubChange{Cause: subscription.TransitionCauseSubscribe, EventID: in.IdempotencyKey,
		ActorUserID: &actor, Now: now}
	if plan.TrialDays != nil && *plan.TrialDays > 0 && !hadOne {
		end := now.AddDate(0, 0, *plan.TrialDays)
		ch.Status, ch.PeriodStart, ch.PeriodEnd, ch.TrialEnd, ch.NextTransitionAt = subscription.StatusTrialing, &now, &end, &end, &end
		deadline := subscription.EntitlementDeadline(end)
		ch.Snapshot, ch.SnapshotExpiresAt = ports.SnapshotRebuild, &deadline
	} else {
		end := subscription.PeriodEnd(now, plan.Monthly())
		ch.Status, ch.PeriodStart, ch.PeriodEnd, ch.NextTransitionAt = subscription.StatusActive, &now, &end, &end
		ch.IssueInvoice = transition.PlanInvoice(plan, now, end)
		// No trial: entitlements start when the first invoice is paid (#12).
		ch.Snapshot = ports.SnapshotKeep
	}
	st, created, err := h.Store.Subscribe(ctx, ports.SubscribeInput{
		SubscriptionID: uuid.Must(uuid.NewV7()), IdempotencyKey: in.IdempotencyKey,
		SubscriberType: in.SubscriberType, SubscriberID: in.SubscriberID, Plan: plan, ActorUserID: actor, Change: ch,
	})
	if err != nil {
		return ports.SubState{}, false, mapStoreErr(err)
	}
	if !created && (string(st.Sub.SubscriberType) != in.SubscriberType || st.Sub.SubscriberID != in.SubscriberID ||
		st.Plan.Code != in.PlanCode) {
		return ports.SubState{}, false, apperrors.ErrIdempotencyMismatch
	}
	return st, created, nil
}

// CommandInput addresses an existing subscription with If-Match.
type CommandInput struct {
	Issuer, Subject string
	SubscriptionID  uuid.UUID
	ExpectedVersion int64
}

// authorize loads the subscription and checks Manage access before any lock.
func (h *Handler) authorize(ctx context.Context, in CommandInput) (uuid.UUID, error) {
	if in.SubscriptionID == uuid.Nil || in.ExpectedVersion <= 0 {
		return uuid.Nil, apperrors.ErrInvalidInput
	}
	actor, err := access.Actor(ctx, h.Users, in.Issuer, in.Subject)
	if err != nil {
		return uuid.Nil, err
	}
	st, err := h.Store.Get(ctx, in.SubscriptionID)
	if err != nil {
		return uuid.Nil, mapStoreErr(err)
	}
	if err := access.Subscriber(ctx, h.Community, actor, string(st.Sub.SubscriberType), st.Sub.SubscriberID, access.Manage); err != nil {
		return uuid.Nil, err
	}
	return actor, nil
}

func (h *Handler) mutate(ctx context.Context, in CommandInput, actor uuid.UUID, decide func(ports.SubState, time.Time) (ports.SubChange, error)) (ports.SubState, error) {
	expected := in.ExpectedVersion
	st, err := h.Store.Mutate(ctx, in.SubscriptionID, &expected, func(st ports.SubState) (ports.SubChange, error) {
		now := h.now()
		ch, err := decide(st, now)
		if err != nil {
			return ports.SubChange{}, err
		}
		ch.ActorUserID, ch.Now = &actor, now
		if ch.EventID == uuid.Nil {
			ch.EventID = uuid.Must(uuid.NewV7())
		}
		return ch, nil
	})
	if err != nil {
		return ports.SubState{}, mapStoreErr(err)
	}
	return st, nil
}

// ChangePlanInput is #5.
type ChangePlanInput struct {
	CommandInput
	PlanCode string
}

// ChangePlan upgrades immediately (prorated invoice when ACTIVE) or schedules a
// downgrade for the period end (DOWNGRADE applied by the lifecycle worker).
func (h *Handler) ChangePlan(ctx context.Context, in ChangePlanInput) (ports.SubState, error) {
	actor, err := h.authorize(ctx, in.CommandInput)
	if err != nil {
		return ports.SubState{}, err
	}
	target, err := h.Store.PlanByCode(ctx, in.PlanCode)
	if errors.Is(err, ports.ErrNotFound) {
		return ports.SubState{}, apperrors.ErrInvalidInput
	}
	if err != nil {
		return ports.SubState{}, err
	}
	return h.mutate(ctx, in.CommandInput, actor, func(st ports.SubState, now time.Time) (ports.SubChange, error) {
		s := st.Sub
		if s.Status != subscription.StatusTrialing && s.Status != subscription.StatusActive {
			return ports.SubChange{}, apperrors.ErrConflict // settle dunning first
		}
		if target.Scope != string(s.SubscriberType) || target.PriceMinor == 0 {
			return ports.SubChange{}, apperrors.ErrInvalidInput // cancel instead of "changing" to FREE
		}
		ch := ports.SubChange{Status: s.Status}
		switch {
		case target.VersionID == st.Plan.VersionID:
			if s.ScheduledPlanVersionID == nil {
				return ports.SubChange{}, subscription.ErrNoChange
			}
			// Back to the current plan: drop the scheduled downgrade.
			ch.Cause, ch.ClearScheduled = subscription.TransitionCauseUpgrade, true
		case target.TierRank > st.Plan.TierRank:
			if st.OpenInvoice != nil {
				return ports.SubChange{}, apperrors.ErrConflict // pay the open invoice first
			}
			ch.Cause, ch.PlanVersionID, ch.ClearScheduled = subscription.TransitionCauseUpgrade, &target.VersionID, true
			ch.Snapshot = ports.SnapshotRebuild
			ch.SnapshotExpiresAt = transition.Deadline(s)
			if s.Status == subscription.StatusActive {
				if amount := subscription.Prorate(st.Plan.PriceMinor, target.PriceMinor, s.CurrentPeriodStart, s.CurrentPeriodEnd, now); amount > 0 {
					ch.IssueInvoice = &ports.InvoiceDraft{
						PeriodStart: now, PeriodEnd: s.CurrentPeriodEnd, Currency: target.Currency,
						Lines: []ports.InvoiceLine{{
							Description: fmt.Sprintf("Upgrade %s → %s (prorated)", st.Plan.Name, target.Name),
							Quantity:    "1", UnitPriceMinor: amount, AmountMinor: amount,
						}},
					}
				}
			}
		default:
			ch.Cause, ch.ScheduledPlanVersionID = subscription.TransitionCauseDowngrade, &target.VersionID
		}
		return ch, nil
	})
}

// CancelInput is #6.
type CancelInput struct {
	CommandInput
	AtPeriodEnd bool
}

// Cancel ends the subscription now, or at the end of the period/trial. A
// scheduled cancel keeps entitlements, with snapshots expiring at that end.
func (h *Handler) Cancel(ctx context.Context, in CancelInput) (ports.SubState, error) {
	actor, err := h.authorize(ctx, in.CommandInput)
	if err != nil {
		return ports.SubState{}, err
	}
	return h.mutate(ctx, in.CommandInput, actor, func(st ports.SubState, now time.Time) (ports.SubChange, error) {
		s := st.Sub
		if !s.Status.Current() {
			return ports.SubChange{}, subscription.ErrNoChange // already ended: idempotent
		}
		if !in.AtPeriodEnd {
			return ports.SubChange{Status: subscription.StatusCanceled, Cause: subscription.TransitionCauseCancel,
				CanceledAt: &now, ClearNextTransition: true, VoidOpenInvoice: true, Snapshot: ports.SnapshotClear}, nil
		}
		if s.Status != subscription.StatusTrialing && s.Status != subscription.StatusActive {
			return ports.SubChange{}, apperrors.ErrConflict // no "period end" while dunning: cancel now
		}
		if s.CancelAtPeriodEnd {
			return ports.SubChange{}, subscription.ErrNoChange
		}
		end := s.CurrentPeriodEnd
		yes := true
		return ports.SubChange{Status: s.Status, Cause: subscription.TransitionCauseCancel, CancelAtPeriodEnd: &yes,
			ClearScheduled: true, Snapshot: ports.SnapshotRebuild, SnapshotExpiresAt: &end}, nil
	})
}

// Resume (#7) withdraws a scheduled cancel.
func (h *Handler) Resume(ctx context.Context, in CommandInput) (ports.SubState, error) {
	actor, err := h.authorize(ctx, in)
	if err != nil {
		return ports.SubState{}, err
	}
	return h.mutate(ctx, in, actor, func(st ports.SubState, now time.Time) (ports.SubChange, error) {
		s := st.Sub
		if s.Status != subscription.StatusTrialing && s.Status != subscription.StatusActive {
			return ports.SubChange{}, apperrors.ErrConflict
		}
		if !s.CancelAtPeriodEnd {
			return ports.SubChange{}, subscription.ErrNoChange
		}
		if !now.Before(s.CurrentPeriodEnd) {
			return ports.SubChange{}, apperrors.ErrConflict // already ended; the worker cancels it
		}
		no := false
		s.CancelAtPeriodEnd = false
		return ports.SubChange{Status: s.Status, Cause: subscription.TransitionCauseResume, CancelAtPeriodEnd: &no,
			Snapshot: ports.SnapshotRebuild, SnapshotExpiresAt: transition.Deadline(s)}, nil
	})
}
