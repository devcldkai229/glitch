package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/publishing/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
)

func TestOpsTakedown(t *testing.T) {
	pool := migrated(t)
	store := &postgres.Store{Pool: pool}
	h := opskittest.New(t, "publishing", "publishing", pool, func(mux *http.ServeMux, k *opskit.Kit) { httpapi.RegisterOps(mux, k, store) })
	g, err := store.CreateGlint(context.Background(), ports.NewGlint{ID: uuid.Must(uuid.NewV7()), AuthorID: uuid.Must(uuid.NewV7()), Origin: glint.OriginPersonal,
		Format: glint.FormatText, Caption: "x", Audience: glint.AudiencePublic, Now: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if c, b := h.Do("GET", "/ops/v1/glints?state=DRAFT", "TRUST_SAFETY", nil); c != 200 || len(b["items"].([]any)) != 1 {
		t.Fatalf("list: %d %v", c, b)
	}
	path := "/ops/v1/glints/" + g.ID.String() + "/takedown"
	if c, _ := h.Do("POST", path, "AI_OPS", map[string]any{}); c != 403 {
		t.Fatalf("other role: %d", c)
	}
	if c, b := h.Do("POST", path, "TRUST_SAFETY", map[string]any{}); c != 200 || b["state"] != "REMOVED" {
		t.Fatalf("takedown: %d %v", c, b)
	}
	if c, _ := h.Do("POST", path, "TRUST_SAFETY", map[string]any{}); c != 404 {
		t.Fatalf("twice: %d", c)
	}
	if h.Audits("publishing.glint.takedown", "SUCCEEDED") != 1 {
		t.Fatal("one audit row")
	}
}
