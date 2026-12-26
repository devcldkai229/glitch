package integration_test

import (
	"net/http"
	"testing"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/broadcast/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/broadcast/internal/application/live"
	"github.com/google/uuid"
)

// TestOpsRoutes: the operator reads run on the real schema, roles decide,
// and a missing broadcast is 404 with a FAILED audit row.
func TestOpsRoutes(t *testing.T) {
	pool := migrated(t)
	svc := &app.Service{Store: &postgres.Store{Pool: pool}}
	h := opskittest.New(t, "broadcast", "broadcast", pool, func(mux *http.ServeMux, k *opskit.Kit) {
		k.QueueSQL = opskit.OutboxQueue("broadcast")
		httpapi.RegisterOps(mux, k, svc)
	})
	if c, b := h.Do("GET", "/ops/v1/broadcasts", "TRUST_SAFETY", nil); c != 200 {
		t.Fatalf("list: %d %v", c, b)
	}
	if c, _ := h.Do("GET", "/ops/v1/broadcasts", "BILLING_OPS", nil); c != 403 {
		t.Fatalf("other role: %d", c)
	}
	if c, _ := h.Do("GET", "/ops/v1/broadcasts", "", nil); c != 401 {
		t.Fatalf("no token: %d", c)
	}
	if c, b := h.Do("POST", "/ops/v1/broadcasts/"+uuid.NewString()+"/terminate", "TRUST_SAFETY", map[string]any{}); c != 404 {
		t.Fatalf("terminate missing: %d %v", c, b)
	}
	if h.Audits("broadcast.live.terminate", "FAILED") != 1 {
		t.Fatal("a failed action must be audited")
	}
	if c, b := h.Do("GET", "/ops/v1/queue", "PLATFORM_OPS", nil); c != 404 && c != 200 {
		t.Fatalf("queue: %d %v", c, b)
	}
}
