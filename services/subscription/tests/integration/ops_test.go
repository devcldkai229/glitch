package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/subscription/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/subscription/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/subscription/internal/application/override"
	"github.com/google/uuid"
	"sync/atomic"
)

// TestOpsOverride: needs an approval, grants without an invoice, ends by
// itself, and extends the same plan.
func TestOpsOverride(t *testing.T) {
	e := newEnv(t)
	store := postgres.NewStore(e.pool)
	h := opskittest.New(t, "subscription", "subscription", e.pool, func(mux *http.ServeMux, k *opskit.Kit) {
		httpapi.RegisterOps(mux, k, &override.Handler{Store: store})
	})
	var plan string
	if err := e.pool.QueryRow(context.Background(), `SELECT code FROM subscription.plans WHERE scope = 'USER' AND price_minor > 0 LIMIT 1`).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	user := uuid.Must(uuid.NewV7())
	path := "/ops/v1/subscribers/" + user.String() + "/override"
	body := map[string]any{"subscriber_type": "USER", "plan_code": plan, "days": 30}
	if c, b := h.Do("POST", path, "BILLING_OPS", body); c != 403 || b["error"] != "approval_required" {
		t.Fatalf("no approval: %d %v", c, b)
	}
	ok := opskittest.Header{Name: opsauth.HeaderApprovalID, Value: uuid.NewString()}
	if c, _ := h.Do("POST", path, "BILLING_OPS", body, ok); c != 409 {
		t.Fatalf("a refused approval: %d", c)
	}
	var claims atomic.Int32
	h.Approved = func(c opsauth.Claim) bool {
		claims.Add(1)
		return c.TargetRef == "subscriber:"+user.String() && c.Service == "subscription"
	}
	if c, b := h.Do("POST", path, "BILLING_OPS", body, ok); c != 200 || b["plan"] != plan {
		t.Fatalf("grant: %d %v", c, b)
	}
	again := opskittest.Header{Name: opsauth.HeaderApprovalID, Value: uuid.NewString()}
	if c, b := h.Do("POST", path, "BILLING_OPS", body, again); c != 200 {
		t.Fatalf("extend: %d %v", c, b)
	}
	var end time.Time
	var cancels bool
	var invoices int
	if err := e.pool.QueryRow(context.Background(), `SELECT current_period_end, cancel_at_period_end, (SELECT count(*) FROM subscription.invoices WHERE subscriber_id = $1)
		FROM subscription.subscriptions WHERE subscriber_id = $1`, user).Scan(&end, &cancels, &invoices); err != nil {
		t.Fatal(err)
	}
	if d := time.Until(end); !cancels || invoices != 0 || d < 59*24*time.Hour || d > 61*24*time.Hour {
		t.Fatalf("granted: end=%v cancels=%v invoices=%d", end, cancels, invoices)
	}
	if h.Audits("subscription.override.grant", "SUCCEEDED") != 2 || len(h.Completed) != 2 || !h.Completed[1] {
		t.Fatalf("audit and completion: %v", h.Completed)
	}
	for _, p := range []string{"/ops/v1/plans", "/ops/v1/invoices", "/ops/v1/billing/USER/" + user.String()} {
		if c, b := h.Do("GET", p, "SUPPORT", nil); c != 200 {
			t.Fatalf("%s: %d %v", p, c, b)
		}
	}
}
