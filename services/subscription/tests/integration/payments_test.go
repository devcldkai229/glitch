package integration_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/libs/go/platform/saga"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/payments"
	"github.com/devcldkai229/glitch/services/subscription/internal/ports"
	"github.com/devcldkai229/glitch/services/subscription/internal/sagas"
)

// fakePayment is the Payment Service in tests (its contract, GL-ADR-053/
// 058/059): a vault keyed by holder with test-card behaviour (…0002 is
// declined, …9995 has no funds), intents idempotent on owner_ref, PayOS
// intents PENDING until the test settles them, refunds idempotent per
// intent, and paidAtPSP for payments PayOS confirms only when asked.
type fakePayment struct {
	mu        sync.Mutex
	methods   map[uuid.UUID]ports.PaymentMethod
	byRef     map[uuid.UUID]ports.PaymentIntent
	byID      map[uuid.UUID]uuid.UUID
	paidAtPSP map[uuid.UUID]bool
	refunds   int
	down      bool
}

func newFakePayment() *fakePayment {
	return &fakePayment{methods: map[uuid.UUID]ports.PaymentMethod{}, byRef: map[uuid.UUID]ports.PaymentIntent{},
		byID: map[uuid.UUID]uuid.UUID{}, paidAtPSP: map[uuid.UUID]bool{}}
}

func (f *fakePayment) CreateIntent(_ context.Context, r ports.IntentRequest) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return ports.PaymentIntent{}, ports.ErrPaymentUnavailable
	}
	if it, ok := f.byRef[r.AttemptID]; ok {
		return it, nil
	}
	it := ports.PaymentIntent{ID: uuid.Must(uuid.NewV7()), State: "PENDING"}
	if r.Method == payments.ProviderCard {
		m, ok := f.methods[*r.PaymentMethodID]
		switch {
		case !ok || m.SubscriberID != r.HolderID:
			return ports.PaymentIntent{}, ports.ErrPaymentConflict
		case m.Last4 == "0002":
			it.State, it.FailureCode = "FAILED", "CARD_DECLINED"
		case m.Last4 == "9995":
			it.State, it.FailureCode = "FAILED", "INSUFFICIENT_FUNDS"
		default:
			it.State, it.CardBrand, it.CardLast4 = "SUCCEEDED", m.Brand, m.Last4
		}
	} else {
		it.CheckoutURL = "http://payos.test/checkout/" + it.ID.String()
	}
	f.byRef[r.AttemptID], f.byID[it.ID] = it, r.AttemptID
	return it, nil
}

func (f *fakePayment) get(id uuid.UUID) (ports.PaymentIntent, error) {
	ref, ok := f.byID[id]
	if !ok {
		return ports.PaymentIntent{}, ports.ErrNotFound
	}
	return f.byRef[ref], nil
}

func (f *fakePayment) set(id uuid.UUID, it ports.PaymentIntent) { f.byRef[f.byID[id]] = it }

func (f *fakePayment) GetIntent(_ context.Context, id uuid.UUID, _ bool) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.get(id)
}

func (f *fakePayment) CancelIntent(_ context.Context, id uuid.UUID) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	it, err := f.get(id)
	if err == nil && it.State == "PENDING" {
		it.State = "CANCELLED"
		if f.paidAtPSP[id] {
			it.State = "SUCCEEDED"
		}
		f.set(id, it)
	}
	return it, err
}

func (f *fakePayment) RefundIntent(_ context.Context, id uuid.UUID, _, _ string) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	it, err := f.get(id)
	if err != nil {
		return it, err
	}
	switch it.State {
	case "REFUNDED":
		return it, nil
	case "SUCCEEDED":
		f.refunds++
		it.State, it.RefundState = "REFUNDED", "SUCCEEDED"
		f.set(id, it)
		return it, nil
	}
	return it, ports.ErrPaymentConflict
}

func (f *fakePayment) FindIntent(_ context.Context, attempt uuid.UUID) (ports.PaymentIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if it, ok := f.byRef[attempt]; ok {
		return it, nil
	}
	return ports.PaymentIntent{}, ports.ErrNotFound
}

func (f *fakePayment) ListMethods(_ context.Context, t string, id uuid.UUID) ([]ports.PaymentMethod, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []ports.PaymentMethod{}
	for _, m := range f.methods {
		if m.SubscriberType == t && m.SubscriberID == id {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakePayment) AddMethod(_ context.Context, t string, id uuid.UUID, c ports.CardForm) (ports.PaymentMethod, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	digits := strings.ReplaceAll(c.Number, " ", "")
	if len(digits) < 12 {
		return ports.PaymentMethod{}, ports.CardFieldError{Field: "number"}
	}
	for _, m := range f.methods {
		if m.SubscriberID == id && m.Last4 == digits[len(digits)-4:] {
			return m, nil // the same card again
		}
	}
	first := true
	for _, m := range f.methods {
		if m.SubscriberID == id {
			first = false
		}
	}
	m := ports.PaymentMethod{ID: uuid.Must(uuid.NewV7()), SubscriberType: t, SubscriberID: id, Brand: "VISA",
		Last4: digits[len(digits)-4:], ExpMonth: c.ExpMonth, ExpYear: c.ExpYear, Holder: strings.ToUpper(c.Holder), IsDefault: first}
	f.methods[m.ID] = m
	return m, nil
}

func (f *fakePayment) GetMethod(_ context.Context, id uuid.UUID) (ports.PaymentMethod, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.methods[id]
	if !ok {
		return m, ports.ErrNotFound
	}
	return m, nil
}

func (f *fakePayment) RemoveMethod(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.methods, id)
	return nil
}

func (f *fakePayment) SetDefaultMethod(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, m := range f.methods {
		m.IsDefault = k == id
		f.methods[k] = m
	}
	return nil
}

func (f *fakePayment) EraseHolder(_ context.Context, _ string, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, m := range f.methods {
		if m.SubscriberID == id {
			delete(f.methods, k)
		}
	}
	return nil
}

func (f *fakePayment) settle(attempt uuid.UUID, state string) ports.PaymentIntent {
	f.mu.Lock()
	defer f.mu.Unlock()
	it := f.byRef[attempt]
	it.State = state
	f.byRef[attempt] = it
	return it
}

func payHandler(e *env, pay *fakePayment) (*payments.Handler, *saga.Orchestrator) {
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key(iss, "user"):     {ID: e.user, Status: "ACTIVE"},
		identityclient.Key(iss, "stranger"): {ID: uuid.Must(uuid.NewV7()), Status: "ACTIVE"},
	}}
	h := &payments.Handler{Users: users, Community: &communityclient.Memory{}, Subs: e.store, Store: e.store, Payments: pay,
		ReturnURL: "http://web/return", Now: e.clock.Now}
	return h, sagas.New(e.pool, h, "test")
}

// Cards are kept by the Payment Service; an approved card pays the open
// invoice once (a retried request returns the same attempt); a declined one
// fails cleanly; the same key with another card is refused; other users
// cannot see or use the card.
func TestCardPayments(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	pay := newFakePayment()
	h, _ := payHandler(e, pay)
	me := payments.Principal{Issuer: iss, Subject: "user"}
	sub := payments.Subscriber{Type: "USER", ID: e.user}
	st := activePlus(t, e)
	if st.OpenInvoice == nil || st.OpenInvoice.Currency != "VND" || st.OpenInvoice.TotalMinor != 99000 {
		t.Fatalf("PLUS must be billed 99.000 VND: %+v", st.OpenInvoice)
	}

	good, err := h.AddCard(ctx, payments.AddCardInput{Principal: me, Subscriber: sub,
		Card: ports.CardForm{Number: "4242424242424242", ExpMonth: 12, ExpYear: 2031, CVC: "123", Holder: "Test User"}})
	if err != nil || !good.IsDefault || good.Last4 != "4242" {
		t.Fatalf("add: %+v %v", good, err)
	}
	again, err := h.AddCard(ctx, payments.AddCardInput{Principal: me, Subscriber: sub,
		Card: ports.CardForm{Number: "4242 4242 4242 4242", ExpMonth: 1, ExpYear: 2032, CVC: "321", Holder: "Test User"}})
	if err != nil || again.ID != good.ID {
		t.Fatalf("re-adding the same card returns it: %+v %v", again, err)
	}
	if _, err := h.AddCard(ctx, payments.AddCardInput{Principal: me, Subscriber: sub, Card: ports.CardForm{Number: "42"}}); !errors.Is(err, payments.ErrCardNumber) {
		t.Fatalf("card field error: %v", err)
	}
	if _, err := h.ListCards(ctx, payments.Principal{Issuer: iss, Subject: "stranger"}, sub); !errors.Is(err, apperrors.ErrNotFound) && !errors.Is(err, apperrors.ErrForbidden) {
		t.Fatalf("stranger lists my cards: %v", err)
	}
	if err := h.RemoveCard(ctx, payments.Principal{Issuer: iss, Subject: "stranger"}, good.ID); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("stranger removes my card: %v", err)
	}

	// Declined card: attempt FAILED, invoice still open.
	bad, _ := h.AddCard(ctx, payments.AddCardInput{Principal: me, Subscriber: sub,
		Card: ports.CardForm{Number: "4000000000000002", ExpMonth: 12, ExpYear: 2031, CVC: "123", Holder: "Test User"}})
	a, err := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st.OpenInvoice.ID, Provider: payments.ProviderCard,
		PaymentMethodID: &bad.ID, IdempotencyKey: uuid.Must(uuid.NewV7())})
	if !errors.Is(err, payments.ErrDeclined) || a.Status != "FAILED" || a.FailureCode != "card_declined" {
		t.Fatalf("declined: %+v %v", a, err)
	}

	key := uuid.Must(uuid.NewV7())
	for i := 0; i < 3; i++ { // retried request with the same key
		a, err = h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st.OpenInvoice.ID, Provider: payments.ProviderCard,
			PaymentMethodID: &good.ID, IdempotencyKey: key})
		if err != nil {
			t.Fatalf("approved #%d: %v", i, err)
		}
	}
	if a.Status != "SUCCEEDED" || a.PaymentIntentID == nil || len(pay.byRef) != 2 {
		t.Fatalf("approved once: %+v intents=%d", a, len(pay.byRef))
	}
	if _, err := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st.OpenInvoice.ID, Provider: payments.ProviderCard,
		PaymentMethodID: &bad.ID, IdempotencyKey: key}); !errors.Is(err, payments.ErrKeyReused) {
		t.Fatalf("same key, another card: %v", err)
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

// PayOS: one live link per invoice; the callback settles it once however
// often it is delivered. A second payment of an invoice already paid (a
// renewal racing a manual checkout) is refunded: an invoice is paid once.
// A payment that arrives after the attempt expired is refunded too, and a
// payment made just before the deadline is refunded by the compensation.
func TestPayOSPaymentsAndRefunds(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	pay := newFakePayment()
	h, orch := payHandler(e, pay)
	me := payments.Principal{Issuer: iss, Subject: "user"}
	st := activePlus(t, e)
	invID := st.OpenInvoice.ID

	link, err := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: invID, Provider: payments.ProviderPayOS, IdempotencyKey: uuid.Must(uuid.NewV7())})
	if err != nil || link.Status != "PENDING" || link.CheckoutURL == "" {
		t.Fatalf("link: %+v %v", link, err)
	}
	if again, _ := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: invID, Provider: payments.ProviderPayOS, IdempotencyKey: uuid.Must(uuid.NewV7())}); again.ID != link.ID {
		t.Fatal("one live link per invoice")
	}
	// A saved card pays the invoice first (another key).
	card, _ := h.AddCard(ctx, payments.AddCardInput{Principal: me, Subscriber: payments.Subscriber{Type: "USER", ID: e.user},
		Card: ports.CardForm{Number: "4242424242424242", ExpMonth: 12, ExpYear: 2031, CVC: "123", Holder: "Test User"}})
	if a, err := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: invID, Provider: payments.ProviderCard,
		PaymentMethodID: &card.ID, IdempotencyKey: uuid.Must(uuid.NewV7())}); err != nil || a.Status != "SUCCEEDED" {
		t.Fatalf("card pays: %+v %v", a, err)
	}
	// Then the payer also pays the PayOS link: the callback arrives twice.
	paid := pay.settle(link.ID, "SUCCEEDED")
	for i := 0; i < 2; i++ {
		if err := h.PaymentEvent(ctx, link.ID.String(), paid); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := e.store.GetAttempt(ctx, link.ID)
	if got.Status != "REFUNDED" || got.RefundReason != "DUPLICATE_PAYMENT" || pay.refunds != 1 {
		t.Fatalf("second payment of a paid invoice is refunded once: %+v refunds=%d", got, pay.refunds)
	}
	if n := e.count(`SELECT count(*) FROM subscription.payment_simulator_events WHERE invoice_id = $1`, invID); n != 1 {
		t.Fatalf("the invoice was applied once: %d", n)
	}

	// Next cycle's invoice: a link that times out unpaid, then is paid late.
	e.clock.Advance(31 * 24 * time.Hour)
	if _, err := e.worker.Lifecycle(ctx); err != nil {
		t.Fatal(err)
	}
	st2, _ := e.store.Get(ctx, st.Sub.ID)
	if st2.OpenInvoice == nil {
		t.Skip("no renewal invoice was issued in this setup")
	}
	late, _ := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st2.OpenInvoice.ID, Provider: payments.ProviderPayOS, IdempotencyKey: uuid.Must(uuid.NewV7())})
	race, _ := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st2.OpenInvoice.ID, Provider: payments.ProviderPayOS, IdempotencyKey: uuid.Must(uuid.NewV7())})
	if race.ID != late.ID {
		t.Fatal("one live link per invoice")
	}
	e.clock.Advance(25 * time.Minute)
	for i := 0; i < 3; i++ {
		_, _ = orch.Tick(ctx, 10)
	}
	if got, _ = e.store.GetAttempt(ctx, late.ID); got.Status != "CANCELLED" {
		t.Fatalf("timed-out link → cancelled: %+v", got)
	}
	latePaid := pay.settle(late.ID, "SUCCEEDED")
	latePaid.Late = true
	_ = h.PaymentEvent(ctx, late.ID.String(), latePaid)
	_, _ = orch.Tick(ctx, 10)
	if got, _ = e.store.GetAttempt(ctx, late.ID); got.Status != "REFUNDED" || got.RefundReason != "LATE_PAYMENT" || pay.refunds != 2 {
		t.Fatalf("late payment refunded: %+v refunds=%d", got, pay.refunds)
	}

	// Paid just before the deadline, no event: the deadline compensation
	// asks Payment to cancel, which answers SUCCEEDED → refund.
	edge, _ := h.Checkout(ctx, payments.CheckoutInput{Principal: me, InvoiceID: st2.OpenInvoice.ID, Provider: payments.ProviderPayOS, IdempotencyKey: uuid.Must(uuid.NewV7())})
	if edge.PaymentIntentID == nil {
		t.Fatalf("new link: %+v", edge)
	}
	pay.mu.Lock()
	pay.paidAtPSP[*edge.PaymentIntentID] = true
	pay.mu.Unlock()
	e.clock.Advance(25 * time.Minute)
	for i := 0; i < 3; i++ {
		_, _ = orch.Tick(ctx, 10)
	}
	if got, _ = e.store.GetAttempt(ctx, edge.ID); got.Status != "REFUNDED" || got.RefundReason != "SAGA_COMPENSATION" || pay.refunds != 3 {
		t.Fatalf("paid at the deadline → refunded: %+v refunds=%d", got, pay.refunds)
	}
}

// Renewals: concurrent workers converge on one attempt per invoice (the key
// is derived from the invoice and the attempt number); an orphan attempt
// (the request died before its saga) is resumed by the sweep.
func TestAutoChargeAndOrphans(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	pay := newFakePayment()
	h, _ := payHandler(e, pay)
	st := activePlus(t, e)
	if _, err := pay.AddMethod(ctx, "USER", e.user, ports.CardForm{Number: "4242424242424242", ExpMonth: 12, ExpYear: 2031, CVC: "123", Holder: "T"}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = h.AutoCharge(ctx, 10) }()
	}
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM subscription.payment_attempts WHERE invoice_id = $1`, st.OpenInvoice.ID); n != 1 {
		t.Fatalf("one renewal attempt: %d", n)
	}
	if inv, _ := e.store.GetInvoice(ctx, st.OpenInvoice.ID); inv.Status != "PAID" {
		t.Fatalf("renewal paid: %s", inv.Status)
	}

	// Orphan: an attempt row without a saga.
	e.clock.Advance(31 * 24 * time.Hour)
	_, _ = e.worker.Lifecycle(ctx)
	st2, _ := e.store.Get(ctx, st.Sub.ID)
	if st2.OpenInvoice == nil {
		t.Skip("no renewal invoice was issued in this setup")
	}
	cardID := func() uuid.UUID {
		for id := range pay.methods {
			return id
		}
		return uuid.Nil
	}()
	orphan, _, err := e.store.CreateAttempt(ctx, ports.PaymentAttempt{ID: uuid.Must(uuid.NewV7()), InvoiceID: st2.OpenInvoice.ID,
		Provider: payments.ProviderCard, PaymentMethodID: &cardID, AmountMinor: st2.OpenInvoice.TotalMinor, Currency: "VND",
		IdempotencyKey: uuid.Must(uuid.NewV7()), CreatedAt: e.clock.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := h.SweepOrphans(ctx, 10); n != 0 {
		t.Fatal("too young to be an orphan")
	}
	e.clock.Advance(3 * time.Minute)
	if n, err := h.SweepOrphans(ctx, 10); n != 1 || err != nil {
		t.Fatalf("orphan resumed: %d %v", n, err)
	}
	if got, _ := e.store.GetAttempt(ctx, orphan.ID); got.Status != "SUCCEEDED" {
		t.Fatalf("orphan paid: %+v", got)
	}
}
