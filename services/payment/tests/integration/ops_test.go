package integration_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/payment/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/payment/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/payment/internal/application/intents"
	"github.com/devcldkai229/glitch/services/payment/internal/domain/payment"
	"github.com/google/uuid"
)

// TestOpsRefunds: the operator is the token's subject, a T3 action needs an
// approval for exactly this request, a repeat is answered once, and the old
// routes are gone.
func TestOpsRefunds(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	svc, _, _, _ := service(pool)
	svc.Refunds = manualRefunder{}
	h := opskittest.New(t, "payment", "payment", pool, func(*http.ServeMux, *opskit.Kit) {})
	mux := httpapi.NewMux(httpapi.Deps{Service: svc, Store: &postgres.Store{Pool: pool}, DB: pool, InternalKey: "i", Ops: h.Kit})
	h.Handler = mux
	it, _, err := svc.Create(ctx, app.CreateInput{Owner: "commerce", OwnerRef: "o-1", Payer: uuid.Must(uuid.NewV7()), AmountMinor: 70_000, Method: payment.MethodCard, Card: good})
	if err != nil {
		t.Fatal(err)
	}
	path := "/ops/v1/intents/" + it.ID.String() + "/refunds"
	body := map[string]any{"reason": "OPERATOR"}
	if c, _ := h.Do("POST", path, "SUPPORT", body); c != 403 {
		t.Fatalf("support may not refund: %d", c)
	}
	if c, b := h.Do("POST", path, "BILLING_OPS", body); c != 403 || b["error"] != "approval_required" {
		t.Fatalf("no approval: %d %v", c, b)
	}
	want, _ := opsauth.ParamsHash(map[string]any{"intent_id": it.ID.String(), "reason": "OPERATOR"})
	h.Approved = func(c opsauth.Claim) bool { return c.ParamsHash == want && c.TargetRef == "intent:"+it.ID.String() }
	ap := func() opskittest.Header {
		return opskittest.Header{Name: opsauth.HeaderApprovalID, Value: uuid.NewString()}
	}
	if c, _ := h.Do("POST", path, "BILLING_OPS", map[string]any{"reason": "LATE_PAYMENT"}, ap()); c != 409 {
		t.Fatalf("other parameters than approved: %d", c)
	}
	if c, b := h.Do("POST", path, "BILLING_OPS", body, ap()); c != 200 {
		t.Fatalf("refund: %d %v", c, b)
	}
	if h.Audits("payment.refund.create", "SUCCEEDED") != 1 {
		t.Fatal("one audit row")
	}
	var refund uuid.UUID
	var by string
	if err := pool.QueryRow(ctx, `SELECT id, requested_by FROM payment.refunds WHERE intent_id = $1`, it.ID).Scan(&refund, &by); err != nil {
		t.Fatal(err)
	}
	if by != "operator:"+h.Staff.String() {
		t.Fatalf("operator: %s", by)
	}
	// A FAILED (manual) refund: retry, then settle by hand.
	retry := "/ops/v1/refunds/" + refund.String() + "/retry"
	key := opskittest.Header{Name: opsauth.HeaderIdempotency, Value: "retry-key-0001"}
	if c, b := h.Do("POST", retry, "BILLING_OPS", map[string]any{}, key); c != 200 {
		t.Fatalf("retry: %d %v", c, b)
	}
	if c, b := h.Do("POST", retry, "BILLING_OPS", map[string]any{}, key); c != 200 || b["replayed"] != true {
		t.Fatalf("replay: %d %v", c, b)
	}
	if c, _ := h.Do("POST", retry, "BILLING_OPS", map[string]any{}); c != 409 {
		t.Fatalf("not FAILED any more: %d", c)
	}
	h.Approved = func(opsauth.Claim) bool { return true }
	if c, b := h.Do("POST", "/ops/v1/refunds/"+refund.String()+"/manual-settle", "BILLING_OPS", map[string]any{"bank_reference": "VCB-0001234"}, ap()); c != 200 || b["state"] != payment.StateRefunded {
		t.Fatalf("settle: %d %v", c, b)
	}
	var last4 string
	if err := pool.QueryRow(ctx, `SELECT details ->> 'bank_reference_last4' FROM payment.ops_audit WHERE action = 'payment.refund.manual_settle' AND outcome = 'SUCCEEDED'`).Scan(&last4); err != nil || last4 != "1234" {
		t.Fatalf("audit keeps the last 4 only: %q %v", last4, err)
	}
	h.Inactive = true
	if c, _ := h.Do("POST", retry, "BILLING_OPS", map[string]any{}); c != 401 {
		t.Fatalf("a revoked session: %d", c)
	}
	h.Inactive = false
	for _, p := range []string{"/ops/v1/intents", "/ops/v1/intents/" + it.ID.String(), "/ops/v1/refunds", "/ops/v1/dead-letters"} {
		if c, b := h.Do("GET", p, "BILLING_OPS", nil); c != 200 {
			t.Fatalf("%s: %d %v", p, c, b)
		}
	}
	if c, b := h.Do("POST", "/ops/v1/dead-letters/replay", "PLATFORM_OPS", map[string]any{"event_ids": []string{uuid.NewString()}}); c != 200 || b["replayed"] != float64(0) {
		t.Fatalf("replay dead letters: %d %v", c, b)
	}
	for _, p := range []string{"/internal/v1/refunds/" + refund.String() + "/retry", "/internal/v1/refunds/" + refund.String() + "/manual-settle"} {
		if c, _ := h.Do("POST", p, "", map[string]any{"operator_id": "forged"}, opskittest.Header{Name: "X-Glitch-Internal-Key", Value: "i"}); c != 410 {
			t.Fatalf("%s: %d", p, c)
		}
	}
}
