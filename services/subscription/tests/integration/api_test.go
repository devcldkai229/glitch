package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/billing"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/entitlements"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/lifecycle"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/manage"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/paymentsim"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/quota"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/devcldkai229/glitch/services/subscription/migrations"
)

// clock is a controllable "now" shared by every handler of one env.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type env struct {
	t         *testing.T
	db        *sql.DB
	pool      *pgxpool.Pool
	store     *postgres.Store
	clock     *clock
	user      uuid.UUID
	owner     uuid.UUID
	mod       uuid.UUID
	community uuid.UUID
	manage    *manage.Handler
	billing   *billing.Handler
	pay       *paymentsim.Handler
	worker    *lifecycle.Worker
	quota     *quota.Handler
	resolver  *entitlements.Resolver
}

const iss = "https://cognito.test/pool"

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS subscription`); err != nil {
		t.Fatal(err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("subscription.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	e := &env{t: t, db: db, pool: pool, store: postgres.NewStore(pool),
		clock: &clock{t: time.Now().UTC().Truncate(time.Microsecond)},
		user:  uuid.Must(uuid.NewV7()), owner: uuid.Must(uuid.NewV7()), mod: uuid.Must(uuid.NewV7()),
		community: uuid.Must(uuid.NewV7())}
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(iss, "user"):  {ID: e.user, Status: "ACTIVE"},
		identityclient.Key(iss, "owner"): {ID: e.owner, Status: "ACTIVE"},
		identityclient.Key(iss, "mod"):   {ID: e.mod, Status: "ACTIVE"},
	}}
	community := &communityclient.Memory{Decisions: map[string]ports.CommunityDecision{
		communityclient.Key(e.owner, e.community): {Allowed: true, IsOwner: true},
		communityclient.Key(e.mod, e.community):   {Allowed: true},
	}}
	e.resolver = &entitlements.Resolver{Store: e.store, Catalog: e.store, Now: e.clock.Now}
	e.manage = &manage.Handler{Users: users, Community: community, Store: e.store, Now: e.clock.Now}
	e.billing = &billing.Handler{Users: users, Community: community, Store: e.store, Usage: e.store, Resolver: e.resolver, Now: e.clock.Now}
	e.pay = &paymentsim.Handler{Enabled: true, Users: users, Community: community, Store: e.store, Now: e.clock.Now}
	e.worker = &lifecycle.Worker{Store: e.store, Usage: e.store, Now: e.clock.Now}
	e.quota = &quota.Handler{Usage: e.store, Resolver: e.resolver, Now: e.clock.Now}
	return e
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) feature(subType string, id uuid.UUID, key string) entitlements.Feature {
	e.t.Helper()
	r, err := e.resolver.Resolve(context.Background(), subType, id, []string{key})
	if err != nil {
		e.t.Fatal(err)
	}
	return r.Features[key]
}

func (e *env) runWorker() int {
	e.t.Helper()
	n, err := e.worker.Lifecycle(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestSubscribeTrialLifecycleToExpiry(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	if f := e.feature("USER", e.user, "community.owned_max"); !f.Allowed || f.Limit == nil || *f.Limit != 5 {
		t.Fatalf("FREE default: %+v", f)
	}
	key := uuid.Must(uuid.NewV7())
	in := manage.SubscribeInput{Issuer: iss, Subject: "user", SubscriberType: "USER", SubscriberID: e.user, PlanCode: "PLUS", IdempotencyKey: key}
	st, created, err := e.manage.Subscribe(ctx, in)
	if err != nil || !created || st.Sub.Status != "TRIALING" || st.OpenInvoice != nil {
		t.Fatalf("subscribe: %+v created=%v %v", st.Sub, created, err)
	}
	if f := e.feature("USER", e.user, "community.owned_max"); *f.Limit != 50 {
		t.Fatalf("PLUS during trial: %+v", f)
	}
	// Idempotent replay: same subscription, nothing new written.
	again, created, err := e.manage.Subscribe(ctx, in)
	if err != nil || created || again.Sub.ID != st.Sub.ID {
		t.Fatalf("replay: %v %v", created, err)
	}
	if n := e.count(`SELECT count(*) FROM subscription.subscriptions`); n != 1 {
		t.Fatalf("subscriptions=%d", n)
	}
	// Someone else cannot subscribe for this user.
	other := in
	other.Subject, other.IdempotencyKey = "mod", uuid.Must(uuid.NewV7())
	if _, _, err := e.manage.Subscribe(ctx, other); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("subscribe for another user: %v", err)
	}

	// Trial ends → ACTIVE with an ISSUED invoice.
	e.clock.Advance(8 * 24 * time.Hour)
	if n := e.runWorker(); n != 1 {
		t.Fatalf("worker changed %d", n)
	}
	st, _ = e.store.Get(ctx, st.Sub.ID)
	if st.Sub.Status != "ACTIVE" || st.OpenInvoice == nil || st.OpenInvoice.TotalMinor != 99000 {
		t.Fatalf("after trial: %+v invoice=%+v", st.Sub.Status, st.OpenInvoice)
	}
	if n := e.runWorker(); n != 0 {
		t.Fatal("a second pass must not transition again")
	}

	// Unpaid at period end → PAST_DUE → GRACE (entitlements keep, expiring) → EXPIRED.
	e.clock.Advance(31 * 24 * time.Hour)
	e.runWorker()
	st, _ = e.store.Get(ctx, st.Sub.ID)
	if st.Sub.Status != "PAST_DUE" || e.count(`SELECT count(*) FROM subscription.invoices WHERE status='ISSUED'`) != 1 {
		t.Fatalf("past due: %s", st.Sub.Status)
	}
	e.clock.Advance(4 * 24 * time.Hour)
	e.runWorker()
	st, _ = e.store.Get(ctx, st.Sub.ID)
	if st.Sub.Status != "GRACE" || st.Sub.GraceUntil == nil {
		t.Fatalf("grace: %s", st.Sub.Status)
	}
	if f := e.feature("USER", e.user, "community.owned_max"); *f.Limit != 50 {
		t.Fatal("grace keeps the paid entitlements")
	}
	// F-038: past grace_until the entitlement is gone even before the worker runs.
	e.clock.Advance(8 * 24 * time.Hour)
	if f := e.feature("USER", e.user, "community.owned_max"); *f.Limit != 5 {
		t.Fatalf("expired snapshot still served: %+v", f)
	}
	e.runWorker()
	st, _ = e.store.Get(ctx, st.Sub.ID)
	if st.Sub.Status != "EXPIRED" || e.count(`SELECT count(*) FROM subscription.entitlement_snapshots WHERE subscriber_id=$1`, e.user) != 0 ||
		e.count(`SELECT count(*) FROM subscription.invoices WHERE status='VOID'`) != 1 {
		t.Fatalf("expired: %s", st.Sub.Status)
	}

	// A new subscription after expiry gets no second trial.
	st2, created, err := e.manage.Subscribe(ctx, manage.SubscribeInput{Issuer: iss, Subject: "user", SubscriberType: "USER",
		SubscriberID: e.user, PlanCode: "PLUS", IdempotencyKey: uuid.Must(uuid.NewV7())})
	if err != nil || !created || st2.Sub.Status != "ACTIVE" || st2.OpenInvoice == nil {
		t.Fatalf("resubscribe: %+v %v", st2.Sub.Status, err)
	}
	events := e.count(`SELECT count(*) FROM subscription.outbox_events WHERE event_type='entitlement.changed'`)
	if events < 3 {
		t.Fatalf("entitlement.changed events=%d", events)
	}
	if n := e.count(`SELECT count(*) FROM subscription.outbox_events WHERE payload->>'user_id' IS NULL`); n != 0 {
		t.Fatal("user-subscriber events must carry user_id for rt:user routing")
	}
}

func TestConcurrentSubscribeOneWins(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, conflict := 0, 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, created, err := e.manage.Subscribe(ctx, manage.SubscribeInput{Issuer: iss, Subject: "owner", SubscriberType: "COMMUNITY",
				SubscriberID: e.community, PlanCode: "COMMUNITY_PRO", IdempotencyKey: uuid.Must(uuid.NewV7())})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil && created:
				ok++
			case errors.Is(err, apperrors.ErrAlreadyCurrent):
				conflict++
			default:
				t.Errorf("unexpected: %v %v", created, err)
			}
		}()
	}
	wg.Wait()
	if ok != 1 || conflict != 9 {
		t.Fatalf("SX-1: ok=%d conflict=%d", ok, conflict)
	}
	// A moderator reads community billing but cannot change it.
	if _, err := e.billing.Billing(ctx, billing.Principal{Issuer: iss, Subject: "mod"}, "COMMUNITY", e.community); err != nil {
		t.Fatalf("mod read: %v", err)
	}
	if _, _, err := e.manage.Subscribe(ctx, manage.SubscribeInput{Issuer: iss, Subject: "mod", SubscriberType: "COMMUNITY",
		SubscriberID: e.community, PlanCode: "COMMUNITY_PRO", IdempotencyKey: uuid.Must(uuid.NewV7())}); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("mod subscribe: %v", err)
	}
	if _, err := e.billing.Billing(ctx, billing.Principal{Issuer: iss, Subject: "user"}, "COMMUNITY", e.community); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("stranger read: %v", err)
	}
}

func activePlus(t *testing.T, e *env) ports.SubState {
	t.Helper()
	// Use an earlier subscription to consume the trial, so PLUS starts ACTIVE.
	ctx := context.Background()
	st, _, err := e.manage.Subscribe(ctx, manage.SubscribeInput{Issuer: iss, Subject: "user", SubscriberType: "USER",
		SubscriberID: e.user, PlanCode: "PLUS", IdempotencyKey: uuid.Must(uuid.NewV7())})
	if err != nil {
		t.Fatal(err)
	}
	st, err = e.manage.Cancel(ctx, manage.CancelInput{CommandInput: manage.CommandInput{Issuer: iss, Subject: "user",
		SubscriptionID: st.Sub.ID, ExpectedVersion: st.Sub.Version}, AtPeriodEnd: false})
	if err != nil || st.Sub.Status != "CANCELED" {
		t.Fatalf("cancel trial: %v %v", st.Sub.Status, err)
	}
	st, _, err = e.manage.Subscribe(ctx, manage.SubscribeInput{Issuer: iss, Subject: "user", SubscriberType: "USER",
		SubscriberID: e.user, PlanCode: "PLUS", IdempotencyKey: uuid.Must(uuid.NewV7())})
	if err != nil || st.Sub.Status != "ACTIVE" {
		t.Fatalf("active PLUS: %v %v", st.Sub.Status, err)
	}
	return st
}

func TestPaymentEventsIdempotentAndOrdered(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	st := activePlus(t, e)
	inv := st.OpenInvoice.ID
	pay := func(outcome string, key uuid.UUID) paymentsim.Result {
		t.Helper()
		r, err := e.pay.Handle(ctx, paymentsim.Input{Issuer: iss, Subject: "user", InvoiceID: inv, EventKey: key, Outcome: outcome})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	failed := uuid.Must(uuid.NewV7())
	r := pay("FAILED", failed)
	if r.State.Sub.Status != "PAST_DUE" {
		t.Fatalf("failed: %s", r.State.Sub.Status)
	}
	succeeded := uuid.Must(uuid.NewV7())
	for i := 0; i < 5; i++ { // F-036: the same event 5 times
		r = pay("SUCCEEDED", succeeded)
	}
	if r.State.Sub.Status != "ACTIVE" || r.Invoice.Status != "PAID" || !r.Duplicate {
		t.Fatalf("succeeded x5: %s %s dup=%v", r.State.Sub.Status, r.Invoice.Status, r.Duplicate)
	}
	// A stale FAILED event arriving after the payment changes nothing.
	r = pay("FAILED", uuid.Must(uuid.NewV7()))
	if r.State.Sub.Status != "ACTIVE" || r.Invoice.Status != "PAID" {
		t.Fatalf("stale failure: %s %s", r.State.Sub.Status, r.Invoice.Status)
	}
	if n := e.count(`SELECT count(*) FROM subscription.subscription_transitions WHERE subscription_id=$1 AND cause='PAYMENT'`, st.Sub.ID); n != 1 {
		t.Fatalf("payment transitions=%d (want 1)", n)
	}
	if n := e.count(`SELECT count(*) FROM subscription.payment_simulator_events`); n != 3 {
		t.Fatalf("recorded events=%d", n)
	}
	disabled := &paymentsim.Handler{Enabled: false}
	if _, err := disabled.Handle(ctx, paymentsim.Input{}); !errors.Is(err, apperrors.ErrDisabled) {
		t.Fatal("simulator must be off by default")
	}
}

func TestUpgradeProratedAndDowngradeScheduled(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	st, created, err := e.manage.Subscribe(ctx, manage.SubscribeInput{Issuer: iss, Subject: "owner", SubscriberType: "COMMUNITY",
		SubscriberID: e.community, PlanCode: "COMMUNITY_PRO", IdempotencyKey: uuid.Must(uuid.NewV7())})
	if err != nil || !created || st.Sub.Status != "TRIALING" {
		t.Fatalf("subscribe: %v %v", st.Sub.Status, err)
	}
	cmd := manage.CommandInput{Issuer: iss, Subject: "owner", SubscriptionID: st.Sub.ID, ExpectedVersion: st.Sub.Version}
	// Stale If-Match.
	stale := cmd
	stale.ExpectedVersion = st.Sub.Version + 7
	if _, err := e.manage.Cancel(ctx, manage.CancelInput{CommandInput: stale, AtPeriodEnd: true}); !errors.Is(err, apperrors.ErrVersion) {
		t.Fatalf("stale version: %v", err)
	}
	// Cancel at period end keeps PRO but expiring; resume lifts it.
	st, err = e.manage.Cancel(ctx, manage.CancelInput{CommandInput: cmd, AtPeriodEnd: true})
	if err != nil || !st.Sub.CancelAtPeriodEnd {
		t.Fatalf("cancel at end: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM subscription.entitlement_snapshots WHERE subscriber_id=$1 AND expires_at IS NOT NULL`, e.community); n == 0 {
		t.Fatal("scheduled cancel must set snapshot expiry")
	}
	cmd.ExpectedVersion = st.Sub.Version
	st, err = e.manage.Resume(ctx, cmd)
	if err != nil || st.Sub.CancelAtPeriodEnd {
		t.Fatalf("resume: %v", err)
	}
	// Resume moves the expiry from the period end to the dunning+grace deadline.
	if n := e.count(`SELECT count(*) FROM subscription.entitlement_snapshots WHERE subscriber_id=$1
		AND (expires_at IS NULL OR expires_at <= $2)`, e.community, st.Sub.CurrentPeriodEnd); n != 0 {
		t.Fatal("resume must push snapshot expiry past the period end")
	}
	// Trial ends → ACTIVE + invoice; pay it.
	e.clock.Advance(15 * 24 * time.Hour)
	e.runWorker()
	st, _ = e.store.Get(ctx, st.Sub.ID)
	if _, err := e.pay.Handle(ctx, paymentsim.Input{Issuer: iss, Subject: "owner", InvoiceID: st.OpenInvoice.ID,
		EventKey: uuid.Must(uuid.NewV7()), Outcome: "SUCCEEDED"}); err != nil {
		t.Fatal(err)
	}
	st, _ = e.store.Get(ctx, st.Sub.ID)
	// Downgrade to COMMUNITY_PRO's lower sibling is not subscribable (free) → refused.
	cmd.ExpectedVersion = st.Sub.Version
	if _, err := e.manage.ChangePlan(ctx, manage.ChangePlanInput{CommandInput: cmd, PlanCode: "COMMUNITY_FREE"}); !errors.Is(err, apperrors.ErrInvalidInput) {
		t.Fatalf("change to free: %v", err)
	}
	if _, err := e.manage.ChangePlan(ctx, manage.ChangePlanInput{CommandInput: cmd, PlanCode: "PLUS"}); !errors.Is(err, apperrors.ErrInvalidInput) {
		t.Fatalf("cross-scope plan: %v", err)
	}
	if f := e.feature("COMMUNITY", e.community, "community.member_limit"); *f.Limit != 50000 {
		t.Fatalf("PRO limit: %+v", f)
	}

	// A higher tier plan (not seeded: tests only) to exercise upgrade/downgrade.
	maxPlan, maxVersion := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := e.db.Exec(`INSERT INTO subscription.plans (id, code, name, scope, tier_rank, state, billing_period, price_minor, currency, effective_from)
		VALUES ($1, 'COMMUNITY_MAX', 'Community Max', 'COMMUNITY', 20, 'ACTIVE', 'MONTHLY', 999000, 'VND', now())`, maxPlan); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`INSERT INTO subscription.plan_versions (id, plan_id, revision, valid_from) VALUES ($1, $2, 1, now())`, maxVersion, maxPlan); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`INSERT INTO subscription.plan_entitlements (id, plan_version_id, feature_key, is_enabled, quota_limit)
		VALUES ($1, $2, 'community.member_limit', true, 200000)`, uuid.Must(uuid.NewV7()), maxVersion); err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(15 * 24 * time.Hour) // half way through the period
	st, _ = e.store.Get(ctx, st.Sub.ID)
	cmd.ExpectedVersion = st.Sub.Version
	st, err = e.manage.ChangePlan(ctx, manage.ChangePlanInput{CommandInput: cmd, PlanCode: "COMMUNITY_MAX"})
	if err != nil || st.Plan.Code != "COMMUNITY_MAX" || st.OpenInvoice == nil {
		t.Fatalf("upgrade: %+v %v", st.Plan.Code, err)
	}
	if amount := st.OpenInvoice.TotalMinor; amount <= 0 || amount >= 999000-399000 {
		t.Fatalf("prorated amount %d must be a fraction of the difference", amount)
	}
	if f := e.feature("COMMUNITY", e.community, "community.member_limit"); *f.Limit != 200000 {
		t.Fatalf("upgrade is immediate: %+v", f)
	}
	// A downgrade can still be scheduled while the proration invoice is open.
	cmd.ExpectedVersion = st.Sub.Version
	if _, err := e.manage.ChangePlan(ctx, manage.ChangePlanInput{CommandInput: cmd, PlanCode: "COMMUNITY_PRO"}); err != nil {
		t.Fatalf("downgrade scheduling must still work: %v", err)
	}
	st, _ = e.store.Get(ctx, st.Sub.ID)
	if st.ScheduledPlan == nil || st.ScheduledPlan.Code != "COMMUNITY_PRO" || st.Plan.Code != "COMMUNITY_MAX" {
		t.Fatalf("downgrade must be scheduled: %+v", st.ScheduledPlan)
	}
	if _, err := e.pay.Handle(ctx, paymentsim.Input{Issuer: iss, Subject: "owner", InvoiceID: st.OpenInvoice.ID,
		EventKey: uuid.Must(uuid.NewV7()), Outcome: "SUCCEEDED"}); err != nil {
		t.Fatal(err)
	}
	// Period end: the scheduled downgrade applies and the renewal bills PRO.
	e.clock.Advance(20 * 24 * time.Hour)
	e.runWorker()
	st, _ = e.store.Get(ctx, st.Sub.ID)
	if st.Plan.Code != "COMMUNITY_PRO" || st.ScheduledPlan != nil || st.OpenInvoice == nil || st.OpenInvoice.TotalMinor != 399000 {
		t.Fatalf("after renewal: plan=%s scheduled=%v invoice=%+v", st.Plan.Code, st.ScheduledPlan, st.OpenInvoice)
	}
	if f := e.feature("COMMUNITY", e.community, "community.member_limit"); *f.Limit != 50000 {
		t.Fatalf("downgraded limit: %+v", f)
	}
	if n := e.count(`SELECT count(*) FROM subscription.subscription_transitions WHERE subscription_id=$1 AND cause IN ('UPGRADE','DOWNGRADE')`, st.Sub.ID); n != 3 {
		t.Fatalf("upgrade/downgrade transitions=%d", n)
	}
}

func TestQuotaReserveConcurrencyCommitRelease(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	st, _, err := e.manage.Subscribe(ctx, manage.SubscribeInput{Issuer: iss, Subject: "owner", SubscriberType: "COMMUNITY",
		SubscriberID: e.community, PlanCode: "COMMUNITY_PRO", IdempotencyKey: uuid.Must(uuid.NewV7())})
	if err != nil {
		t.Fatal(err)
	}
	_ = st
	// Free features are denied outright.
	if _, err := e.quota.Reserve(ctx, quota.ReserveInput{OperationKey: uuid.Must(uuid.NewV7()), SubscriberType: "USER",
		SubscriberID: e.user, FeatureKey: "ai.tokens_month", Units: 1}); !errors.Is(err, apperrors.ErrQuotaExceeded) {
		t.Fatalf("free AI: %v", err)
	}
	// F-037: limit 3000 live minutes, leave 10 → 100 parallel reserves of 1 → exactly 10 succeed.
	first, err := e.quota.Reserve(ctx, quota.ReserveInput{OperationKey: uuid.Must(uuid.NewV7()), SubscriberType: "COMMUNITY",
		SubscriberID: e.community, FeatureKey: "media.live_minutes_month", Units: 2990})
	if err != nil || first.Reserved != 2990 {
		t.Fatalf("seed reserve: %+v %v", first, err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, exceeded := 0, 0
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.quota.Reserve(ctx, quota.ReserveInput{OperationKey: uuid.Must(uuid.NewV7()), SubscriberType: "COMMUNITY",
				SubscriberID: e.community, FeatureKey: "media.live_minutes_month", Units: 1})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, apperrors.ErrQuotaExceeded):
				exceeded++
			default:
				t.Errorf("reserve: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 10 || exceeded != 90 {
		t.Fatalf("F-037: ok=%d exceeded=%d", ok, exceeded)
	}
	if n := e.count(`SELECT count(*) FROM subscription.usage_periods WHERE consumed + reserved > hard_limit`); n != 0 {
		t.Fatal("over limit")
	}
	// Replay of the same operation key does not reserve twice.
	r2, err := e.quota.Reserve(ctx, quota.ReserveInput{OperationKey: first.OperationKey, SubscriberType: "COMMUNITY",
		SubscriberID: e.community, FeatureKey: "media.live_minutes_month", Units: 2990})
	if err != nil || !r2.Replayed || r2.Reserved != 3000 {
		t.Fatalf("replay: %+v %v", r2, err)
	}
	if _, err := e.quota.Reserve(ctx, quota.ReserveInput{OperationKey: first.OperationKey, SubscriberType: "COMMUNITY",
		SubscriberID: e.community, FeatureKey: "media.live_minutes_month", Units: 5}); !errors.Is(err, apperrors.ErrIdempotencyMismatch) {
		t.Fatalf("mismatched replay: %v", err)
	}
	// Commit less than reserved: the rest returns to the period.
	c, err := e.quota.Commit(ctx, first.OperationKey, 1000)
	if err != nil || c.State != "COMMITTED" || c.Consumed != 1000 || c.Reserved != 10 {
		t.Fatalf("commit: %+v %v", c, err)
	}
	if c2, err := e.quota.Commit(ctx, first.OperationKey, 1000); err != nil || !c2.Replayed || c2.Consumed != 1000 {
		t.Fatalf("commit replay: %+v %v", c2, err)
	}
	if _, err := e.quota.Release(ctx, first.OperationKey); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("release after commit: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM subscription.usage_events WHERE event_key=$1`, first.OperationKey); n != 1 {
		t.Fatalf("usage events=%d", n)
	}
	// Leases expire: the reservations worker returns the 10 units.
	e.clock.Advance(10 * time.Minute)
	n, err := e.worker.Reservations(ctx)
	if err != nil || n != 10 {
		t.Fatalf("expire: %d %v", n, err)
	}
	if n := e.count(`SELECT count(*) FROM subscription.usage_periods WHERE reserved <> 0`); n != 0 {
		t.Fatal("expired units not returned")
	}
	u, err := e.billing.UsageFor(ctx, billing.Principal{Issuer: iss, Subject: "owner"}, "COMMUNITY", e.community, "media.live_minutes_month")
	if err != nil || len(u.Periods) != 1 || u.Periods[0].Consumed != 1000 {
		t.Fatalf("usage: %+v %v", u, err)
	}
}

func TestExplainSubscriptionHotPaths(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, _, err := e.manage.Subscribe(ctx, manage.SubscribeInput{Issuer: iss, Subject: "user", SubscriberType: "USER",
		SubscriberID: e.user, PlanCode: "PLUS", IdempotencyKey: uuid.Must(uuid.NewV7())}); err != nil {
		t.Fatal(err)
	}
	mustExec := func(q string, args ...any) {
		if _, err := e.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO subscription.entitlement_snapshots (id, subscriber_type, subscriber_id, feature_key, allowed, hard_limit, effective_from, policy_version)
		SELECT gen_random_uuid(), 'USER', gen_random_uuid(), 'f' || (g % 7), true, 1, now(), 1 FROM generate_series(1, 20000) g`)
	mustExec(`INSERT INTO subscription.subscriptions (id, subscriber_type, subscriber_id, plan_version_id, status, started_at,
		    current_period_start, current_period_end, next_transition_at)
		SELECT gen_random_uuid(), 'USER', gen_random_uuid(), '01a1f000-0000-7000-8001-000000000002',
		       CASE WHEN g % 3 = 0 THEN 'CANCELED' ELSE 'ACTIVE' END, now(), now(), now() + interval '30 days',
		       now() + (g || ' minutes')::interval
		FROM generate_series(1, 20000) g`)
	mustExec(`ANALYZE subscription.entitlement_snapshots`)
	mustExec(`ANALYZE subscription.subscriptions`)
	cases := []struct{ name, q, want string }{
		{"resolve", `SELECT feature_key FROM subscription.entitlement_snapshots WHERE subscriber_type='USER' AND subscriber_id='` + e.user.String() + `' AND feature_key = ANY('{community.owned_max,ai.tokens_month}') AND (expires_at IS NULL OR expires_at > now())`, "uq_entitlement_snapshots_subscriber_feature"},
		{"current", `SELECT id FROM subscription.subscriptions WHERE subscriber_type='USER' AND subscriber_id='` + e.user.String() + `' AND status IN ('TRIALING','ACTIVE','PAST_DUE','GRACE')`, "uq_subscriptions_current"},
		{"due", `SELECT id FROM subscription.subscriptions WHERE status IN ('TRIALING','ACTIVE','PAST_DUE','GRACE') AND next_transition_at <= now() ORDER BY next_transition_at LIMIT 100`, "idx_subscriptions_due"},
	}
	for _, c := range cases {
		tx, _ := e.db.Begin()
		_, _ = tx.Exec(`SET LOCAL enable_seqscan = off`)
		rows, err := tx.Query(`EXPLAIN (COSTS OFF) ` + c.q)
		if err != nil {
			t.Fatal(err)
		}
		var plan strings.Builder
		for rows.Next() {
			var line string
			_ = rows.Scan(&line)
			plan.WriteString(line + "\n")
		}
		rows.Close()
		_ = tx.Rollback()
		if !strings.Contains(plan.String(), c.want) || strings.Contains(plan.String(), "Seq Scan") {
			t.Fatalf("%s: want %s\n%s", c.name, c.want, plan.String())
		}
	}
}
