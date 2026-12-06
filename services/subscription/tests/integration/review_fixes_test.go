package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/manage"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/paymentsim"
)

// A paid subscription grants nothing until its first invoice is paid; the
// payment rebuilds snapshots with the dunning+grace deadline.
func TestPaidSubscribeEntitlesOnlyAfterPayment(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	st := activePlus(t, e)
	if f := e.feature("USER", e.user, "community.owned_max"); f.Limit == nil || *f.Limit != 5 {
		t.Fatalf("unpaid ACTIVE must stay on FREE: %+v", f)
	}
	if _, err := e.pay.Handle(ctx, paymentsim.Input{Issuer: iss, Subject: "user", InvoiceID: st.OpenInvoice.ID,
		EventKey: uuid.Must(uuid.NewV7()), Outcome: "SUCCEEDED"}); err != nil {
		t.Fatal(err)
	}
	if f := e.feature("USER", e.user, "community.owned_max"); f.Limit == nil || *f.Limit != 50 {
		t.Fatalf("paid PLUS: %+v", f)
	}
	deadline := st.Sub.CurrentPeriodEnd.Add(10 * 24 * time.Hour)
	if n := e.count(`SELECT count(*) FROM subscription.entitlement_snapshots WHERE subscriber_id=$1
		AND (expires_at IS NULL OR abs(extract(epoch FROM expires_at - $2::timestamptz)) > 1)`, e.user, deadline); n != 0 {
		t.Fatalf("%d snapshots without the period+dunning+grace deadline", n)
	}
}

// An event key reused for another outcome or invoice is a mismatch, not a replay.
func TestPaymentEventKeyMismatch(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	st := activePlus(t, e)
	key := uuid.Must(uuid.NewV7())
	in := paymentsim.Input{Issuer: iss, Subject: "user", InvoiceID: st.OpenInvoice.ID, EventKey: key, Outcome: "FAILED"}
	if _, err := e.pay.Handle(ctx, in); err != nil {
		t.Fatal(err)
	}
	in.Outcome = "SUCCEEDED"
	if _, err := e.pay.Handle(ctx, in); !errors.Is(err, apperrors.ErrIdempotencyMismatch) {
		t.Fatalf("reused key, other outcome: %v", err)
	}
	// Someone else's invoice is invisible.
	in.Subject, in.EventKey = "owner", uuid.Must(uuid.NewV7())
	if _, err := e.pay.Handle(ctx, in); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("other user's invoice: %v", err)
	}
}

// Concurrent different events on one invoice serialize on the subscription
// lock (no 40P01) and exactly one settles it.
func TestConcurrentPaymentEventsNoDeadlock(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	st := activePlus(t, e)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		outcome := "SUCCEEDED"
		if i%2 == 1 {
			outcome = "FAILED"
		}
		go func() {
			defer wg.Done()
			_, err := e.pay.Handle(ctx, paymentsim.Input{Issuer: iss, Subject: "user", InvoiceID: st.OpenInvoice.ID,
				EventKey: uuid.Must(uuid.NewV7()), Outcome: outcome})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent payment event: %v", err)
		}
	}
	if n := e.count(`SELECT count(*) FROM subscription.invoices WHERE id=$1 AND status='PAID'`, st.OpenInvoice.ID); n != 1 {
		t.Fatal("invoice must end PAID")
	}
	if n := e.count(`SELECT count(*) FROM subscription.payment_simulator_events WHERE invoice_id=$1`, st.OpenInvoice.ID); n != 8 {
		t.Fatalf("events=%d", n)
	}
}

// A downgrade scheduled during the trial applies at trial end: the first
// billed period, invoice and next transition use the lower plan.
func TestTrialDowngradeAppliesAtTrialEnd(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	maxPlan, maxVersion := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := e.db.Exec(`INSERT INTO subscription.plans (id, code, name, scope, tier_rank, state, billing_period, price_minor, currency, trial_days, effective_from)
		VALUES ($1, 'COMMUNITY_MAX', 'Community Max', 'COMMUNITY', 20, 'ACTIVE', 'YEARLY', 9990000, 'VND', 14, now())`, maxPlan); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`INSERT INTO subscription.plan_versions (id, plan_id, revision, valid_from) VALUES ($1, $2, 1, now())`, maxVersion, maxPlan); err != nil {
		t.Fatal(err)
	}
	st, _, err := e.manage.Subscribe(ctx, manage.SubscribeInput{Issuer: iss, Subject: "owner", SubscriberType: "COMMUNITY",
		SubscriberID: e.community, PlanCode: "COMMUNITY_MAX", IdempotencyKey: uuid.Must(uuid.NewV7())})
	if err != nil || st.Sub.Status != "TRIALING" {
		t.Fatalf("trial: %v %v", st.Sub.Status, err)
	}
	st, err = e.manage.ChangePlan(ctx, manage.ChangePlanInput{CommandInput: manage.CommandInput{Issuer: iss, Subject: "owner",
		SubscriptionID: st.Sub.ID, ExpectedVersion: st.Sub.Version}, PlanCode: "COMMUNITY_PRO"})
	if err != nil || st.Sub.ScheduledPlanVersionID == nil {
		t.Fatalf("schedule downgrade: %v", err)
	}
	e.clock.Advance(15 * 24 * time.Hour)
	e.runWorker()
	st, err = e.store.Get(ctx, st.Sub.ID)
	if err != nil {
		t.Fatal(err)
	}
	if st.Plan.Code != "COMMUNITY_PRO" || st.Sub.ScheduledPlanVersionID != nil || st.Sub.Status != "ACTIVE" {
		t.Fatalf("after trial: plan=%s scheduled=%v status=%s", st.Plan.Code, st.Sub.ScheduledPlanVersionID, st.Sub.Status)
	}
	wantEnd := st.Sub.CurrentPeriodStart.AddDate(0, 1, 0) // PRO is monthly, MAX was yearly
	if !st.Sub.CurrentPeriodEnd.Equal(wantEnd) || st.Sub.NextTransitionAt == nil || !st.Sub.NextTransitionAt.Equal(wantEnd) {
		t.Fatalf("period end %v next %v, want %v", st.Sub.CurrentPeriodEnd, st.Sub.NextTransitionAt, wantEnd)
	}
	if st.OpenInvoice == nil || st.OpenInvoice.TotalMinor != st.Plan.PriceMinor {
		t.Fatalf("first invoice must bill PRO: %+v", st.OpenInvoice)
	}
}
