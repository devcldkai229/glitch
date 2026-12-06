package integration_test

import (
	"context"
	"errors"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/testenv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/cachedrepo"
	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/cachex"
)

func startRedis8(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	var c testcontainers.Container
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("docker panic: %v", r)
			}
		}()
		c, err = testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
			ContainerRequest: testcontainers.ContainerRequest{
				Image: "redis:8.0.3-alpine", ExposedPorts: []string{"6379/tcp"},
				WaitingFor: wait.ForLog("Ready to accept connections"),
			},
			Started: true,
		})
	}()
	if err != nil {
		testenv.Unavailable(t, "redis container", err)
	}
	t.Cleanup(func() { _ = c.Terminate(ctx) })
	host, _ := c.Host(ctx)
	port, _ := c.MappedPort(ctx, "6379")
	return fmt.Sprintf("%s:%s", host, port.Port())
}

func TestCachedProfilesEvictOnWriteAndBatch(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	sqlDB, pg := migrateAndRepo(t, dsn)
	ctx := context.Background()
	cache, err := cachex.Open(ctx, cachex.Config{Addrs: []string{startRedis8(t)}, Prefix: "identity:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close() })
	repo := &cachedrepo.Profiles{ProfileRepository: pg, Cache: cache}

	now := time.Now().UTC().Truncate(time.Microsecond)
	iss := "https://auth.glitch.test"
	mk := func(sub, handle string) userprofile.Profile {
		return userprofile.Profile{ID: uuid.Must(uuid.NewV7()), OIDCIssuer: iss, OIDCSubject: sub, Handle: handle, HandleNormalized: handle,
			DisplayName: handle, AvatarKind: userprofile.AvatarKindNone, Status: userprofile.UserStatusActive,
			ProfileVisibility: userprofile.VisibilityPublic, CreatedAt: now, UpdatedAt: now, Version: 1}
	}
	// A by-oidc lookup before sign-up is negatively cached; Create evicts it.
	if _, err := repo.FindByOIDCProjected(ctx, iss, "sub-a"); !errors.Is(err, pgadapter.ErrNotFound) {
		t.Fatal(err)
	}
	a := mk("sub-a", "alice")
	if err := repo.Create(ctx, a); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.FindByOIDCProjected(ctx, iss, "sub-a"); err != nil || got.ID != a.ID {
		t.Fatalf("after create: %v %v", got.ID, err)
	}
	// A direct DB change is invisible (served from cache) until a repo write evicts.
	if _, err := sqlDB.Exec(`UPDATE identity.user_profiles SET display_name = 'Sneaky' WHERE id = $1`, a.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.FindByOIDCProjected(ctx, iss, "sub-a"); got.DisplayName != "alice" {
		t.Fatalf("cached read expected, got %q", got.DisplayName)
	}
	full, err := pg.FindByID(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	full.DisplayName, full.Handle, full.HandleNormalized = "Alice B", "aliceb", "aliceb"
	if ok, err := repo.UpdateIfVersion(ctx, full, full.Version); err != nil || !ok {
		t.Fatalf("update: %v %v", ok, err)
	}
	if got, _ := repo.FindByOIDCProjected(ctx, iss, "sub-a"); got.DisplayName != "Alice B" {
		t.Fatalf("write must evict: %q", got.DisplayName)
	}
	if got, err := repo.FindByHandleNormalized(ctx, "aliceb"); err != nil || got.ID != a.ID {
		t.Fatalf("new handle: %v", err)
	}
	if _, err := repo.FindByHandleNormalized(ctx, "alice"); !errors.Is(err, pgadapter.ErrNotFound) {
		t.Fatalf("old handle must be gone: %v", err)
	}

	// resolve-batch: cached ids come from one pipeline, only misses hit the DB.
	b := mk("sub-b", "bob")
	if err := repo.Create(ctx, b); err != nil {
		t.Fatal(err)
	}
	ghost := uuid.Must(uuid.NewV7())
	rows, err := repo.FindByIDsInternal(ctx, []uuid.UUID{a.ID, b.ID, ghost})
	if err != nil || len(rows) != 2 {
		t.Fatalf("batch: %d %v", len(rows), err)
	}
	loads := cache.Snapshot()["loads"]
	rows, _ = repo.FindByIDsInternal(ctx, []uuid.UUID{a.ID, b.ID, ghost})
	if len(rows) != 2 || cache.Snapshot()["loads"] != loads {
		t.Fatalf("second batch must be fully cached (rows %d, loads %d→%d)", len(rows), loads, cache.Snapshot()["loads"])
	}

	// Bloom: built from the DB, unknown handles never reach PostgreSQL.
	if _, err := cache.BloomRebuild(ctx, cachedrepo.BloomHandles, 1000, func(yield func(string) error) error {
		return pg.EachHandle(ctx, yield)
	}); err != nil {
		t.Fatal(err)
	}
	loads = cache.Snapshot()["loads"]
	for i := 0; i < 50; i++ {
		_, _ = repo.FindByHandleNormalized(ctx, fmt.Sprintf("nobody%d", i))
	}
	if extra := cache.Snapshot()["loads"] - loads; extra > 3 {
		t.Fatalf("bloom let %d unknown handles through", extra)
	}
	if _, err := repo.FindByHandleNormalized(ctx, "bob"); err != nil {
		t.Fatalf("known handle: %v", err)
	}
}
