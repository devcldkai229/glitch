package integration_test

import (
	"context"
	"errors"
	"github.com/devcldkai229/glitch/libs/go/platform/saga"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/devcldkai229/glitch/services/commerce/internal/catalog"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/coins"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
	"github.com/devcldkai229/glitch/services/commerce/internal/sagas"
)

// fakePayment is the Payment Service in tests (its contract, GL-ADR-053):
// intents are idempotent per order; a card ending 4242 with a future expiry
// succeeds at once, an expired one fails CARD_EXPIRED, any other fails
// CARD_INVALID; PayOS intents stay PENDING until the test sets their state.
type fakePayment struct {
	mu      sync.Mutex
	byOrder map[uuid.UUID]ports.PaymentIntent
	byID    map[uuid.UUID]uuid.UUID
	ref     int64
	// paidAtPSP: the payer paid but no event reached anyone yet; Cancel
	// (which asks PayOS first) answers SUCCEEDED (GL-ADR-058).
	paidAtPSP map[uuid.UUID]bool
	refunds   map[string]int // refund calls per idempotency key
}

func (f *fakePayment) CreateIntent(_ context.Context, r ports.PaymentRequest) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.byOrder == nil {
		f.byOrder, f.byID = map[uuid.UUID]ports.PaymentIntent{}, map[uuid.UUID]uuid.UUID{}
	}
	if it, ok := f.byOrder[r.OrderID]; ok {
		return it, nil
	}
	it := ports.PaymentIntent{ID: uuid.Must(uuid.NewV7()), State: "PENDING"}
	switch {
	case r.Method == coins.MethodCard && r.Card != nil && strings.HasSuffix(strings.ReplaceAll(r.Card.Number, " ", ""), "4242") && r.Card.Expiry == "11/26":
		it.State, it.FailureCode = "FAILED", "CARD_EXPIRED"
	case r.Method == coins.MethodCard && r.Card != nil && strings.HasSuffix(strings.ReplaceAll(r.Card.Number, " ", ""), "4242") && len(r.Card.CVC) >= 3 && r.Card.Name != "" && strings.Contains(r.Card.Expiry, "/"):
		it.State, it.CardBrand, it.CardLast4 = "SUCCEEDED", "VISA", "4242"
	case r.Method == coins.MethodCard && r.Card != nil && strings.HasSuffix(strings.ReplaceAll(r.Card.Number, " ", ""), "0002"):
		it.State, it.FailureCode = "FAILED", "CARD_DECLINED"
	case r.Method == coins.MethodCard:
		it.State, it.FailureCode = "FAILED", "CARD_INVALID"
	default:
		f.ref++
		ref := f.ref
		it.ProviderRef, it.CheckoutURL = &ref, "http://127.0.0.1:8099/checkout/x"
	}
	f.byOrder[r.OrderID], f.byID[it.ID] = it, r.OrderID
	return it, nil
}

func (f *fakePayment) get(id uuid.UUID) (ports.PaymentIntent, error) {
	order, ok := f.byID[id]
	if !ok {
		return ports.PaymentIntent{}, ports.ErrNotFound
	}
	return f.byOrder[order], nil
}

func (f *fakePayment) GetIntent(_ context.Context, id uuid.UUID, _ bool) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.get(id)
}

func (f *fakePayment) setState(order uuid.UUID, state string) ports.PaymentIntent {
	f.mu.Lock()
	defer f.mu.Unlock()
	it := f.byOrder[order]
	it.State = state
	f.byOrder[order] = it
	return it
}

func (f *fakePayment) CancelIntent(_ context.Context, id uuid.UUID) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	it, err := f.get(id)
	if err == nil && it.State == "PENDING" && f.paidAtPSP[id] {
		it.State = "SUCCEEDED"
		f.byOrder[f.byID[id]] = it
		return it, nil
	}
	if err == nil && it.State == "PENDING" {
		it.State = "CANCELLED"
		f.byOrder[f.byID[id]] = it
	}
	return it, err
}

func (f *fakePayment) RefundIntent(_ context.Context, id uuid.UUID, idem, _ string) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	it, err := f.get(id)
	if err != nil {
		return it, err
	}
	switch it.State {
	case "REFUNDED":
		return it, nil // the live refund, whatever the key
	case "SUCCEEDED":
		if f.refunds == nil {
			f.refunds = map[string]int{}
		}
		f.refunds[idem]++
		it.State, it.RefundState = "REFUNDED", "SUCCEEDED"
		f.byOrder[f.byID[id]] = it
		return it, nil
	}
	return it, ports.ErrConflict
}

func (f *fakePayment) FindIntent(_ context.Context, order uuid.UUID) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if it, ok := f.byOrder[order]; ok {
		return it, nil
	}
	return ports.PaymentIntent{}, ports.ErrNotFound
}

func (f *fakePayment) payAtPSP(id uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.paidAtPSP == nil {
		f.paidAtPSP = map[uuid.UUID]bool{}
	}
	f.paidAtPSP[id] = true
}

func (f *fakePayment) refundCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.refunds {
		n += c
	}
	return n
}

// TestCoinTopups (GL-ADR-043): a simulated card top-up credits at once and
// the first one adds the 20% bonus and one free send of the welcome gift;
// the free send leaves the wallet untouched and works once; a retry with the
// same key returns the same order; bad or expired cards are refused; a PayOS
// order settles only after PayOS says PAID, once, and only for its buyer; the
// ledger stays balanced.
func TestCoinTopups(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	host, alice, bob := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	live := uuid.Must(uuid.NewV7())
	bc := &broadcasts{pol: map[uuid.UUID]ports.GiftPolicy{live: {Live: true, GiftsEnabled: true, MayWatch: true, Generation: 1, HostID: host}}}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	var fx effects
	for _, g := range cat.Gifts {
		fx = append(fx, ports.GiftEffect{ItemID: uuid.Must(uuid.NewV7()), Slug: g.Effect, Revision: 1})
	}
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	pay := &fakePayment{}
	svc := &app.Service{Store: store, Users: users{"host": host, "alice": alice, "bob": bob}, Broadcasts: bc, Effects: fx,
		Payments: pay, TopupReturnURL: "http://localhost:3000/app/wallet/topup/return", Now: func() time.Time { return now }}
	svc.Sagas = sagas.New(pool, svc, "test")
	if _, err := svc.SyncCatalog(ctx, cat); err != nil {
		t.Fatal(err)
	}
	gifts, _ := svc.Catalog(ctx, app.Principal{Issuer: "i", Subject: "alice"})
	welcome := gifts[len(gifts)-1]
	if _, err := pool.Exec(ctx, `UPDATE commerce.topup_offer SET welcome_gift_sku = $1`, welcome.SKU); err != nil {
		t.Fatal(err)
	}
	A := app.Principal{Issuer: "i", Subject: "alice"}
	B := app.Principal{Issuer: "i", Subject: "bob"}
	card := coins.CardInput{Number: "4242 4242 4242 4242", CVC: "123", Name: "Nguyen Van A", Expiry: "12/26"}

	off, err := svc.TopupOffer(ctx, A)
	if err != nil || !off.First || off.FirstBonusPercent != 20 || off.WelcomeGift == nil || off.WelcomeGift.SKU != welcome.SKU || !off.PayOS {
		t.Fatalf("offer: %+v %v", off, err)
	}

	// Refused cards (Payment says FAILED) close their order: never paid, no Coins.
	for name, c := range map[string]coins.CardInput{
		"luhn":    {Number: "4242 4242 4242 4241", CVC: "123", Name: "A B", Expiry: "12/26"},
		"cvc":     {Number: "4242424242424242", CVC: "12", Name: "A B", Expiry: "12/26"},
		"name":    {Number: "4242424242424242", CVC: "123", Name: "", Expiry: "12/26"},
		"format":  {Number: "4242424242424242", CVC: "123", Name: "A B", Expiry: "1226"},
		"expired": {Number: "4242424242424242", CVC: "123", Name: "A B", Expiry: "11/26"},
	} {
		_, _, err := svc.Topup(ctx, app.TopupInput{Principal: A, Package: "coin-70", Method: coins.MethodCard, Card: c, Key: "bad-card-" + name})
		if !errors.Is(err, app.ErrCard) && !errors.Is(err, app.ErrCardExpired) {
			t.Fatalf("%s card accepted: %v", name, err)
		}
	}
	if _, _, err := svc.Topup(ctx, app.TopupInput{Principal: A, Package: "coin-70", Method: coins.MethodCard,
		Card: coins.CardInput{Number: "4242424242424242", CVC: "123", Name: "A B", Expiry: "11/26"}, Key: "expired-card-1"}); !errors.Is(err, app.ErrCardExpired) {
		t.Fatalf("expired: %v", err)
	}
	var paid, open int
	_ = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE state = 'PAID'), count(*) FILTER (WHERE state = 'PENDING') FROM commerce.topup_orders`).Scan(&paid, &open)
	if wa, _ := svc.Wallet(ctx, A); paid != 0 || open != 0 || wa.Balance != 0 {
		t.Fatalf("a refused card paid %d / left %d open orders, balance %d", paid, open, wa.Balance)
	}
	if _, _, err := svc.Topup(ctx, app.TopupInput{Principal: A, Package: "coin-1", Method: coins.MethodCard, Card: card, Key: "bad-package"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("unknown package: %v", err)
	}

	// First top-up by card: 1400 + 20% bonus, one free welcome gift.
	o, replay, err := svc.Topup(ctx, app.TopupInput{Principal: A, Package: "coin-1400", Method: coins.MethodCard, Card: card, Key: "first-card-topup"})
	if err != nil || replay || o.State != coins.StatePaid || o.BonusCoins != 280 || !o.FirstTopup || o.Balance != 1680 ||
		o.WelcomeGiftSKU != welcome.SKU || o.CardLast4 != "4242" || o.CardBrand != "VISA" || o.AmountVND != 532_000 {
		t.Fatalf("first top-up: %+v %v", o, err)
	}
	var stored int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM commerce.topup_orders WHERE card_last4 = '4242' AND card_brand = 'VISA'`).Scan(&stored)
	if stored != 1 {
		t.Fatalf("only brand and last four are kept: %d", stored)
	}
	// Retry: the same order, no second credit.
	again, replay, err := svc.Topup(ctx, app.TopupInput{Principal: A, Package: "coin-1400", Method: coins.MethodCard, Card: card, Key: "first-card-topup"})
	if err != nil || !replay || again.ID != o.ID {
		t.Fatalf("retry: %+v %v", again, err)
	}
	if _, _, err := svc.Topup(ctx, app.TopupInput{Principal: A, Package: "coin-70", Method: coins.MethodCard, Card: card, Key: "first-card-topup"}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("same key, other package: %v", err)
	}
	w, _ := svc.Wallet(ctx, A)
	if w.Balance != 1680 {
		t.Fatalf("balance after retry: %d", w.Balance)
	}

	// Second top-up: no bonus, no second voucher.
	o2, _, err := svc.Topup(ctx, app.TopupInput{Principal: A, Package: "coin-70", Method: coins.MethodCard, Card: card, Key: "second-card-topup"})
	if err != nil || o2.BonusCoins != 0 || o2.FirstTopup || o2.WelcomeGiftSKU != "" || o2.Balance != 1750 {
		t.Fatalf("second top-up: %+v %v", o2, err)
	}
	if off, _ := svc.TopupOffer(ctx, A); off.First {
		t.Fatal("the first top-up offer is gone after the first top-up")
	}

	// The free send: once, wallet untouched; quantity must be 1; other gifts need Coins.
	vs, _ := svc.Vouchers(ctx, A)
	if len(vs) != 1 || vs[0].GiftSKU != welcome.SKU || vs[0].UsesLeft != 1 {
		t.Fatalf("vouchers: %+v", vs)
	}
	if _, _, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: welcome.ID, Quantity: 2, Key: "free-send-two", UseVoucher: true}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("free send of two: %v", err)
	}
	r, _, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: welcome.ID, Quantity: 1, Key: "free-send-one", UseVoucher: true})
	if err != nil || r.BalanceAfter != 1750 {
		t.Fatalf("free send: %+v %v", r, err)
	}
	if _, _, err := svc.Send(ctx, app.SendInput{Principal: A, Broadcast: live, Gift: welcome.ID, Quantity: 1, Key: "free-send-again", UseVoucher: true}); !errors.Is(err, app.ErrNoVoucher) {
		t.Fatalf("second free send: %v", err)
	}
	if _, _, err := svc.Send(ctx, app.SendInput{Principal: B, Broadcast: live, Gift: welcome.ID, Quantity: 1, Key: "bob-free-send", UseVoucher: true}); !errors.Is(err, app.ErrNoVoucher) {
		t.Fatalf("another user's voucher: %v", err)
	}

	// PayOS: pending until PayOS says PAID; the browser cannot settle it; another user cannot see it.
	p, _, err := svc.Topup(ctx, app.TopupInput{Principal: B, Package: "coin-350", Method: coins.MethodPayOS, Key: "bob-payos-topup"})
	if err != nil || p.State != coins.StatePending || p.CheckoutURL == "" || p.ProviderOrderCode == nil {
		t.Fatalf("payos order: %+v %v", p, err)
	}
	if c, _ := svc.Confirm(ctx, B, p.ID); c.State != coins.StatePending {
		t.Fatalf("unpaid link settled: %+v", c)
	}
	if _, err := svc.Confirm(ctx, A, p.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("someone else's order: %v", err)
	}
	pay.setState(p.ID, "SUCCEEDED")
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Confirm(ctx, B, p.ID); err != nil {
				t.Errorf("confirm: %v", err)
			}
		}()
	}
	wg.Wait()
	wb, _ := svc.Wallet(ctx, B)
	if wb.Balance != 350+70 {
		t.Fatalf("payos credited once with the first bonus: %d", wb.Balance)
	}
	// A cancelled link closes the order without credit.
	c, _, err := svc.Topup(ctx, app.TopupInput{Principal: B, Package: "coin-30", Method: coins.MethodPayOS, Key: "bob-payos-cancel"})
	if err != nil {
		t.Fatal(err)
	}
	pay.setState(c.ID, "CANCELLED")
	if c, _ = svc.Confirm(ctx, B, c.ID); c.State != coins.StateCancelled {
		t.Fatalf("cancelled: %+v", c)
	}

	// The payment event (Payment's callback) settles an order without the
	// buyer coming back, once even when delivered twice.
	e, _, err := svc.Topup(ctx, app.TopupInput{Principal: B, Package: "coin-70", Method: coins.MethodPayOS, Key: "bob-payos-event"})
	if err != nil || e.State != coins.StatePending {
		t.Fatalf("pending order: %+v %v", e, err)
	}
	paidIntent := pay.setState(e.ID, "SUCCEEDED")
	for i := 0; i < 2; i++ {
		if err := svc.PaymentEvent(ctx, e.ID.String(), paidIntent); err != nil {
			t.Fatal(err)
		}
	}
	if wb2, _ := svc.Wallet(ctx, B); wb2.Balance != 350+70+70 {
		t.Fatalf("event credited once: %d", wb2.Balance)
	}
	var steps int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM commerce.saga_steps WHERE saga_id = $1 AND outcome = 'OK'`, e.ID).Scan(&steps)
	if steps != 3 {
		t.Fatalf("saga history: attach, await, credit OK once each: %d", steps)
	}

	// A PayOS order whose payment never comes: at the deadline the saga
	// cancels the intent and closes the order (compensation).
	x, _, _ := svc.Topup(ctx, app.TopupInput{Principal: B, Package: "coin-30", Method: coins.MethodPayOS, Key: "bob-payos-timeout"})
	now = now.Add(25 * time.Minute)
	for i := 0; i < 3; i++ {
		if _, err := svc.Sagas.Tick(ctx, 10); err != nil {
			t.Fatal(err)
		}
	}
	if x, _ = svc.Confirm(ctx, B, x.ID); x.State != coins.StateCancelled {
		t.Fatalf("timed-out payment: order %+v", x)
	}
	if it, _ := pay.GetIntent(ctx, *x.PaymentIntentID, false); it.State != "CANCELLED" {
		t.Fatalf("its intent is cancelled: %+v", it)
	}

	balance := func() int64 { w, _ := svc.Wallet(ctx, B); return w.Balance }
	before := balance()

	// GL-ADR-058 (regression): the payer paid, but no event arrived before
	// the deadline. The deadline compensation asks Payment to cancel, which
	// answers SUCCEEDED: the money is refunded and the order REFUNDED
	// (it used to close FAILED with the money kept).
	y, _, _ := svc.Topup(ctx, app.TopupInput{Principal: B, Package: "coin-30", Method: coins.MethodPayOS, Key: "bob-payos-race"})
	pay.payAtPSP(*y.PaymentIntentID)
	now = now.Add(25 * time.Minute)
	for i := 0; i < 3; i++ {
		_, _ = svc.Sagas.Tick(ctx, 10)
	}
	if y, _ = svc.TopupOrder(ctx, B, y.ID); y.State != coins.StateRefunded || y.RefundReason != "SAGA_COMPENSATION" {
		t.Fatalf("paid at the deadline → refunded: %+v", y)
	}
	if it, _ := pay.GetIntent(ctx, *y.PaymentIntentID, false); it.State != "REFUNDED" || balance() != before {
		t.Fatalf("intent refunded, no Coins: %+v balance %d→%d", it, before, balance())
	}

	// Late success: the cancelled order x's payment is confirmed afterwards;
	// a closed order never reopens, the money is refunded once.
	late := pay.setState(x.ID, "SUCCEEDED")
	late.Late = true
	for i := 0; i < 2; i++ {
		if err := svc.PaymentEvent(ctx, x.ID.String(), late); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = svc.Sagas.Tick(ctx, 10)
	if x, _ = svc.TopupOrder(ctx, B, x.ID); x.State != coins.StateRefunded || x.RefundReason != "LATE_PAYMENT" {
		t.Fatalf("late payment → order refunded: %+v", x)
	}
	if pay.refundCalls() != 2 || balance() != before {
		t.Fatalf("one refund per order (race + late), no Coins: calls=%d balance=%d", pay.refundCalls(), balance())
	}

	// Orphans: the request died after the order was written. One never
	// reached Payment (closed FAILED); one did (its saga starts and credits).
	ghost, _, _ := store.CreateTopup(ctx, ports.TopupInput{User: bob, Package: "coin-30", Coins: 30, AmountVND: 10_000, Method: coins.MethodCard,
		Key: "bob-orphan-1", Hash: coins.RequestHash("coin-30", coins.MethodCard), Now: now})
	paidOrder, _, _ := store.CreateTopup(ctx, ports.TopupInput{User: bob, Package: "coin-30", Coins: 30, AmountVND: 10_000, Method: coins.MethodCard,
		Key: "bob-orphan-2", Hash: coins.RequestHash("coin-30", coins.MethodCard), Now: now})
	_, _ = pay.CreateIntent(ctx, ports.PaymentRequest{OrderID: paidOrder.ID, Method: coins.MethodCard,
		Card: &ports.CardDetails{Number: "4242424242424242", CVC: "123", Name: "Bob", Expiry: "12/30"}})
	if n, _ := svc.SweepOrphanTopups(ctx, 10); n != 0 {
		t.Fatal("too young to be an orphan")
	}
	now = now.Add(3 * time.Minute)
	if n, err := svc.SweepOrphanTopups(ctx, 10); n != 2 || err != nil {
		t.Fatalf("two orphans handled: %d %v", n, err)
	}
	if g, _ := svc.TopupOrder(ctx, B, ghost.ID); g.State != coins.StateFailed {
		t.Fatalf("orphan without payment → failed: %+v", g)
	}
	if p, _ := svc.TopupOrder(ctx, B, paidOrder.ID); p.State != coins.StatePaid || balance() != before+30 {
		t.Fatalf("orphan with a payment → credited: %+v balance %d", p, balance())
	}

	// A declined test card is its own error (402 card_declined).
	if _, _, err := svc.Topup(ctx, app.TopupInput{Principal: B, Package: "coin-30", Method: coins.MethodCard, Key: "bob-declined",
		Card: coins.CardInput{Number: "4000000000000002", CVC: "123", Name: "Bob", Expiry: "12/30"}}); !errors.Is(err, app.ErrCardDeclined) {
		t.Fatalf("declined: %v", err)
	}

	rep, err := svc.Reconcile(ctx)
	if err != nil || rep.Imbalance != 0 || len(rep.Mismatches) != 0 {
		t.Fatalf("reconcile: %+v %v", rep, err)
	}
	// Business flow gauges read the saga tables (GL-ADR-061).
	stats, failed, err := svc.Sagas.Store.(*saga.PGStore).OpenStats(ctx, now)
	if err != nil || failed == nil {
		t.Fatalf("saga open stats: %v", err)
	}
	if err := saga.ObserveOpen(ctx, svc.Sagas, "commerce"); err != nil {
		t.Fatalf("observe: %v %+v", err, stats)
	}
}
