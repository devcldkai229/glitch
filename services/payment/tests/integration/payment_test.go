package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/snspub"
	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/card"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/ports"
	"github.com/devcldkai229/glitch/services/payment/internal/relay"
)

// links is a fake PayOS: link states by order code, and switches to make it
// time out on create or stop answering altogether.
type links struct {
	mu          sync.Mutex
	status      map[int64]string
	createErr   error // returned by CreateLink (the link is still made when createdAnyway)
	madeAnyway  bool
	down        bool
	cancels     int
	cancelFails bool
}

func newLinks() *links { return &links{status: map[int64]string{}} }

func (l *links) CreateLink(_ context.Context, code, _ int64, _, _, _ string, _ time.Time) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.createErr != nil {
		if l.madeAnyway {
			l.status[code] = "PENDING"
		}
		return "", l.createErr
	}
	l.status[code] = "PENDING"
	return "https://pay.example/checkout/" + uuid.NewString(), nil
}

func (l *links) LinkStatus(_ context.Context, code int64) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.down {
		return "", ports.ErrUnavailable
	}
	s, ok := l.status[code]
	if !ok {
		return "", ports.ErrLinkNotFound
	}
	return s, nil
}

func (l *links) CancelLink(_ context.Context, code int64, _ string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.down || l.cancelFails {
		return ports.ErrUnavailable
	}
	l.cancels++
	if l.status[code] == "PENDING" {
		l.status[code] = "CANCELLED"
	}
	return nil
}

func (l *links) set(code int64, s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.status[code] = s
}

type refunder struct {
	mu    sync.Mutex
	fail  bool
	calls int
}

func (r *refunder) Refund(_ context.Context, _ string, _ *int64, id uuid.UUID, _ int64) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	if r.fail {
		return "", ports.ErrUnavailable
	}
	return "ref-" + id.String(), nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func service(pool *pgxpool.Pool) (*app.Service, *links, *refunder, *clock) {
	l, r := newLinks(), &refunder{}
	c := &clock{t: time.Now().UTC()}
	return &app.Service{Store: &postgres.Store{Pool: pool}, Links: l, Refunds: r, Now: c.now}, l, r, c
}

var good = payment.CardInput{Number: "4242 4242 4242 4242", CVC: "123", Name: "Nguyen Van A", Expiry: "12/30"}

func payos(t *testing.T, svc *app.Service, ref string) ports.Intent {
	t.Helper()
	it, _, err := svc.Create(context.Background(), app.CreateInput{Owner: "commerce", OwnerRef: ref, Payer: uuid.Must(uuid.NewV7()),
		AmountMinor: 100_000, Method: payment.MethodPayOS, Purpose: "TOPUP"})
	if err != nil {
		t.Fatalf("create %s: %v", ref, err)
	}
	return it
}

func outboxTypes(t *testing.T, pool *pgxpool.Pool, intent uuid.UUID) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT event_type FROM payment.outbox_events WHERE aggregate_id = $1 AND channel = 'callback' ORDER BY created_at, event_id`, intent)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

// TestPaymentIntents (GL-ADR-053): a card intent settles at once (or fails
// on a bad or declined card) with its event and history; the same owner_ref
// returns the same intent and refuses another amount; a PayOS intent stays
// PENDING with a link until the provider says PAID; the relay posts each
// event once as a CloudEvent with the owner's key, retries a failing owner
// and dead-letters after MaxAttempts.
func TestPaymentIntents(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, l, _, _ := service(pool)
	payer := uuid.Must(uuid.NewV7())

	card, created, err := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-1", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard, Card: good, Purpose: "TOPUP"})
	if err != nil || !created || card.State != payment.StateSucceeded || card.CardLast4 != "4242" || card.CardBrand != "VISA" || card.Purpose != "TOPUP" {
		t.Fatalf("card settles: %+v %v", card, err)
	}
	again, created, err := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-1", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard, Card: good})
	if err != nil || created || again.ID != card.ID {
		t.Fatalf("same owner_ref → same intent: %+v %v", again, err)
	}
	if _, _, err := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-1", Payer: payer, AmountMinor: 99_000, Method: payment.MethodCard, Card: good}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("owner_ref reused for another amount is refused: %v", err)
	}
	bad, _, _ := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-2", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard,
		Card: payment.CardInput{Number: "4242 4242 4242 4241", CVC: "123", Name: "A B", Expiry: "12/30"}})
	if bad.State != payment.StateFailed || bad.FailureCode != "CARD_INVALID" {
		t.Fatalf("bad card fails: %+v", bad)
	}
	declined, _, _ := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-2b", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard,
		Card: payment.CardInput{Number: "4000 0000 0000 0002", CVC: "123", Name: "A B", Expiry: "12/30"}})
	if declined.State != payment.StateFailed || declined.FailureCode != "CARD_DECLINED" {
		t.Fatalf("test card …0002 is declined: %+v", declined)
	}

	link := payos(t, svc, "order-3")
	if link.State != payment.StatePending || link.CheckoutURL == "" || link.ProviderRef == nil || link.LinkState != payment.LinkCreated {
		t.Fatalf("payos pending with link: %+v", link)
	}
	if got, _ := svc.Get(ctx, link.ID, true); got.State != payment.StatePending {
		t.Fatal("still pending while unpaid")
	}
	l.set(*link.ProviderRef, "PAID")
	if got, _ := svc.Get(ctx, link.ID, true); got.State != payment.StateSucceeded || got.LateSuccess {
		t.Fatalf("PAID → succeeded: %+v", got)
	}
	if got, _ := svc.Cancel(ctx, link.ID); got.State != payment.StateSucceeded {
		t.Fatalf("cancel of a paid intent changes nothing: %+v", got)
	}
	var hist int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM payment.intent_transitions WHERE intent_id = $1`, link.ID).Scan(&hist)
	if hist != 2 {
		t.Fatalf("history PENDING, SUCCEEDED: %d", hist)
	}

	// Relay: deliver to a fake owner that fails twice, then accepts.
	var mu sync.Mutex
	var got []map[string]any
	fails := 2
	owner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("X-Glitch-Internal-Key") != "commerce-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if fails > 0 {
			fails--
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var ev map[string]any
		_ = json.Unmarshal(raw, &ev)
		got = append(got, ev)
	}))
	defer owner.Close()
	rl := &relay.Relay{Pool: pool, HTTP: owner.Client(), Owners: map[string]relay.Owner{"commerce": {URL: owner.URL, Key: "commerce-key"}}}
	for i := 0; i < 6; i++ {
		_, _ = rl.ProcessOnce(ctx)
		_, _ = pool.Exec(ctx, `UPDATE payment.outbox_events SET next_attempt_at = now() WHERE published_at IS NULL AND failure_code = 'deliver_failed'`)
	}
	mu.Lock()
	n := len(got)
	types := map[string]int{}
	for _, ev := range got {
		types[ev["type"].(string)]++
		if ev["specversion"] != "1.0" || ev["source"] != "/glitch/payment" {
			t.Fatalf("CloudEvent: %v", ev)
		}
	}
	mu.Unlock()
	// card succeeded, card invalid, card declined, payos succeeded.
	if n != 4 || types["com.glitch.payment.succeeded"] != 2 || types["com.glitch.payment.failed"] != 2 {
		t.Fatalf("every event delivered once after retries: %d %v", n, types)
	}

	// An owner that never answers: dead letter after MaxAttempts.
	_, _, _ = svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-4", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard, Card: good})
	down := &relay.Relay{Pool: pool, HTTP: http.DefaultClient, Owners: map[string]relay.Owner{"commerce": {URL: "http://127.0.0.1:1/x", Key: "k"}}}
	for i := 0; i < relay.MaxAttempts; i++ {
		_, _ = down.ProcessOnce(ctx)
		_, _ = pool.Exec(ctx, `UPDATE payment.outbox_events SET next_attempt_at = now() WHERE published_at IS NULL AND failure_code = 'deliver_failed'`)
	}
	store := &postgres.Store{Pool: pool}
	dl, _ := store.DeadLetters(ctx, 10)
	if len(dl) != 1 {
		t.Fatalf("dead letter after %d attempts: %d", relay.MaxAttempts, len(dl))
	}
	if n, _ := store.ReplayDeadLetters(ctx, []uuid.UUID{dl[0].EventID}); n != 1 {
		t.Fatal("dead letter replayed")
	}
}

// TestPSPTimeoutOnCreate (GL-ADR-058): a link create that times out is not a
// failure; the reconciler asks PayOS by order code: a link that exists is
// cancelled (the payer never got it) and one that does not fails the intent.
func TestPSPTimeoutOnCreate(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, l, _, c := service(pool)

	l.createErr, l.madeAnyway = ports.ErrUnknownOutcome, true
	made := payos(t, svc, "made")
	if made.State != payment.StatePending || made.LinkState != payment.LinkUnknown || made.CheckoutURL != "" {
		t.Fatalf("unknown outcome stays pending: %+v", made)
	}
	l.madeAnyway = false
	lost := payos(t, svc, "lost")
	l.createErr = nil

	if n, _ := svc.Reconcile(ctx, 10); n != 0 {
		t.Fatal("not due before UnknownLinkAfter")
	}
	c.t = c.t.Add(payment.UnknownLinkAfter + time.Second)
	if n, err := svc.Reconcile(ctx, 10); n != 2 || err != nil {
		t.Fatalf("both reconciled: %d %v", n, err)
	}
	if got, _ := svc.Get(ctx, made.ID, false); got.State != payment.StateCancelled || got.FailureCode != "LINK_UNKNOWN" || l.cancels != 1 {
		t.Fatalf("existing unknown link cancelled: %+v cancels=%d", got, l.cancels)
	}
	if got, _ := svc.Get(ctx, lost.ID, false); got.State != payment.StateFailed || got.FailureCode != "LINK_NOT_CREATED" {
		t.Fatalf("link never made → failed: %+v", got)
	}
}

// TestCancelWhilePSPDownThenLatePayment: the owner's cancel succeeds while
// PayOS is down, the intent stays scheduled; when PayOS answers PAID later
// the intent is a late success and the owner is told (payment.succeeded,
// late=true) so it refunds.
func TestCancelWhilePSPDownThenLatePayment(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, l, _, c := service(pool)
	it := payos(t, svc, "late")

	l.down = true
	got, err := svc.Cancel(ctx, it.ID)
	if err != nil || got.State != payment.StateCancelled || got.NextReconcileAt == nil {
		t.Fatalf("cancel succeeds locally and stays scheduled: %+v %v", got, err)
	}
	l.down = false
	l.set(*it.ProviderRef, "PAID") // the payer paid just before the cancel
	c.t = c.t.Add(time.Hour)
	if _, err := svc.Reconcile(ctx, 10); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.Get(ctx, it.ID, false)
	if got.State != payment.StateSucceeded || !got.LateSuccess || got.NextReconcileAt != nil {
		t.Fatalf("late success: %+v", got)
	}
	types := outboxTypes(t, pool, it.ID)
	if len(types) != 2 || types[0] != "payment.cancelled" || types[1] != "payment.succeeded" {
		t.Fatalf("owner told cancelled then succeeded: %v", types)
	}
	var late bool
	_ = pool.QueryRow(ctx, `SELECT (payload->>'late')::boolean FROM payment.outbox_events WHERE aggregate_id = $1 AND event_type = 'payment.succeeded'`, it.ID).Scan(&late)
	if !late {
		t.Fatal("event carries late=true")
	}
}

// TestPendingExpiresWhenPSPUnreachable: a PENDING intent past expiry +
// grace with PayOS still down expires locally and stays scheduled; the
// gauge counts it.
func TestPendingExpiresWhenPSPUnreachable(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, l, _, c := service(pool)
	it := payos(t, svc, "unreachable")
	l.down = true
	c.t = it.ExpiresAt.Add(payment.UnreachableGrace + time.Minute)
	if _, err := svc.Reconcile(ctx, 10); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, it.ID, false)
	if got.State != payment.StateExpired || got.FailureCode != "PSP_UNREACHABLE" || got.NextReconcileAt == nil {
		t.Fatalf("expired locally, still reconciling: %+v", got)
	}
	g, err := (&postgres.Store{Pool: pool}).ReadGauges(ctx, c.t)
	if err != nil || g.Unresolved != 1 {
		t.Fatalf("unresolved gauge: %+v %v", g, err)
	}
	// PayOS back: the link expired there too → confirmed, no longer scheduled.
	l.down = false
	l.set(*it.ProviderRef, "EXPIRED")
	c.t = c.t.Add(time.Hour)
	_, _ = svc.Reconcile(ctx, 10)
	if got, _ := svc.Get(ctx, it.ID, false); got.NextReconcileAt != nil {
		t.Fatalf("confirmed: %+v", got)
	}
}

// TestRefunds: idempotent on (intent, key), one live refund per intent,
// retried with backoff, FAILED after RefundMaxAttempts with
// payment.refund_failed, retried by an operator.
func TestRefunds(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, _, r, c := service(pool)
	payer := uuid.Must(uuid.NewV7())
	card, _, _ := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "r-1", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard, Card: good})

	in := app.RefundInput{Intent: card.ID, Key: "refund-key-1", Reason: "SAGA_COMPENSATION", RequestedBy: "owner:commerce"}
	got, err := svc.RequestRefund(ctx, in)
	if err != nil || got.State != payment.StateRefunded || got.Refund == nil || got.Refund.State != payment.RefundSucceeded {
		t.Fatalf("card refund settles at once: %+v %v", got, err)
	}
	again, _ := svc.RequestRefund(ctx, in)
	in.Key = "another-key-2"
	other, _ := svc.RequestRefund(ctx, in)
	if again.Refund.ID != got.Refund.ID || other.Refund.ID != got.Refund.ID || r.calls != 1 {
		t.Fatalf("one refund, one provider call: %v %v calls=%d", again.Refund, other.Refund, r.calls)
	}
	bad, _, _ := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "r-2", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard,
		Card: payment.CardInput{Number: "4000 0000 0000 0002", CVC: "123", Name: "A B", Expiry: "12/30"}})
	if _, err := svc.RequestRefund(ctx, app.RefundInput{Intent: bad.ID, Key: "refund-key-3", Reason: "OPERATOR", RequestedBy: "operator:x"}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("a failed payment cannot be refunded: %v", err)
	}

	// The provider refuses: retried with backoff, then FAILED (event, gauge).
	card2, _, _ := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "r-3", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard, Card: good})
	r.fail = true
	got, _ = svc.RequestRefund(ctx, app.RefundInput{Intent: card2.ID, Key: "refund-key-4", Reason: "LATE_PAYMENT", RequestedBy: "owner:commerce"})
	if got.State != payment.StateSucceeded || got.Refund.State != payment.RefundPending || got.Refund.Attempts != 1 {
		t.Fatalf("pending after a failed attempt: %+v %+v", got, got.Refund)
	}
	for i := 0; i < payment.RefundMaxAttempts+2; i++ {
		c.t = c.t.Add(10 * time.Minute)
		_, _ = svc.ProcessRefunds(ctx, 10)
	}
	got, _ = svc.Get(ctx, card2.ID, false)
	if got.Refund.State != payment.RefundFailed || got.Refund.Attempts != payment.RefundMaxAttempts {
		t.Fatalf("failed after max attempts: %+v", got.Refund)
	}
	if types := outboxTypes(t, pool, card2.ID); types[len(types)-1] != payment.EventRefundFailed {
		t.Fatalf("refund_failed event: %v", types)
	}
	r.fail = false
	if _, err := svc.RetryRefund(ctx, got.Refund.ID, "op-1"); err != nil {
		t.Fatal(err)
	}
	c.t = c.t.Add(time.Minute)
	_, _ = svc.ProcessRefunds(ctx, 10)
	if got, _ = svc.Get(ctx, card2.ID, false); got.State != payment.StateRefunded {
		t.Fatalf("operator retry refunds: %+v %+v", got, got.Refund)
	}
}

// TestWebhookInbox: a verified notification is stored once, applied by the
// worker with a guarded move; a repeat, an unknown order and a wrong amount
// change nothing.
func TestWebhookInbox(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, _, _, _ := service(pool)
	it := payos(t, svc, "wh-1")
	other := payos(t, svc, "wh-2")
	ev := ports.ProviderEvent{Provider: "payos", EventID: "ref-1", OrderCode: *it.ProviderRef, Paid: true, AmountMinor: 100_000, Payload: json.RawMessage(`{}`)}
	if dup, err := svc.AcceptWebhook(ctx, ev); dup || err != nil {
		t.Fatalf("stored: %v %v", dup, err)
	}
	if dup, _ := svc.AcceptWebhook(ctx, ev); !dup {
		t.Fatal("same provider event is a duplicate")
	}
	ev.EventID = "ref-2" // a second notification of the same payment
	_, _ = svc.AcceptWebhook(ctx, ev)
	_, _ = svc.AcceptWebhook(ctx, ports.ProviderEvent{Provider: "payos", EventID: "ref-3", OrderCode: *other.ProviderRef, Paid: true, AmountMinor: 1_000, Payload: json.RawMessage(`{}`)})
	_, _ = svc.AcceptWebhook(ctx, ports.ProviderEvent{Provider: "payos", EventID: "ref-4", OrderCode: 42, Paid: true, AmountMinor: 1_000, Payload: json.RawMessage(`{}`)})
	if n, err := svc.ProcessWebhooks(ctx, 10); n != 4 || err != nil {
		t.Fatalf("processed: %d %v", n, err)
	}
	outcomes := map[string]string{}
	rows, _ := pool.Query(ctx, `SELECT provider_event_id, outcome FROM payment.provider_events`)
	for rows.Next() {
		var id, o string
		_ = rows.Scan(&id, &o)
		outcomes[id] = o
	}
	rows.Close()
	if outcomes["ref-1"] != "APPLIED" && outcomes["ref-2"] != "APPLIED" || outcomes["ref-3"] != "AMOUNT_MISMATCH" || outcomes["ref-4"] != "UNKNOWN_ORDER" {
		t.Fatalf("outcomes: %v", outcomes)
	}
	if outcomes["ref-1"] == outcomes["ref-2"] {
		t.Fatalf("one applied, one duplicate: %v", outcomes)
	}
	if got, _ := svc.Get(ctx, it.ID, false); got.State != payment.StateSucceeded {
		t.Fatalf("paid by webhook: %+v", got)
	}
	if got, _ := svc.Get(ctx, other.ID, false); got.State != payment.StatePending {
		t.Fatalf("wrong amount not applied: %+v", got)
	}
}

// TestCardVault (GL-ADR-059): saving the same card twice returns the saved
// one; the first card is the default; a saved card is charged by test-card
// behaviour and only for its holder; erasure removes every card.
func TestCardVault(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, _, _, _ := service(pool)
	store := &postgres.Store{Pool: pool}
	svc.Vault, svc.FingerprintKey = store, []byte("0123456789abcdef0123456789abcdef")
	user := uuid.Must(uuid.NewV7())
	visa := card.Input{Number: "4242 4242 4242 4242", ExpMonth: 12, ExpYear: 2030, CVC: "123", Holder: "Nguyen Van A"}

	m, created, err := svc.AddMethod(ctx, app.AddMethodInput{HolderType: "USER", HolderID: user, Card: visa})
	if err != nil || !created || !m.IsDefault || m.Last4 != "4242" {
		t.Fatalf("saved: %+v %v %v", m, created, err)
	}
	again, created, err := svc.AddMethod(ctx, app.AddMethodInput{HolderType: "USER", HolderID: user, Card: visa})
	if err != nil || created || again.ID != m.ID {
		t.Fatalf("re-adding the same card returns it: %+v %v %v", again, created, err)
	}
	if _, _, err := svc.AddMethod(ctx, app.AddMethodInput{HolderType: "USER", HolderID: user,
		Card: card.Input{Number: "4242 4242 4242 4241", ExpMonth: 12, ExpYear: 2030, CVC: "123", Holder: "A"}}); !errors.Is(err, app.ErrCardNumber) {
		t.Fatalf("bad number: %v", err)
	}
	declining, _, _ := svc.AddMethod(ctx, app.AddMethodInput{HolderType: "USER", HolderID: user,
		Card: card.Input{Number: "4000 0000 0000 0002", ExpMonth: 12, ExpYear: 2030, CVC: "123", Holder: "A"}})
	if list, _ := svc.ListMethods(ctx, "USER", user); len(list) != 2 {
		t.Fatalf("two cards: %d", len(list))
	}

	charge := func(ref string, method uuid.UUID, holder uuid.UUID) (ports.Intent, error) {
		it, _, err := svc.Create(ctx, app.CreateInput{Owner: "subscription", OwnerRef: ref, Payer: user, AmountMinor: 99_000,
			Method: payment.MethodCard, Purpose: "SUBSCRIPTION", PaymentMethodID: &method, HolderType: "USER", HolderID: holder})
		return it, err
	}
	if it, err := charge("inv-1", m.ID, user); err != nil || it.State != payment.StateSucceeded || it.PaymentMethodID == nil || *it.PaymentMethodID != m.ID {
		t.Fatalf("saved card charged: %+v %v", it, err)
	}
	if it, _ := charge("inv-2", declining.ID, user); it.State != payment.StateFailed || it.FailureCode != "CARD_DECLINED" {
		t.Fatalf("declining card: %+v", it)
	}
	if _, err := charge("inv-3", m.ID, uuid.Must(uuid.NewV7())); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("another holder's card is refused: %v", err)
	}
	if err := svc.SetDefaultMethod(ctx, declining.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveMethod(ctx, declining.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.ListMethods(ctx, "USER", user); len(list) != 1 || !list[0].IsDefault {
		t.Fatalf("removing the default promotes the other: %+v", list)
	}
	if n, _ := svc.EraseHolder(ctx, "USER", user); n != 1 {
		t.Fatalf("erased: %d", n)
	}
	if list, _ := svc.ListMethods(ctx, "USER", user); len(list) != 0 {
		t.Fatal("no cards after erasure")
	}
}

type bus struct {
	mu     sync.Mutex
	events []snspub.Event
}

func (b *bus) Publish(_ context.Context, e snspub.Event) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, e)
	return nil
}

// TestEventBusChannel (GL-ADR-058): with the bus on, each state change is
// written twice — the owner's callback and the bus copy for Notification —
// and the relay delivers each on its own channel.
func TestEventBusChannel(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, _, _, _ := service(pool)
	svc.Store = &postgres.Store{Pool: pool, Bus: true}
	it, _, err := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "bus-1", Payer: uuid.Must(uuid.NewV7()), AmountMinor: 50_000,
		Method: payment.MethodCard, Card: good, Purpose: "TOPUP"})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM payment.outbox_events WHERE aggregate_id = $1`, it.ID).Scan(&n)
	if n != 2 {
		t.Fatalf("callback + bus rows: %d", n)
	}
	owner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer owner.Close()
	b := &bus{}
	rl := &relay.Relay{Pool: pool, HTTP: owner.Client(), Bus: b, Owners: map[string]relay.Owner{"commerce": {URL: owner.URL, Key: "k"}}}
	if _, err := rl.ProcessOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM payment.outbox_events WHERE aggregate_id = $1 AND published_at IS NULL`, it.ID).Scan(&n)
	if n != 0 || len(b.events) != 1 || b.events[0].Type != "payment.succeeded" || b.events[0].Intent != it.ID.String() {
		t.Fatalf("both delivered: undelivered=%d bus=%+v", n, b.events)
	}
	var p map[string]any
	if err := json.Unmarshal(b.events[0].Payload, &p); err != nil || p["payer_id"] == nil || p["purpose"] != "TOPUP" {
		t.Fatalf("bus payload: %v %v", p, err)
	}
}

type manualRefunder struct{}

func (manualRefunder) Refund(context.Context, string, *int64, uuid.UUID, int64) (string, error) {
	return "", ports.ErrManualRefund
}

// TestManualRefunds (DRIFT-26): a provider without a refund API fails the
// refund at once (MANUAL_REQUIRED, refund_failed event); the operator's
// bank transfer is recorded once, idempotently, with the operator as source.
func TestManualRefunds(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, _, _, _ := service(pool)
	svc.Refunds = manualRefunder{}
	payer := uuid.Must(uuid.NewV7())
	it, _, _ := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "m-1", Payer: payer, AmountMinor: 70_000, Method: payment.MethodCard, Card: good})

	got, err := svc.RequestRefund(ctx, app.RefundInput{Intent: it.ID, Key: "manual-key-1", Reason: "LATE_PAYMENT", RequestedBy: "owner:commerce"})
	if err != nil || got.State != payment.StateSucceeded || got.Refund == nil {
		t.Fatalf("request: %+v %v", got, err)
	}
	got, _ = svc.Get(ctx, it.ID, false)
	if got.Refund.State != payment.RefundFailed || got.Refund.FailureCode != "MANUAL_REQUIRED" || got.Refund.Attempts != 1 {
		t.Fatalf("manual refund fails at once: %+v", got.Refund)
	}
	if types := outboxTypes(t, pool, it.ID); types[len(types)-1] != payment.EventRefundFailed {
		t.Fatalf("refund_failed event: %v", types)
	}
	refundID := got.Refund.ID

	for _, c := range []struct{ op, ref string }{{"", "VCB-2026120612345"}, {"op-1", "x"}, {"op-1", "has space"}, {"op-1", "drop;table"}} {
		if _, err := svc.SettleRefundManually(ctx, refundID, c.op, c.ref); !errors.Is(err, app.ErrInvalid) {
			t.Fatalf("operator=%q ref=%q must be invalid: %v", c.op, c.ref, err)
		}
	}
	if _, err := svc.SettleRefundManually(ctx, uuid.Must(uuid.NewV7()), "op-1", "VCB-2026120612345"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("unknown refund: %v", err)
	}

	done, err := svc.SettleRefundManually(ctx, refundID, "op-1", "VCB-2026120612345")
	if err != nil || done.State != payment.StateRefunded || done.Refund == nil || done.Refund.State != payment.RefundSucceeded {
		t.Fatalf("settled: %+v %v", done, err)
	}
	var ref, by, source string
	if err := pool.QueryRow(ctx, `SELECT provider_ref, requested_by FROM payment.refunds WHERE id = $1`, refundID).Scan(&ref, &by); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT source FROM payment.intent_transitions WHERE intent_id = $1 ORDER BY id DESC LIMIT 1`, it.ID).Scan(&source); err != nil {
		t.Fatal(err)
	}
	if ref != "MANUAL:VCB-2026120612345" || !strings.Contains(by, "settled-by:op-1") || source != payment.SourceOperator {
		t.Fatalf("recorded ref=%q by=%q source=%q", ref, by, source)
	}
	n := len(outboxTypes(t, pool, it.ID))
	again, err := svc.SettleRefundManually(ctx, refundID, "op-2", "VCB-OTHER-0001")
	if err != nil || again.State != payment.StateRefunded || len(outboxTypes(t, pool, it.ID)) != n {
		t.Fatalf("second settle must be a no-op: %+v %v", again, err)
	}
}
