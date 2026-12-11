package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/opskit/opskittest"
	httpapi "github.com/devcldkai229/glitch/services/community/internal/adapters/inbound/http"
	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// TestOpsCommunityHolds: a takedown archives the community and its owner
// cannot undo it; delisting and the AI switch hold the same way.
func TestOpsCommunityHolds(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	ctx := context.Background()
	db, err := postgres.Open(ctx, postgres.OpenConfig{DatabaseURL: dsn, MaxConns: 8})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	repo := postgres.NewCommunityRepo(db)
	h := opskittest.New(t, "community", "community", db.Pool, httpapi.RegisterOps)
	id, owner := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	n := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	if _, err := repo.CreateCommunity(ctx, ports.CreateCommunityInput{ID: id, OwnerUserID: owner, Slug: "alpha-lab", SlugNormalized: "alpha-lab",
		Name: "Alpha Lab", Visibility: "PUBLIC", JoinPolicy: "OPEN", EveryoneAllow: role.EveryoneDefaultAllow, RoleID: n(), MembershipID: n(),
		CategoryID: n(), GeneralID: n(), AnnouncementsID: n(), AuditID: n(), OutboxCommunity: n(), OutboxGeneral: n(), OutboxAnnounce: n(),
		Now: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	do := func(action, who string, want int) map[string]any {
		t.Helper()
		c, b := h.Do("POST", "/ops/v1/communities/"+id.String()+"/"+action, who, map[string]any{})
		if c != want {
			t.Fatalf("%s as %s: %d %v", action, who, c, b)
		}
		return b
	}
	do("takedown", "SUPPORT", 403)
	if b := do("takedown", "TRUST_SAFETY", 200); b["state"] != "ARCHIVED" || b["ops_hold_at"] == nil {
		t.Fatalf("takedown: %v", b)
	}
	do("takedown", "TRUST_SAFETY", 409)
	hd, err := repo.GetHeaderByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.TransitionLifecycle(ctx, ports.LifecycleInput{ID: id, ExpectedVersion: hd.Version, Action: ports.LifecycleRestore,
		ActorUserID: owner, AuditID: n(), OutboxID: n(), Now: time.Now().UTC()}); !errors.Is(err, postgres.ErrInvalidState) {
		t.Fatalf("the owner must not restore a held community: %v", err)
	}
	if b := do("restore", "TRUST_SAFETY", 200); b["state"] != "ACTIVE" || b["ops_hold_at"] != nil {
		t.Fatalf("restore: %v", b)
	}
	if b := do("delist", "TRUST_SAFETY", 200); b["visibility"] != "UNLISTED" {
		t.Fatalf("delist: %v", b)
	}
	hd, _ = repo.GetHeaderByID(ctx, id)
	public := "PUBLIC"
	if _, err := repo.PatchCommunity(ctx, ports.PatchCommunityInput{ID: id, ExpectedVersion: hd.Version, Visibility: &public, ActorUserID: owner,
		AuditID: n(), OutboxID: n(), AIOutboxID: n(), Now: time.Now().UTC()}); !errors.Is(err, postgres.ErrInvalidState) {
		t.Fatalf("the owner must not relist: %v", err)
	}
	do("relist", "TRUST_SAFETY", 200)
	do("ai-disable", "AI_OPS", 200)
	do("ai-disable", "AI_OPS", 409)
	do("ai-enable", "AI_OPS", 200)
	if c, b := h.Do("GET", "/ops/v1/communities?q=alpha", "TRUST_SAFETY", nil); c != 200 || len(b["items"].([]any)) != 1 {
		t.Fatalf("search: %d %v", c, b)
	}
	if c, b := h.Do("GET", "/ops/v1/communities/"+id.String(), "TRUST_SAFETY", nil); c != 200 || len(b["channels"].([]any)) == 0 {
		t.Fatalf("detail: %d %v", c, b)
	}
	if c, b := h.Do("GET", "/ops/v1/communities/"+id.String()+"/members", "TRUST_SAFETY", nil); c != 200 || len(b["items"].([]any)) != 1 {
		t.Fatalf("members: %d %v", c, b)
	}
	if c, b := h.Do("GET", "/ops/v1/audit", "SECURITY_AUDITOR", nil); c != 200 || len(b["items"].([]any)) < 8 {
		t.Fatalf("audit: %d %v", c, b)
	}
}
