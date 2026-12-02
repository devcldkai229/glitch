package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cachedrepo"
	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/accountdeletion"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/cachex"
	"github.com/devcldkai229/glitch/services/identity/internal/ports"
)

// A deletion request flips the profile to DELETION_PENDING outside the
// Profiles decorator; the Deletions decorator must evict so by-oidc callers
// stop seeing ACTIVE at once.
func TestCachedDeletionEvictsProfile(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, pg := migrateAndRepo(t, dsn)
	ctx := context.Background()
	db, err := pgadapter.Open(ctx, pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	cache, err := cachex.Open(ctx, cachex.Config{Addrs: []string{startRedis8(t)}, Prefix: "identity:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close() })
	profiles := &cachedrepo.Profiles{ProfileRepository: pg, Cache: cache}
	deletions := &cachedrepo.Deletions{DeletionRequestRepository: pgadapter.NewDeletionRepo(db), Profiles: profiles}

	now := time.Now().UTC().Truncate(time.Microsecond)
	iss := "https://cognito-idp.example.com/pool"
	p := userprofile.Profile{ID: uuid.Must(uuid.NewV7()), OIDCIssuer: iss, OIDCSubject: "sub-del", Handle: "leaver", HandleNormalized: "leaver",
		DisplayName: "leaver", AvatarKind: userprofile.AvatarKindNone, Status: userprofile.UserStatusActive,
		ProfileVisibility: userprofile.VisibilityPublic, CreatedAt: now, UpdatedAt: now, Version: 1}
	if err := profiles.Create(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got, err := profiles.FindByOIDCProjected(ctx, iss, "sub-del"); err != nil || got.Status != userprofile.UserStatusActive {
		t.Fatalf("warm: %+v %v", got, err)
	}

	scheduled := now.Add(14 * 24 * time.Hour)
	reqID := uuid.Must(uuid.NewV7())
	req := accountdeletion.Request{ID: reqID, UserID: p.ID, RequestedAt: now, ScheduledFor: &scheduled,
		State: accountdeletion.StateScheduled, IdempotencyKey: uuid.Must(uuid.NewV7()), CreatedAt: now, UpdatedAt: now, Version: 1}
	ev := &ports.DeletionRequestedPayload{UserID: p.ID, RequestID: reqID, ScheduledFor: scheduled, OccurredAt: now}
	if _, created, err := deletions.CreateOrGet(ctx, req, ev); err != nil || !created {
		t.Fatalf("create deletion: created=%v err=%v", created, err)
	}

	got, err := profiles.FindByOIDCProjected(ctx, iss, "sub-del")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != userprofile.UserStatusDeletionPending {
		t.Fatalf("by-oidc must see DELETION_PENDING right after the request, got %s", got.Status)
	}
}
