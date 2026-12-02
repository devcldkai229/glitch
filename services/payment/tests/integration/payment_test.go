package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/devcldkai229/glitch/services/payment/internal/relay"
)

type links struct {
	mu     sync.Mutex
	status map[int64]string
}

func (l *links) CreateLink(_ context.Context, code, _ int64, _, _, _ string, _ time.Time) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.status[code] = "PENDING"
	return "https://pay.example/checkout/" + uuid.NewString(), nil
}

func (l *links) LinkStatus(_ context.Context, code int64) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status[code], nil
}

// TestPaymentIntents (GL-ADR-053): a card intent settles at once (or fails
// on a bad card) with its event; the same owner_ref returns the same intent
// and refuses another amount; a PayOS intent stays PENDING with a link until
// the provider says PAID; refund / cancel follow the state machine; the
// relay posts each event once as a CloudEvent with the owner's key, retries a
// failing owner and dead-letters after MaxAttempts.
func TestPaymentIntents(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	l := &links{status: map[int64]string{}}
	svc := &app.Service{Store: &postgres.Store{Pool: pool}, Links: l}
	payer := uuid.Must(uuid.NewV7())
	good := payment.CardInput{Number: "4242 4242 4242 4242", CVC: "123", Name: "Nguyen Van A", Expiry: "12/30"}

	card, created, err := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-1", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard, Card: good})
	if err != nil || !created || card.State != payment.StateSucceeded || card.CardLast4 != "4242" || card.CardBrand != "VISA" {
		t.Fatalf("card settles: %+v %v", card, err)
	}
	again, created, err := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-1", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard, Card: good})
	if err != nil || created || again.ID != card.ID {
		t.Fatalf("same owner_ref → same intent: %+v %v", again, err)
	}
	if _, _, err := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-1", Payer: payer, AmountMinor: 99_000, Method: payment.MethodCard, Card: good}); err == nil {
		t.Fatal("owner_ref reused for another amount is refused")
	}
	bad, _, _ := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-2", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard,
		Card: payment.CardInput{Number: "4242 4242 4242 4241", CVC: "123", Name: "A B", Expiry: "12/30"}})
	if bad.State != payment.StateFailed || bad.FailureCode != "CARD_INVALID" {
		t.Fatalf("bad card fails: %+v", bad)
	}

	link, _, err := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-3", Payer: payer, AmountMinor: 100_000, Method: payment.MethodPayOS})
	if err != nil || link.State != payment.StatePending || link.CheckoutURL == "" || link.ProviderRef == nil {
		t.Fatalf("payos pending with link: %+v %v", link, err)
	}
	if got, _ := svc.Get(ctx, link.ID, true); got.State != payment.StatePending {
		t.Fatal("still pending while unpaid")
	}
	l.status[*link.ProviderRef] = "PAID"
	if got, _ := svc.Get(ctx, link.ID, true); got.State != payment.StateSucceeded {
		t.Fatalf("PAID → succeeded: %+v", got)
	}
	if _, err := svc.Cancel(ctx, link.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Refund(ctx, link.ID); got.State != payment.StateRefunded {
		t.Fatalf("refund: %+v", got)
	}
	if _, err := svc.Refund(ctx, bad.ID); err == nil {
		t.Fatal("a failed payment cannot be refunded")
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
	// card succeeded, card failed, payos succeeded, payos refunded.
	if n != 4 || types["com.glitch.payment.succeeded"] != 2 || types["com.glitch.payment.failed"] != 1 || types["com.glitch.payment.refunded"] != 1 {
		t.Fatalf("every event delivered once after retries: %d %v", n, types)
	}

	// An owner that never answers: dead letter after MaxAttempts.
	_, _, _ = svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "order-4", Payer: payer, AmountMinor: 50_000, Method: payment.MethodCard, Card: good})
	down := &relay.Relay{Pool: pool, HTTP: http.DefaultClient, Owners: map[string]relay.Owner{"commerce": {URL: "http://127.0.0.1:1/x", Key: "k"}}}
	for i := 0; i < relay.MaxAttempts; i++ {
		_, _ = down.ProcessOnce(ctx)
		_, _ = pool.Exec(ctx, `UPDATE payment.outbox_events SET next_attempt_at = now() WHERE published_at IS NULL AND failure_code = 'deliver_failed'`)
	}
	var dead int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM payment.outbox_events WHERE failure_code = 'dead_letter'`).Scan(&dead)
	if dead != 1 {
		t.Fatalf("dead letter after %d attempts: %d", relay.MaxAttempts, dead)
	}
}
