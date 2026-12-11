package integration_test

import (
	"net/http"
	"testing"

	"github.com/devcldkai229/glitch/libs/go/platform/opsauth"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/commerce/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/commerce/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/commerce/internal/application/flares"
	"github.com/google/uuid"
)

func TestOpsRoutes(t *testing.T) {
	pool := migrated(t)
	svc := &app.Service{Store: &postgres.Store{Pool: pool}}
	h := opskittest.New(t, "commerce", "commerce", pool, nil)
	mux := http.NewServeMux()
	httpapi.RegisterOps(mux, h.Kit, svc)
	h.Handler = mux
	for _, p := range []string{"/ops/v1/reconciliation", "/ops/v1/dead-letters"} {
		if c, b := h.Do("GET", p, "COMMERCE_OPS", nil); c != 200 {
			t.Fatalf("%s: %d %v", p, c, b)
		}
	}
	if c, _ := h.Do("GET", "/ops/v1/wallets/"+uuid.NewString(), "COMMERCE_OPS", nil); c != 404 {
		t.Fatalf("no wallet: %d", c)
	}
	path := "/ops/v1/gift-sends/" + uuid.NewString() + "/refund"
	if c, b := h.Do("POST", path, "COMMERCE_OPS", map[string]any{}); c != 403 || b["error"] != "approval_required" {
		t.Fatalf("no approval: %d %v", c, b)
	}
	h.Approved = func(opsauth.Claim) bool { return true }
	if c, b := h.Do("POST", path, "COMMERCE_OPS", map[string]any{}, opskittest.Header{Name: opsauth.HeaderApprovalID, Value: uuid.NewString()}); c != 404 {
		t.Fatalf("missing send: %d %v", c, b)
	}
	if len(h.Completed) != 1 || h.Completed[0] {
		t.Fatalf("a failed run gives the approval back as not executed: %v", h.Completed)
	}
}
