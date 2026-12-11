package integration_test

import (
	"net/http"
	"testing"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/inbound/http"
	"github.com/google/uuid"
)

func TestOpsDesignersAndItems(t *testing.T) {
	pool := migrated(t)
	h := opskittest.New(t, "cosmetics", "cosmetics", pool, func(mux *http.ServeMux, k *opskit.Kit) { httpapi.RegisterOps(mux, k, nil) })
	if c, b := h.Do("GET", "/ops/v1/items", "COMMERCE_OPS", nil); c != 200 {
		t.Fatalf("items: %d %v", c, b)
	}
	u := uuid.NewString()
	for _, step := range []struct {
		action string
		want   int
	}{{"revoke", 404}, {"grant", 200}, {"grant", 200}, {"revoke", 200}, {"grant", 200}} {
		if c, b := h.Do("POST", "/ops/v1/designers/"+u+"/"+step.action, "COMMERCE_OPS", map[string]any{}); c != step.want {
			t.Fatalf("%s: %d %v", step.action, c, b)
		}
	}
	if c, b := h.Do("GET", "/ops/v1/designers", "COMMERCE_OPS", nil); c != 200 || len(b["items"].([]any)) != 1 {
		t.Fatalf("designers: %d %v", c, b)
	}
	if c, _ := h.Do("POST", "/ops/v1/items/"+uuid.NewString()+"/retire", "COMMERCE_OPS", map[string]any{}); c != 409 {
		t.Fatalf("retire missing: %d", c)
	}
}
