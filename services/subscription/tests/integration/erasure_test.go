package integration_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/subscription/internal/application/erasure"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/paymentsim"
)

// An erased user's paid PLUS is cancelled at once: no open invoice is left,
// entitlements back to FREE, normal outbox events, plus one
// completion answer. A redelivery changes nothing but answers again.
func TestSubscriptionErasure(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	st := activePlus(t, e)
	if _, err := e.pay.Handle(ctx, paymentsim.Input{Issuer: iss, Subject: "user", InvoiceID: st.OpenInvoice.ID,
		EventKey: uuid.Must(uuid.NewV7()), Outcome: "SUCCEEDED"}); err != nil {
		t.Fatal(err)
	}
	if e.feature("USER", e.user, "community.owned_max").Limit == nil || *e.feature("USER", e.user, "community.owned_max").Limit != 50 {
		t.Fatal("precondition: PLUS entitlements")
	}

	request := uuid.Must(uuid.NewV7())
	body, _ := json.Marshal(map[string]any{"event_type": "identity.user.deletion_started",
		"payload": map[string]any{"user_id": e.user, "request_id": request, "services": []string{"subscription"}}})
	c := &erasure.Consumer{Store: e.store, Now: e.clock.Now}
	if err := c.HandleMessage(ctx, body); err != nil {
		t.Fatal(err)
	}
	got, err := e.store.Get(ctx, st.Sub.ID)
	if err != nil || got.Sub.Status != "CANCELED" {
		t.Fatalf("status: %v %v", got.Sub.Status, err)
	}
	if n := e.count(`SELECT count(*) FROM subscription.invoices WHERE subscription_id=$1 AND status='ISSUED'`, st.Sub.ID); n != 0 {
		t.Fatalf("open invoices: %d", n)
	}
	if lim := e.feature("USER", e.user, "community.owned_max").Limit; lim == nil || *lim != 5 {
		t.Fatalf("entitlements must fall back to FREE: %v", lim)
	}
	if n := e.count(`SELECT count(*) FROM subscription.outbox_events WHERE event_type='subscription.user_erasure_completed'`); n != 1 {
		t.Fatalf("completion: %d", n)
	}
	if err := c.HandleMessage(ctx, body); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM subscription.outbox_events WHERE event_type='subscription.user_erasure_completed'`); n != 2 {
		t.Fatalf("redelivery answers again: %d", n)
	}
}
