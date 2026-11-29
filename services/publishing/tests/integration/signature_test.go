package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
)

// TestSignatureFeatures: relay links and their CHECKs, relay / author lists,
// Signal expiry with its outbox event, and collection caps under concurrency.
func TestSignatureFeatures(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	s := &postgres.Store{Pool: pool}
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	author, fan := id(), id()
	now := time.Now().UTC().Truncate(time.Microsecond)

	publish := func(n ports.NewGlint) glint.Glint {
		t.Helper()
		g, err := s.CreateGlint(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		if g, err = s.RequestPublish(ctx, g.ID, g.Version, n.Now); err != nil || g.State != glint.StatePublished {
			t.Fatalf("publish: %v", err)
		}
		return g
	}
	text := func(who uuid.UUID, at time.Time) ports.NewGlint {
		return ports.NewGlint{ID: id(), AuthorID: who, Origin: glint.OriginPersonal, Format: glint.FormatText, Caption: "x",
			Audience: glint.AudiencePublic, AllowComments: true, Now: at}
	}

	root := text(author, now)
	root.AllowRelay, root.AllowRemix = true, true
	parent := publish(root)
	if !parent.AllowRelay || !parent.AllowRemix || parent.ParentID != nil {
		t.Fatalf("flags: %+v", parent)
	}
	kind := glint.RelayKindRemix
	child := text(fan, now.Add(time.Second))
	child.ParentID, child.RootID, child.RelayKind, child.RelayDepth = &parent.ID, &parent.ID, &kind, 1
	c := publish(child)
	if c.ParentID == nil || *c.ParentID != parent.ID || c.RelayDepth != 1 || *c.RelayKind != kind {
		t.Fatalf("child link: %+v", c)
	}
	// CHECK: a link needs a kind and a depth in 1..5.
	bad := text(fan, now)
	bad.ParentID, bad.RootID = &parent.ID, &parent.ID
	if _, err := s.CreateGlint(ctx, bad); err == nil {
		t.Fatal("relay without kind must violate chk_glints_relay")
	}
	relays, err := s.ListRelays(ctx, parent.ID, ports.ListQuery{Limit: 10})
	if err != nil || len(relays) != 1 || relays[0] != c.ID {
		t.Fatalf("relays: %v %v", relays, err)
	}
	byAuthors, err := s.ListByAuthors(ctx, []uuid.UUID{author, fan}, ports.ListQuery{Limit: 10})
	if err != nil || len(byAuthors) != 2 || byAuthors[0] != c.ID {
		t.Fatalf("by authors newest first: %v %v", byAuthors, err)
	}

	// Signals: a due one expires, announces glint.updated, and leaves the relay list.
	sig := text(author, now.Add(-2*time.Hour))
	exp := now.Add(-time.Minute)
	sig.ExpiresAt = &exp
	sg := publish(sig)
	n, err := s.ExpireSignals(ctx, now, 100)
	if err != nil || n != 1 {
		t.Fatalf("expire: %d %v", n, err)
	}
	if g, _ := s.GetGlint(ctx, sg.ID); g.State != glint.StateExpired {
		t.Fatalf("state %s", g.State)
	}
	var events int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM publishing.outbox_events WHERE aggregate_id = $1 AND event_type = 'glint.updated'
		AND payload->>'state' = 'EXPIRED'`, sg.ID).Scan(&events)
	if events != 1 {
		t.Fatalf("expiry event: %d", events)
	}
	if n, _ := s.ExpireSignals(ctx, now, 100); n != 0 {
		t.Fatal("expiry runs once")
	}

	// Collections: create, invite cap, item cap under concurrency, duplicate, order.
	col := ports.Collection{ID: id(), OwnerID: author, Kind: "COLLAB", Title: "Robotics", Visibility: "PUBLIC", CreatedAt: now}
	if err := s.CreateCollection(ctx, col); err != nil {
		t.Fatal(err)
	}
	if err := s.Invite(ctx, col.ID, fan, author, now); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.SetContributor(ctx, col.ID, fan, []string{"INVITED"}, "ACTIVE", now); !ok {
		t.Fatal("accept")
	}
	for i := 0; i < ports.MaxCollectionPeople-1; i++ {
		if err := s.Invite(ctx, col.ID, id(), author, now); err != nil {
			t.Fatalf("invite %d: %v", i, err)
		}
	}
	if err := s.Invite(ctx, col.ID, id(), author, now); !errors.Is(err, ports.ErrLimit) {
		t.Fatalf("contributor cap: %v", err)
	}
	if err := s.AddItem(ctx, col.ID, ports.CollectionItem{GlintID: parent.ID, State: "APPROVED", AddedBy: author}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.AddItem(ctx, col.ID, ports.CollectionItem{GlintID: parent.ID, State: "APPROVED", AddedBy: author}, now); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("duplicate item: %v", err)
	}
	if err := s.AddItem(ctx, col.ID, ports.CollectionItem{GlintID: c.ID, State: "PENDING", AddedBy: fan}, now); err != nil {
		t.Fatal(err)
	}
	// Fill to the cap concurrently: exactly MaxCollectionItems rows survive.
	var extra []uuid.UUID
	for i := 0; i < ports.MaxCollectionItems+5; i++ {
		extra = append(extra, publish(text(author, now.Add(time.Duration(i+3)*time.Second))).ID)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	limited := 0
	for _, g := range extra {
		wg.Add(1)
		go func(g uuid.UUID) {
			defer wg.Done()
			if err := s.AddItem(ctx, col.ID, ports.CollectionItem{GlintID: g, State: "APPROVED", AddedBy: author}, now); errors.Is(err, ports.ErrLimit) {
				mu.Lock()
				limited++
				mu.Unlock()
			}
		}(g)
	}
	wg.Wait()
	items, err := s.Items(ctx, col.ID)
	if err != nil || len(items) != ports.MaxCollectionItems || limited != 7 {
		t.Fatalf("item cap: %d items, %d limited, %v", len(items), limited, err)
	}
	if items[0].GlintID != parent.ID || items[1].GlintID != c.ID {
		t.Fatal("items keep insertion order")
	}
	// A leaving contributor takes their items along.
	if ok, _ := s.SetContributor(ctx, col.ID, fan, []string{"ACTIVE"}, "LEFT", now); !ok {
		t.Fatal("leave")
	}
	if err := s.RemoveItemsBy(ctx, col.ID, fan); err != nil {
		t.Fatal(err)
	}
	items, _ = s.Items(ctx, col.ID)
	for _, it := range items {
		if it.AddedBy == fan {
			t.Fatal("contributor items must leave with them")
		}
	}
	m := "v1 shipped"
	if err := s.UpdateItem(ctx, col.ID, parent.ID, nil, &m, false, nil, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PatchCollection(ctx, col.ID, 99, nil, nil, nil, now); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}
	if err := s.DeleteCollection(ctx, col.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetCollection(ctx, col.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("deleted collection: %v", err)
	}
}
