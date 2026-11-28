package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
		c, err = tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("glitch"), tcpostgres.WithUsername("glitch"), tcpostgres.WithPassword("glitch"),
			testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second)))
	}()
	if err != nil {
		t.Skipf("postgres container unavailable: %v", err)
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
	if err != nil || n != 63 {
		t.Fatalf("first sync: %d %v", n, err)
	}
	// Idempotent: no new revisions without a change.
	if n, err := store.SyncCatalog(ctx, cat); err != nil || n != 0 {
		t.Fatalf("second sync: %d %v", n, err)
	}

	alice := uuid.New()
	svc := &app.Service{Store: store, Users: users{alice}}

	// Equip before owning: refused with the missing item.
	_, err = svc.SetLoadout(ctx, "i", "s", 0, []domain.Change{{Slot: "avatar.aura", Item: "golden-halo"}})
	var missing *app.MissingItemsError
	if !errors.As(err, &missing) || missing.Items[0] != "golden-halo" {
		t.Fatalf("equip unowned: %v", err)
	}
	// Apply a set the user does not fully own: nothing changes.
	if _, err := svc.Claim(ctx, "i", "s", []string{"golden-halo"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplySet(ctx, "i", "s", 0, "celestial-set"); !errors.As(err, &missing) || len(missing.Items) != 6 {
		t.Fatalf("partial set: %v", err)
	}
	l, _ := svc.Loadout(ctx, "i", "s")
	if len(l.Slots) != 0 {
		t.Fatalf("partial set must not equip anything, got %d slots", len(l.Slots))
	}

	// Claim the whole set (idempotent: the halo is not granted twice), then apply it.
	granted, err := svc.Claim(ctx, "i", "s", nil, "celestial-set")
	if err != nil || len(granted) != 6 {
		t.Fatalf("claim set: %v %v", granted, err)
	}
	l, err = svc.ApplySet(ctx, "i", "s", 0, "celestial-set")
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
	if _, err := svc.Claim(ctx, "i", "s", []string{"golden-halo", "firefly-waltz", "heart-orbit"}, ""); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, conflicts := 0, 0
	for _, item := range []string{"golden-halo", "firefly-waltz", "heart-orbit"} {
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
