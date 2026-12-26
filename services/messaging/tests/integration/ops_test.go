package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit"
	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/messaging/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

// TestOpsReports: the evidence outlives the message, opening it is audited,
// and a removal closes the reports.
func TestOpsReports(t *testing.T) {
	pool, _ := migrated(t)
	ctx := context.Background()
	repo, reports := postgres.NewMessageRepo(pool), postgres.NewReportRepo(pool)
	h := opskittest.New(t, "messaging", "messaging", pool, func(mux *http.ServeMux, k *opskit.Kit) { httpapi.RegisterOps(mux, k, repo, postgres.ResolveReportsTx) })
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	m, err := repo.Send(ctx, sendInput(community, channel, author, "bad words"))
	if err != nil {
		t.Fatal(err)
	}
	rep, created, err := reports.Create(ctx, ports.Report{ID: uuid.Must(uuid.NewV7()), CommunityID: community, ChannelID: channel, MessageID: m.ID,
		ReporterID: uuid.Must(uuid.NewV7()), Reason: "HARASSMENT", CreatedAt: time.Now().UTC()})
	if err != nil || !created {
		t.Fatalf("report: %v %v", created, err)
	}
	if c, b := h.Do("GET", "/ops/v1/reports", "SUPPORT", nil); c != 200 || len(b["items"].([]any)) != 1 {
		t.Fatalf("queue: %d %v", c, b)
	}
	if c, _ := h.Do("POST", "/ops/v1/messages/"+m.ID.String()+"/remove", "SUPPORT", map[string]any{}); c != 403 {
		t.Fatalf("support may not remove: %d", c)
	}
	if c, b := h.Do("POST", "/ops/v1/messages/"+m.ID.String()+"/remove", "TRUST_SAFETY", map[string]any{}); c != 200 {
		t.Fatalf("remove: %d %v", c, b)
	}
	c, b := h.Do("GET", "/ops/v1/reports/"+rep.ID.String(), "TRUST_SAFETY", nil)
	ev, _ := b["evidence"].(map[string]any)
	if c != 200 || ev["body_text"] != "bad words" || ev["message_status"] != "DELETED" || b["report"].(map[string]any)["state"] != "ACTIONED" {
		t.Fatalf("evidence must survive the removal: %d %v", c, b)
	}
	if h.Audits("messaging.report.read", "SUCCEEDED") != 1 {
		t.Fatal("reading evidence is audited")
	}
	if c, _ := h.Do("POST", "/ops/v1/reports/"+rep.ID.String()+"/resolve", "TRUST_SAFETY", map[string]any{"state": "DISMISSED"}); c != 409 {
		t.Fatalf("already closed: %d", c)
	}
}
