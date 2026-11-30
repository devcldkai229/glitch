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
	"github.com/devcldkai229/glitch/services/commerce/internal/catalog"
	"github.com/devcldkai229/glitch/services/commerce/internal/domain/coins"
	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// payLinks is PayOS in tests: links start PENDING; the test marks them.
type payLinks struct {
	mu     sync.Mutex
	status map[int64]string
}

func (p *payLinks) CreateLink(_ context.Context, code, amount int64, _, _, _ string, _ time.Time) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status == nil {
		p.status = map[int64]string{}
	}
	p.status[code] = "PENDING"
	return "http://127.0.0.1:8099/checkout/x", nil
}

func (p *payLinks) LinkStatus(_ context.Context, code int64) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.status[code]
	if !ok {
		return "", errors.New("unknown link")
	}
	return s, nil
}

func (p *payLinks) set(code int64, s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status[code] = s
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
	links := &payLinks{}
	svc := &app.Service{Store: store, Users: users{"host": host, "alice": alice, "bob": bob}, Broadcasts: bc, Effects: fx,
		Payments: links, TopupReturnURL: "http://localhost:3000/app/wallet/topup/return", Now: func() time.Time { return now }}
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

	// Refused cards never create an order.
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
	var orders int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM commerce.topup_orders`).Scan(&orders)
	if orders != 0 {
		t.Fatalf("a refused card created %d orders", orders)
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
	links.set(*p.ProviderOrderCode, "PAID")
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
	links.set(*c.ProviderOrderCode, "CANCELLED")
	if c, _ = svc.Confirm(ctx, B, c.ID); c.State != coins.StateCancelled {
		t.Fatalf("cancelled: %+v", c)
	}

	rep, err := svc.Reconcile(ctx)
	if err != nil || rep.Imbalance != 0 || len(rep.Mismatches) != 0 {
		t.Fatalf("reconcile: %+v %v", rep, err)
	}
}
