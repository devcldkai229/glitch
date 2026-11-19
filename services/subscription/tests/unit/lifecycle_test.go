package unit_test

import (
	"errors"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/subscription/internal/domain/subscription"
	"github.com/google/uuid"
)

var t0 = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

func TestDueTrialEndsIntoActiveOrCanceled(t *testing.T) {
	t.Parallel()
	end := at(7 * 24 * time.Hour)
	s := subscription.Subscription{Status: subscription.StatusTrialing, TrialEnd: &end, CurrentPeriodEnd: end}
	if _, err := subscription.Due(s, true, false, end.Add(-time.Second)); !errors.Is(err, subscription.ErrNoChange) {
		t.Fatalf("before trial end: %v", err)
	}
	step, err := subscription.Due(s, true, false, end.Add(time.Hour))
	if err != nil || step.To != subscription.StatusActive || step.Cause != subscription.TransitionCauseTrialEnd ||
		!step.IssueInvoice || step.NewPeriodStart == nil || !step.NewPeriodStart.Equal(end) ||
		!step.NextTransitionAt.Equal(end.AddDate(0, 1, 0)) {
		t.Fatalf("trial end: %+v %v", step, err)
	}
	s.CancelAtPeriodEnd = true
	step, err = subscription.Due(s, true, false, end)
	if err != nil || step.To != subscription.StatusCanceled || !step.EndsEntitlements || step.IssueInvoice {
		t.Fatalf("canceled during trial: %+v %v", step, err)
	}
}

func TestDueActiveRenewalDowngradeCancelDunning(t *testing.T) {
	t.Parallel()
	end := at(30 * 24 * time.Hour)
	s := subscription.Subscription{Status: subscription.StatusActive, CurrentPeriodStart: t0, CurrentPeriodEnd: end}
	if _, err := subscription.Due(s, true, false, at(time.Hour)); !errors.Is(err, subscription.ErrNoChange) {
		t.Fatal("mid-period must not transition")
	}
	step, err := subscription.Due(s, true, false, end)
	if err != nil || step.Cause != subscription.TransitionCauseRenewal || !step.IssueInvoice || !step.NewPeriodStart.Equal(end) {
		t.Fatalf("renewal: %+v %v", step, err)
	}
	// Yearly plans renew a year later.
	step, _ = subscription.Due(s, false, false, end)
	if !step.NextTransitionAt.Equal(end.AddDate(1, 0, 0)) {
		t.Fatalf("yearly: %v", step.NextTransitionAt)
	}
	sched := uuid.Must(uuid.NewV7())
	s.ScheduledPlanVersionID = &sched
	step, _ = subscription.Due(s, true, false, end)
	if step.Cause != subscription.TransitionCauseDowngrade || !step.ApplyScheduledPlan {
		t.Fatalf("scheduled downgrade: %+v", step)
	}
	// Unpaid period: dunning instead of a second invoice.
	step, _ = subscription.Due(s, true, true, end)
	if step.To != subscription.StatusPastDue || step.IssueInvoice || !step.NextTransitionAt.Equal(end.Add(subscription.DunningPeriod)) {
		t.Fatalf("unpaid: %+v", step)
	}
	s.CancelAtPeriodEnd = true
	step, _ = subscription.Due(s, true, true, end)
	if step.To != subscription.StatusCanceled || !step.EndsEntitlements {
		t.Fatalf("cancel at period end wins: %+v", step)
	}
}

func TestDueDunningGraceExpiry(t *testing.T) {
	t.Parallel()
	next := at(time.Hour)
	s := subscription.Subscription{Status: subscription.StatusPastDue, NextTransitionAt: &next}
	if _, err := subscription.Due(s, true, true, at(time.Minute)); !errors.Is(err, subscription.ErrNoChange) {
		t.Fatal("past due before deadline")
	}
	step, err := subscription.Due(s, true, true, next)
	if err != nil || step.To != subscription.StatusGrace || step.GraceUntil == nil ||
		!step.GraceUntil.Equal(next.Add(subscription.GracePeriod)) || step.EndsEntitlements {
		t.Fatalf("grace: %+v %v", step, err)
	}
	until := *step.GraceUntil
	g := subscription.Subscription{Status: subscription.StatusGrace, GraceUntil: &until}
	step, err = subscription.Due(g, true, true, until)
	if err != nil || step.To != subscription.StatusExpired || step.Cause != subscription.TransitionCauseExpiry || !step.EndsEntitlements {
		t.Fatalf("expiry: %+v %v", step, err)
	}
	for _, st := range []subscription.Status{subscription.StatusCanceled, subscription.StatusExpired} {
		if _, err := subscription.Due(subscription.Subscription{Status: st}, true, false, at(1000*time.Hour)); !errors.Is(err, subscription.ErrNoChange) {
			t.Fatalf("%s is terminal", st)
		}
	}
}

func TestPaymentOutcomes(t *testing.T) {
	t.Parallel()
	end := at(30 * 24 * time.Hour)
	active := subscription.Subscription{Status: subscription.StatusActive, CurrentPeriodEnd: end}
	if _, err := subscription.PaymentSucceeded(active, true, at(time.Hour)); !errors.Is(err, subscription.ErrNoChange) {
		t.Fatal("on-time payment changes no state")
	}
	step, err := subscription.PaymentFailed(active, at(time.Hour))
	if err != nil || step.To != subscription.StatusPastDue {
		t.Fatalf("failed: %+v %v", step, err)
	}
	past := subscription.Subscription{Status: subscription.StatusPastDue, CurrentPeriodEnd: end}
	if _, err := subscription.PaymentFailed(past, at(time.Hour)); !errors.Is(err, subscription.ErrNoChange) {
		t.Fatal("a second failure changes nothing")
	}
	step, _ = subscription.PaymentSucceeded(past, true, at(time.Hour))
	if step.To != subscription.StatusActive || step.IssueInvoice || !step.NextTransitionAt.Equal(end) {
		t.Fatalf("paid within period: %+v", step)
	}
	late := at(40 * 24 * time.Hour)
	step, _ = subscription.PaymentSucceeded(subscription.Subscription{Status: subscription.StatusGrace, CurrentPeriodEnd: end}, true, late)
	if step.To != subscription.StatusActive || !step.IssueInvoice || !step.NewPeriodStart.Equal(late) {
		t.Fatalf("paid after period: %+v", step)
	}
}

func TestProrate(t *testing.T) {
	t.Parallel()
	start, end := t0, t0.AddDate(0, 0, 30)
	if got := subscription.Prorate(500, 2000, start, end, start.AddDate(0, 0, 15)); got != 750 {
		t.Fatalf("half period: %d", got)
	}
	if got := subscription.Prorate(2000, 500, start, end, start); got != 0 {
		t.Fatalf("downgrade is never charged: %d", got)
	}
	if got := subscription.Prorate(500, 2000, start, end, end.Add(time.Hour)); got != 0 {
		t.Fatalf("after period: %d", got)
	}
}
