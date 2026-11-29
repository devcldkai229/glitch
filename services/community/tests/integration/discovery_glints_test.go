package integration_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/application/discovery"
	"github.com/google/uuid"
)

func glintEvent(t *testing.T, eventType string, payload map[string]any) []byte {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{
		"event_id": uuid.Must(uuid.NewV7()), "event_type": eventType, "occurred_at": time.Now().UTC(), "payload": payload,
	})
	return raw
}

// TestDiscoveryGlints drives the consumer against real SQL: only PUBLISHED,
// PUBLIC, discoverable Glints of no / a PUBLIC community become eligible; a
// removal is a tombstone a late older event cannot undo; engagement reorders.
func TestDiscoveryGlints(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateCommunity(t, dsn)
	db, err := postgres.Open(context.Background(), postgres.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	repo := postgres.NewDiscoveryRepo(db)
	c := &discovery.Consumer{Repo: repo, Guest: &discovery.GuestCatalog{Repo: postgres.NewCommunityRepo(db)}}
	ctx := context.Background()
	now := time.Now().UTC()
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }

	publish := func(g uuid.UUID, version int, at time.Time, extra map[string]any) {
		p := map[string]any{"glint_id": g, "audience": "PUBLIC", "discoverable": true, "state": "PUBLISHED",
			"published_at": at, "version": version}
		for k, v := range extra {
			p[k] = v
		}
		if err := c.HandleMessage(ctx, glintEvent(t, "glint.published", p)); err != nil {
			t.Fatal(err)
		}
	}
	older, newer := id(), id()
	publish(older, 1, now.Add(-20*time.Hour), nil)
	publish(newer, 1, now.Add(-1*time.Hour), nil)
	friendsOnly, hidden, privateCommunity := id(), id(), id()
	publish(friendsOnly, 1, now, map[string]any{"audience": "FRIENDS"})
	publish(hidden, 1, now, map[string]any{"discoverable": false})
	publish(privateCommunity, 1, now, map[string]any{"community_id": id()}) // unknown → not PUBLIC

	got, err := repo.TrendingGlints(ctx, 10, now)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []uuid.UUID{newer, older}) {
		t.Fatalf("eligible newest-first without engagement, got %v", got)
	}

	// Engagement lifts the older Glint above the newer one.
	if err := c.HandleMessage(ctx, glintEvent(t, "glint.engagement", map[string]any{
		"glint_id": older, "reactions": 400, "comments": 50, "observed_at": now,
	})); err != nil {
		t.Fatal(err)
	}
	// A stale engagement snapshot does not overwrite a newer one.
	_ = c.HandleMessage(ctx, glintEvent(t, "glint.engagement", map[string]any{
		"glint_id": older, "reactions": 0, "comments": 0, "observed_at": now.Add(-time.Minute),
	}))
	got, _ = repo.TrendingGlints(ctx, 10, now)
	if len(got) != 2 || got[0] != older {
		t.Fatalf("engagement must reorder, got %v", got)
	}

	// Removal at version 2 is a tombstone; a replayed version-1 publish cannot resurrect it.
	if err := c.HandleMessage(ctx, glintEvent(t, "glint.removed", map[string]any{"glint_id": older, "state": "REMOVED", "version": 2})); err != nil {
		t.Fatal(err)
	}
	publish(older, 1, now.Add(-20*time.Hour), nil)
	got, _ = repo.TrendingGlints(ctx, 10, now)
	if !slices.Equal(got, []uuid.UUID{newer}) {
		t.Fatalf("removed Glint must stay out, got %v", got)
	}
	// Narrowing the audience later (glint.updated) also drops it.
	if err := c.HandleMessage(ctx, glintEvent(t, "glint.updated", map[string]any{"glint_id": newer, "audience": "FOLLOWERS",
		"discoverable": true, "state": "PUBLISHED", "published_at": now.Add(-time.Hour), "version": 2})); err != nil {
		t.Fatal(err)
	}
	if got, _ = repo.TrendingGlints(ctx, 10, now); len(got) != 0 {
		t.Fatalf("narrowed audience must leave trending, got %v", got)
	}
	// Malformed events are acknowledged, never block the queue.
	if err := c.HandleMessage(ctx, []byte(`{"event_type":"glint.published"}`)); err != nil {
		t.Fatal(err)
	}
}
