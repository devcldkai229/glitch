package integration_test

import (
	"net/http"
	"testing"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/media/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/media/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/media/internal/application/voice"
	"github.com/google/uuid"
)

func TestOpsRoutes(t *testing.T) {
	pool := migrated(t)
	svc := &voice.Service{Store: &postgres.Store{Pool: pool}}
	h := opskittest.New(t, "media", "media", pool, func(mux *http.ServeMux, k *opskit.Kit) { httpapi.RegisterOps(mux, k, svc) })
	if c, b := h.Do("GET", "/ops/v1/voice-sessions", "TRUST_SAFETY", nil); c != 200 {
		t.Fatalf("list: %d %v", c, b)
	}
	if c, _ := h.Do("GET", "/ops/v1/voice-sessions/"+uuid.NewString(), "TRUST_SAFETY", nil); c != 404 {
		t.Fatalf("missing: %d", c)
	}
	if c, _ := h.Do("POST", "/ops/v1/voice-channels/"+uuid.NewString()+"/disconnect", "TRUST_SAFETY", map[string]any{}); c != 404 {
		t.Fatalf("no room: %d", c)
	}
	if c, _ := h.Do("POST", "/ops/v1/voice-channels/"+uuid.NewString()+"/disconnect", "SUPPORT", map[string]any{}); c != 403 {
		t.Fatalf("support may not: %d", c)
	}
}
