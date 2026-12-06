package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/testenv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/adapters/outbound/postgres"
	app "github.com/devcldkai229/glitch/services/cosmetics/internal/application/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/catalog"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/devcldkai229/glitch/services/cosmetics/migrations"
)

func migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	var c *tcpostgres.PostgresContainer
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("docker panic: %v", r)
			}
		}()
		c, err = tcpostgres.Run(ctx, "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b",
			tcpostgres.WithDatabase("glitch"), tcpostgres.WithUsername("glitch"), tcpostgres.WithPassword("glitch"),
			testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second)))
	}()
	if err != nil {
		testenv.Unavailable(t, "postgres container", err)
	}
	t.Cleanup(func() { _ = c.Terminate(ctx) })
	dsn, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS cosmetics`); err != nil {
		t.Fatal(err)
	}
	_ = goose.SetDialect("postgres")
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("cosmetics.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type users struct{ id uuid.UUID }

func (u users) Resolve(context.Context, string, string) (uuid.UUID, error) { return u.id, nil }

func TestCatalogLoadoutAndSets(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	n, err := store.SyncCatalog(ctx, cat)
	if err != nil || n != 84+8 { // 84 catalog items + 8 Live gift effects
		t.Fatalf("first sync: %d %v", n, err)
	}
	// Idempotent: no new revisions without a change.
	if n, err := store.SyncCatalog(ctx, cat); err != nil || n != 0 {
		t.Fatalf("second sync: %d %v", n, err)
	}

	alice := uuid.New()
	svc := &app.Service{Store: store, Users: users{alice}}

	// Equip before owning: refused with the missing item.
	_, err = svc.SetLoadout(ctx, "i", "s", 0, []domain.Change{{Slot: "avatar.aura", Item: "starlit-glint"}})
	var missing *app.MissingItemsError
	if !errors.As(err, &missing) || missing.Items[0] != "starlit-glint" {
		t.Fatalf("equip unowned: %v", err)
	}
	// Apply a set the user does not fully own: nothing changes.
	if _, err := svc.Claim(ctx, "i", "s", []string{"starlit-glint"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplySet(ctx, "i", "s", 0, "celestial-choir-set"); !errors.As(err, &missing) || len(missing.Items) != 6 {
		t.Fatalf("partial set: %v", err)
	}
	l, _ := svc.Loadout(ctx, "i", "s")
	if len(l.Slots) != 0 {
		t.Fatalf("partial set must not equip anything, got %d slots", len(l.Slots))
	}

	// Claim the whole set (idempotent: the halo is not granted twice), then apply it.
	granted, err := svc.Claim(ctx, "i", "s", nil, "celestial-choir-set")
	if err != nil || len(granted) != 6 {
		t.Fatalf("claim set: %v %v", granted, err)
	}
	l, err = svc.ApplySet(ctx, "i", "s", 0, "celestial-choir-set")
	if err != nil || len(l.Slots) != 7 || l.Version != 1 {
		t.Fatalf("apply set: %+v %v", l, err)
	}
	// Stale version is a conflict.
	if _, err := svc.SetLoadout(ctx, "i", "s", 0, []domain.Change{{Slot: "avatar.aura"}}); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}
	// Clear one slot.
	l, err = svc.SetLoadout(ctx, "i", "s", 1, []domain.Change{{Slot: "avatar.aura"}})
	if err != nil || len(l.Slots) != 6 || l.Version != 2 {
		t.Fatalf("clear slot: %+v %v", l, err)
	}

	// Public projection for several users; users without a loadout are absent.
	bob := uuid.New()
	ls, err := svc.Loadouts(ctx, "i", "s", []uuid.UUID{alice, bob})
	if err != nil || len(ls) != 1 || ls[0].UserID != alice || len(ls[0].Slots[0].Render) == 0 {
		t.Fatalf("batch: %+v %v", ls, err)
	}

	// A new render spec becomes revision 2; the equipped slot keeps revision 1.
	cat.Collections[4].Items[0].Render.Scale = 1.5
	if n, err := store.SyncCatalog(ctx, cat); err != nil || n != 1 {
		t.Fatalf("revision sync: %d %v", n, err)
	}
	l, _ = svc.Loadout(ctx, "i", "s")
	for _, e := range l.Slots {
		if e.Slot == "avatar.frame" && e.Revision != 1 {
			t.Fatalf("equipped revision moved to %d", e.Revision)
		}
	}
}

func TestConcurrentEditsOneWins(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	cat, _ := catalog.Load()
	if _, err := store.SyncCatalog(ctx, cat); err != nil {
		t.Fatal(err)
	}
	uid := uuid.New()
	svc := &app.Service{Store: store, Users: users{uid}}
	if _, err := svc.Claim(ctx, "i", "s", []string{"starlit-glint", "firefly-dance", "lovestruck"}, ""); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, conflicts := 0, 0
	for _, item := range []string{"starlit-glint", "firefly-dance", "lovestruck"} {
		wg.Add(1)
		go func(item string) {
			defer wg.Done()
			_, err := svc.SetLoadout(ctx, "i", "s", 0, []domain.Change{{Slot: "avatar.aura", Item: item}})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, app.ErrConflict):
				conflicts++
			default:
				t.Errorf("unexpected: %v", err)
			}
		}(item)
	}
	wg.Wait()
	if ok != 1 || conflicts != 2 {
		t.Fatalf("ok=%d conflicts=%d", ok, conflicts)
	}
}

// TestGiftEffects (GL-ADR-042): gift effects sync as GIFT_EFFECT items with
// no slot, stay out of the shop and launch claims, and a pinned revision
// keeps reading the same render spec after a new revision is published.
func TestGiftEffects(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SyncCatalog(ctx, cat); err != nil {
		t.Fatal(err)
	}
	gs, err := store.GiftEffects(ctx)
	if err != nil || len(gs) != len(cat.GiftEffects) || gs[0].Slug != cat.GiftEffects[0].Slug || gs[0].Revision != 1 {
		t.Fatalf("gift effects: %d %v", len(gs), err)
	}
	var slots int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM cosmetics.item_slots s JOIN cosmetics.items i ON i.id = s.item_id
		WHERE i.kind = 'GIFT_EFFECT'`).Scan(&slots)
	if slots != 0 {
		t.Fatal("gift effects are never equipable")
	}
	view, err := store.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range view.Items {
		if it.Kind == "GIFT_EFFECT" {
			t.Fatal("gift effects stay out of the shop catalog")
		}
	}
	got, err := store.GrantLaunchGifts(ctx, uuid.New(), []string{gs[0].Slug})
	if !errors.Is(err, ports.ErrNotFound) || len(got) != 0 {
		t.Fatalf("gift effects cannot be claimed: %v %v", got, err)
	}

	// New render spec → revision 2; the pinned revision 1 still reads.
	first := string(gs[0].Render)
	cat.GiftEffects[0].Render.Scale = 1.25
	if n, err := store.SyncCatalog(ctx, cat); err != nil || n != 1 {
		t.Fatalf("revision sync: %d %v", n, err)
	}
	gs2, _ := store.GiftEffects(ctx)
	if gs2[0].Revision != 2 {
		t.Fatalf("current revision: %d", gs2[0].Revision)
	}
	pinned, err := store.GiftEffectRevisions(ctx, []ports.GiftEffectRef{{ItemID: gs[0].ItemID, Revision: 1},
		{ItemID: gs[0].ItemID, Revision: 2}, {ItemID: uuid.New(), Revision: 1}})
	if err != nil || len(pinned) != 2 {
		t.Fatalf("pinned reads: %d %v", len(pinned), err)
	}
	for _, p := range pinned {
		if p.Revision == 1 && string(p.Render) != first {
			t.Fatal("a pinned revision never changes")
		}
	}
	// Revoked: never drawn again.
	if _, err := pool.Exec(ctx, `UPDATE cosmetics.items SET status = 'REVOKED' WHERE id = $1`, gs[0].ItemID); err != nil {
		t.Fatal(err)
	}
	if p, _ := store.GiftEffectRevisions(ctx, []ports.GiftEffectRef{{ItemID: gs[0].ItemID, Revision: 1}}); len(p) != 0 {
		t.Fatal("a revoked gift effect is not drawn")
	}
}

// TestSyncRetiresDroppedPacks: a pack removed from catalog.json leaves the
// shop (collection, items and set RETIRED) while owners keep wearing it;
// listing it again publishes it again. Designer packs are untouched.
func TestSyncRetiresDroppedPacks(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	store := &postgres.Store{Pool: pool}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SyncCatalog(ctx, cat); err != nil {
		t.Fatal(err)
	}
	dropped := cat.Collections[0]
	short := cat
	short.Collections = cat.Collections[1:]
	short.Sets = cat.Sets[1:]
	if _, err := store.SyncCatalog(ctx, short); err != nil {
		t.Fatal(err)
	}
	status := func(sql, slug string) string {
		var s string
		if err := pool.QueryRow(ctx, sql, slug).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := status(`SELECT status FROM cosmetics.collections WHERE slug = $1`, dropped.Slug); s != "RETIRED" {
		t.Fatalf("collection: %s", s)
	}
	if s := status(`SELECT status FROM cosmetics.items WHERE slug = $1`, dropped.Items[0].Slug); s != "RETIRED" {
		t.Fatalf("item: %s", s)
	}
	if s := status(`SELECT status FROM cosmetics.decorated_sets WHERE slug = $1`, cat.Sets[0].Slug); s != "RETIRED" {
		t.Fatalf("set: %s", s)
	}
	view, err := store.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range view.Sets {
		if s.Slug == cat.Sets[0].Slug {
			t.Fatal("a retired pack is still sold")
		}
	}
	// Gift effects stay published.
	if s := status(`SELECT status FROM cosmetics.items WHERE slug = $1`, cat.GiftEffects[0].Slug); s != "PUBLISHED" {
		t.Fatalf("gift effect: %s", s)
	}
	// Listed again: published again.
	if _, err := store.SyncCatalog(ctx, cat); err != nil {
		t.Fatal(err)
	}
	if s := status(`SELECT status FROM cosmetics.decorated_sets WHERE slug = $1`, cat.Sets[0].Slug); s != "PUBLISHED" {
		t.Fatalf("set again: %s", s)
	}
}
