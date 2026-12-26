package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
	"github.com/devcldkai229/glitch/services/commerce/internal/sagas"
)

// fakePacks is Cosmetics in tests: offers per slug, grants recorded per
// order (idempotent), a refusal or N transient failures on demand.
type fakePacks struct {
	mu       sync.Mutex
	offers   map[string]ports.PackOffer
	granted  map[uuid.UUID]int
	refuse   map[string]bool
	failures int
	// lost: grants happen but their answers never arrive (GL-ADR-058).
	lost    bool
	revoked map[uuid.UUID]int
}

func (f *fakePacks) Revoke(_ context.Context, _, order uuid.UUID, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.revoked == nil {
		f.revoked = map[uuid.UUID]int{}
	}
	if f.granted[order] > 0 {
		f.revoked[order]++
		f.granted[order] = 0
	}
	return nil
}

func (f *fakePacks) Offer(_ context.Context, slug string, _ uuid.UUID) (ports.PackOffer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.offers[slug]
	if !ok {
		return o, ports.ErrNotFound
	}
	return o, nil
}

func (f *fakePacks) Grant(_ context.Context, slug string, _, order uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse[slug] {
		return ports.ErrNotForSale
	}
	if f.failures > 0 {
		f.failures--
		return ports.ErrUnavailable
	}
	f.granted[order]++
	if f.lost {
		return ports.ErrUnavailable
	}
	return nil
}

// TestPackPurchases (GL-ADR-057): a pack bought with Coins debits the buyer
// once and grants once (retry with the same key: same order); a short
// balance fails without charging; concurrent purchases never overdraw;
// Cosmetics refusing the grant refunds the Coins (saga compensation, ledger
// append-only); a slow Cosmetics is retried by the relay tick; owning the
// whole pack, unknown packs and a reused key are refused; the ledger balances.
func TestPackPurchases(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	alice, bob, carol := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	packs := &fakePacks{granted: map[uuid.UUID]int{}, refuse: map[string]bool{}, offers: map[string]ports.PackOffer{
		"neon-pack":    {Slug: "neon-pack", Status: "PUBLISHED", PriceCoins: 60, Items: 3},
		"retired-pack": {Slug: "retired-pack", Status: "PUBLISHED", PriceCoins: 30, Items: 2},
		"draft-pack":   {Slug: "draft-pack", Status: "DRAFT", PriceCoins: 30, Items: 2},
		"owned-pack":   {Slug: "owned-pack", Status: "PUBLISHED", PriceCoins: 30, Items: 2, Owned: 2},
		"slow-pack":    {Slug: "slow-pack", Status: "PUBLISHED", PriceCoins: 10, Items: 2},
	}}
	svc := &app.Service{Store: store, Users: users{"alice": alice, "bob": bob, "carol": carol}, Packs: packs, Now: func() time.Time { return now }}
	svc.Sagas = sagas.New(pool, svc, "test")
	A := app.Principal{Issuer: "i", Subject: "alice"}
	B := app.Principal{Issuer: "i", Subject: "bob"}
	C := app.Principal{Issuer: "i", Subject: "carol"}
	for _, p := range []app.Principal{A, B, C} {
		if _, err := svc.ClaimDaily(ctx, p); err != nil { // 100 Coins each
			t.Fatal(err)
		}
	}
	balance := func(p app.Principal) int64 {
		w, err := svc.Wallet(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return w.Balance
	}

	// 1. Bought and granted in the request; a retry is the same order.
	o, replay, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: A, Pack: "neon-pack", Key: "alice-neon-1"})
	if err != nil || replay || o.State != ports.PackCompleted || o.PriceCoins != 60 || o.Balance != 40 || o.CompletedAt == nil {
		t.Fatalf("buy: %+v %v %v", o, replay, err)
	}
	again, replay, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: A, Pack: "neon-pack", Key: "alice-neon-1"})
	if err != nil || !replay || again.ID != o.ID || balance(A) != 40 || packs.granted[o.ID] != 1 {
		t.Fatalf("retry: %+v replay=%v grants=%d balance=%d %v", again, replay, packs.granted[o.ID], balance(A), err)
	}
	if _, _, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: A, Pack: "slow-pack", Key: "alice-neon-1"}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("a key reused for another pack: %v", err)
	}

	// 2. Not enough Coins: FAILED, nothing charged, nothing granted.
	short, _, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: A, Pack: "neon-pack", Key: "alice-neon-2"})
	if err != nil || short.State != ports.PackFailed || short.FailureCode != "INSUFFICIENT_COINS" || balance(A) != 40 || packs.granted[short.ID] != 0 {
		t.Fatalf("short balance: %+v %v", short, err)
	}

	// 3. Concurrent purchases (60 each from 100): exactly one completes.
	var wg sync.WaitGroup
	results := make([]ports.PackOrder, 4)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], _, _ = svc.BuyPack(ctx, app.BuyPackInput{Principal: B, Pack: "neon-pack", Key: "bob-race-" + string(rune('a'+i)) + "-key"})
		}(i)
	}
	wg.Wait()
	done := 0
	for _, r := range results {
		if r.State == ports.PackCompleted {
			done++
		}
	}
	if done != 1 || balance(B) != 40 {
		t.Fatalf("concurrent: %d completed, balance %d", done, balance(B))
	}

	// 4. Cosmetics refuses the grant: the Coins come back (reversing transaction).
	packs.refuse["retired-pack"] = true
	r, _, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: C, Pack: "retired-pack", Key: "carol-retired"})
	if err != nil || r.State != ports.PackRefunded || r.FailureCode != "GRANT_FAILED" || balance(C) != 100 {
		t.Fatalf("refused grant: %+v balance %d %v", r, balance(C), err)
	}
	var purchases, refunds int
	_ = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE business_type = 'PACK_PURCHASE'), count(*) FILTER (WHERE business_type = 'PACK_REFUND')
		FROM commerce.ledger_transactions WHERE business_id = $1`, r.ID).Scan(&purchases, &refunds)
	var sagaState string
	_ = pool.QueryRow(ctx, `SELECT state FROM commerce.saga_instances WHERE id = $1`, r.ID).Scan(&sagaState)
	if purchases != 1 || refunds != 1 || sagaState != "COMPENSATED" {
		t.Fatalf("refund is a new transaction: purchases %d refunds %d saga %s", purchases, refunds, sagaState)
	}

	// 5. Cosmetics down for a while: the order waits PAID, the relay tick finishes it.
	packs.failures = 2
	slow, _, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: C, Pack: "slow-pack", Key: "carol-slow"})
	if err != nil || slow.State != ports.PackPaid || balance(C) != 90 {
		t.Fatalf("slow grant: %+v %v", slow, err)
	}
	for i := 0; i < 5 && packs.granted[slow.ID] == 0; i++ {
		now = now.Add(time.Minute)
		if _, err := svc.Sagas.Tick(ctx, 10); err != nil {
			t.Fatal(err)
		}
	}
	if slow, _, _ = svc.PackOrder(ctx, C, slow.ID, false); slow.State != ports.PackCompleted || packs.granted[slow.ID] != 1 {
		t.Fatalf("retried grant: %+v grants %d", slow, packs.granted[slow.ID])
	}

	// 5b. Grants whose answers are lost until the step gives up: the grant
	// is revoked, then the Coins are refunded (GL-ADR-058).
	packs.lost = true
	ghost, _, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: C, Pack: "slow-pack", Key: "carol-lost"})
	if err != nil || balance(C) != 80 {
		t.Fatalf("lost grant: %+v %v balance %d", ghost, err, balance(C))
	}
	for i := 0; i < 20; i++ {
		now = now.Add(10 * time.Minute)
		if _, err := svc.Sagas.Tick(ctx, 10); err != nil {
			t.Fatal(err)
		}
	}
	packs.lost = false
	if ghost, _, _ = svc.PackOrder(ctx, C, ghost.ID, false); ghost.State != ports.PackRefunded || packs.revoked[ghost.ID] != 1 || balance(C) != 90 {
		t.Fatalf("revoked then refunded: %+v revoked %d balance %d", ghost, packs.revoked[ghost.ID], balance(C))
	}

	// 6. Refusals before any charge.
	if _, _, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: C, Pack: "owned-pack", Key: "carol-owned"}); !errors.Is(err, app.ErrAlreadyOwned) {
		t.Fatalf("owned: %v", err)
	}
	if _, _, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: C, Pack: "draft-pack", Key: "carol-draft"}); !errors.Is(err, app.ErrNotForSale) {
		t.Fatalf("not published: %v", err)
	}
	if _, _, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: C, Pack: "nope", Key: "carol-nope"}); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("unknown pack: %v", err)
	}
	if _, _, err := svc.BuyPack(ctx, app.BuyPackInput{Principal: C, Pack: "neon-pack", Key: "short"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("short key: %v", err)
	}
	if _, _, err := svc.PackOrder(ctx, B, o.ID, false); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("another buyer's order is 404: %v", err)
	}
	if balance(C) != 90 {
		t.Fatalf("refusals charge nothing: %d", balance(C))
	}

	rep, err := svc.Reconcile(ctx)
	if err != nil || rep.Imbalance != 0 || len(rep.Mismatches) != 0 {
		t.Fatalf("reconcile: %+v %v", rep, err)
	}
	var sales int64
	_ = pool.QueryRow(ctx, `SELECT balance_cache FROM commerce.wallet_accounts WHERE id = $1`, postgres.SalesSink).Scan(&sales)
	if sales != 60+60+10 { // the lost-grant order was refunded
		t.Fatalf("sales account holds what was kept: %d", sales)
	}
}
