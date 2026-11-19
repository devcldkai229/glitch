package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/payos"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/payments"
	"github.com/devcldkai229/glitch/services/subscription/internal/domain/card"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
)

const testChecksum = "integration-checksum-key-0123456789"

// fakeLinks records created links; its webhook check is the real verifier.
type fakeLinks struct {
	mu     sync.Mutex
	links  map[int64]ports.LinkRequest
	status map[int64]string
}

func (f *fakeLinks) CreateLink(_ context.Context, in ports.LinkRequest) (ports.Link, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.links[in.OrderCode] = in
	f.status[in.OrderCode] = "PENDING"
	return ports.Link{CheckoutURL: "http://payos.test/checkout/x", QRCode: "QR", ProviderRef: "x"}, nil
}

func (f *fakeLinks) GetLink(_ context.Context, code int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status[code], nil
}

func (f *fakeLinks) VerifyWebhook(body []byte) (ports.WebhookEvent, error) {
	return payos.VerifyWebhook(testChecksum, body)
}

func webhook(order, amount int64) []byte {
	data := map[string]any{"orderCode": order, "amount": amount, "description": "GLITCH", "code": "00", "desc": "success"}
	raw, _ := json.Marshal(data)
	var parsed map[string]any
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	_ = d.Decode(&parsed)
	b, _ := json.Marshal(map[string]any{"code": "00", "success": true, "data": data,
		"signature": payos.Sign(testChecksum, payos.DataSignatureData(parsed))})
	return b
}

func payHandler(e *env, links ports.PaymentLinks) *payments.Handler {
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(iss, "user"):     {ID: e.user, Status: "ACTIVE"},
		identityclient.Key(iss, "stranger"): {ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE"},
	}}
	return &payments.Handler{Users: users, Community: &communityclient.Memory{}, Subs: e.store, Store: e.store, Links: links,
		FingerprintKey: []byte("integration-fingerprint-key-0123456789"), ReturnURL: "http://web/return", CancelURL: "http://web/return",
		Now: e.clock.Now}
}

// Card vault: only safe fields are stored, duplicates are refused, an
// approved card pays the open invoice once, a declined one fails cleanly,
// and other users cannot see or use the card.
func TestCardPayments(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	h := payHandler(e, nil)
	me := payments.Principal{Issuer: iss, Subject: "user"}
	sub := payments.Subscriber{Type: "USER", ID: e.user}
	st := activePlus(t, e)
	if st.OpenInvoice == nil || st.OpenInvoice.Currency != "VND" || st.OpenInvoice.TotalMinor != 99000 {
		t.Fatalf("PLUS must be billed 99.000 VND: %+v", st.OpenInvoice)
	}

	const pan = "4242424242424242"
	good, err := h.AddCard(ctx, payments.AddCardInput{Principal: me, Subscriber: sub,
		Card: card.Input{Number: pan, ExpMonth: 12, ExpYear: 2031, CVC: "123", Holder: "Test User"}})
	if err != nil || !good.IsDefault || good.Last4 != "4242" {
		t.Fatalf("add: %+v %v", good, err)
	}
	if _, err := h.AddCard(ctx, payments.AddCardInput{Principal: me, Subscriber: sub,
		Card: card.Input{Number: "4242 4242 4242 4242", ExpMonth: 1, ExpYear: 2032, CVC: "321", Holder: "Test User"}}); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("duplicate card: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM subscription.payment_methods p WHERE position($1 in p::text) > 0 OR position('123' in p.holder_name) > 0`, pan); n != 0 {
		t.Fatal("the full card number (or CVC) must never be stored")
	}
	// Another user's billing is concealed (404), never listed.
	if _, err := h.ListCards(ctx, payments.Principal{Issuer: iss, Subject: "stranger"}, sub); !errors.Is(err, apperrors.ErrNotFound) && !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("stranger lists my cards: %v", err)
	}

	// Declined card: attempt FAILED, invoice still open.
	bad, err := h.AddCard(ctx, payments.AddCardInput{Principal: me, Subscriber: sub,
		Card: card.Input{Number: "4000000000000002", ExpMonth: 12, ExpYear: 2031, CVC: "123", Holder: "Test User"}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st.OpenInvoice.ID, Provider: payments.ProviderCard,
		PaymentMethodID: &bad.ID, IdempotencyKey: uuid.Must(uuid.NewV7())})
	if !errors.Is(err, payments.ErrDeclined) || a.Status != "FAILED" {
		t.Fatalf("declined: %+v %v", a, err)
	}

	key := uuid.Must(uuid.NewV7())
	for i := 0; i < 3; i++ { // retried request with the same key
		a, err = h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st.OpenInvoice.ID, Provider: payments.ProviderCard,
			PaymentMethodID: &good.ID, IdempotencyKey: key})
		if err != nil && i == 0 {
			t.Fatalf("approved: %v", err)
		}
	}
	if a.Status != "SUCCEEDED" {
		t.Fatalf("approved status: %s", a.Status)
	}
	inv, _ := e.store.GetInvoice(ctx, st.OpenInvoice.ID)
	if inv.Status != "PAID" {
		t.Fatalf("invoice: %s", inv.Status)
	}
	if lim := e.feature("USER", e.user, "community.owned_max").Limit; lim == nil || *lim != 50 {
		t.Fatalf("PLUS entitlements after payment: %v", lim)
	}
	if _, err := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st.OpenInvoice.ID, Provider: payments.ProviderCard,
		PaymentMethodID: &good.ID, IdempotencyKey: uuid.Must(uuid.NewV7())}); !errors.Is(err, payments.ErrNotPayable) {
		t.Fatalf("paid invoice: %v", err)
	}
}

// PayOS: one live link per invoice; a forged webhook is refused; a valid
// one applied twice pays once; a wrong amount is ignored.
func TestPayOSPayments(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	links := &fakeLinks{links: map[int64]ports.LinkRequest{}, status: map[int64]string{}}
	h := payHandler(e, links)
	me := payments.Principal{Issuer: iss, Subject: "user"}
	st := activePlus(t, e)

	a, err := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st.OpenInvoice.ID, Provider: payments.ProviderPayOS, IdempotencyKey: uuid.Must(uuid.NewV7())})
	if err != nil || a.CheckoutURL == "" || a.Status != "PENDING" {
		t.Fatalf("link: %+v %v", a, err)
	}
	if req := links.links[a.OrderCode]; req.Amount != 99000 || len(req.Description) > 25 || !strings.Contains(req.ReturnURL, a.ID.String()) {
		t.Fatalf("link request: %+v", req)
	}
	again, _ := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st.OpenInvoice.ID, Provider: payments.ProviderPayOS, IdempotencyKey: uuid.Must(uuid.NewV7())})
	if again.ID != a.ID {
		t.Fatal("a second checkout must reuse the live link")
	}

	forged := strings.Replace(string(webhook(a.OrderCode, 99000)), `"amount":99000`, `"amount":99001`, 1)
	if err := h.Webhook(ctx, []byte(forged)); !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("forged: %v", err)
	}
	if err := h.Webhook(ctx, webhook(a.OrderCode, 1000)); err != nil { // signed but wrong amount
		t.Fatal(err)
	}
	if got, _ := e.store.GetAttempt(ctx, a.ID); got.Status != "PENDING" {
		t.Fatal("a wrong amount must not settle")
	}
	for i := 0; i < 2; i++ {
		if err := h.Webhook(ctx, webhook(a.OrderCode, 99000)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := h.GetPayment(ctx, me, a.ID)
	if err != nil || got.Status != "SUCCEEDED" {
		t.Fatalf("after webhook: %+v %v", got, err)
	}
	if n := e.count(`SELECT count(*) FROM subscription.payment_simulator_events WHERE event_key=$1`, a.ID); n != 1 {
		t.Fatalf("payment applied %d times", n)
	}
	if _, err := h.GetPayment(ctx, payments.Principal{Issuer: iss, Subject: "stranger"}, a.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("stranger reads my payment: %v", err)
	}
}

// Without a webhook (local dev), the return page's poll settles the payment.
func TestPayOSPollSettles(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	links := &fakeLinks{links: map[int64]ports.LinkRequest{}, status: map[int64]string{}}
	h := payHandler(e, links)
	me := payments.Principal{Issuer: iss, Subject: "user"}
	st := activePlus(t, e)
	a, err := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st.OpenInvoice.ID, Provider: payments.ProviderPayOS, IdempotencyKey: uuid.Must(uuid.NewV7())})
	if err != nil {
		t.Fatal(err)
	}
	links.mu.Lock()
	links.status[a.OrderCode] = "PAID"
	links.mu.Unlock()
	got, err := h.GetPayment(ctx, me, a.ID)
	if err != nil || got.Status != "SUCCEEDED" {
		t.Fatalf("poll: %+v %v", got, err)
	}
	if inv, _ := e.store.GetInvoice(ctx, st.OpenInvoice.ID); inv.Status != "PAID" {
		t.Fatalf("invoice: %s", inv.Status)
	}
}
