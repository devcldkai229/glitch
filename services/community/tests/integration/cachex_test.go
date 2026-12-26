package integration_test

import (
	"context"
	"errors"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/testenv"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/devcldkai229/glitch/services/community/internal/platform/cachex"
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
				Image:        "redis:8.0.3-alpine",
				ExposedPorts: []string{"6379/tcp"},
				WaitingFor:   wait.ForLog("Ready to accept connections"),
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

func newTestCache(t *testing.T, addrs []string) *cachex.Cache {
	t.Helper()
	c, err := cachex.Open(context.Background(), cachex.Config{Addrs: addrs, HostRemap: true, Prefix: fmt.Sprintf("t%d:", time.Now().UnixNano())})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestCachexStampedeNegativeBloomFallback(t *testing.T) {
	c := newTestCache(t, []string{startRedis8(t)})
	ctx := context.Background()

	// Stampede: 100 concurrent misses on one key → exactly one DB load.
	var loads atomic.Int32
	load := func(context.Context) (string, error) {
		loads.Add(1)
		time.Sleep(50 * time.Millisecond)
		return "v1", nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, err := cachex.Get(ctx, c, "hot", cachex.Options{TTL: time.Minute}, load); err != nil || v != "v1" {
				t.Errorf("get: %v %v", v, err)
			}
		}()
	}
	wg.Wait()
	// Exactly one load while Redis is healthy. On a loaded machine Redis calls
	// can exceed their timeout; the cache then degrades to bounded loads, each
	// one recorded as a redis error or fallback. Any unexplained extra load is
	// a real stampede.
	st := c.Snapshot()
	degraded := st["redis_errors"] + st["fallbacks"]
	if n := int64(loads.Load()); n != 1 && n-1 > degraded {
		t.Fatalf("stampede: %d loads, want 1 (degraded paths recorded: %d)", n, degraded)
	}
	// Compare against the count after the stampede: degraded extra loads above
	// are tolerated, but a warm key must not load again.
	warm := loads.Load()
	if v, _ := cachex.Get(ctx, c, "hot", cachex.Options{TTL: time.Minute}, load); v != "v1" || loads.Load() != warm {
		t.Fatal("second read must hit the cache")
	}

	// Negative cache: a missing row is loaded once, then answered from cache.
	var missLoads atomic.Int32
	missing := func(context.Context) (string, error) { missLoads.Add(1); return "", cachex.ErrNotFound }
	for i := 0; i < 3; i++ {
		if _, err := cachex.Get(ctx, c, "nope", cachex.Options{}, missing); !errors.Is(err, cachex.ErrNotFound) {
			t.Fatal(err)
		}
	}
	if missLoads.Load() != 1 {
		t.Fatalf("negative cache: %d loads", missLoads.Load())
	}
	// Create → evict: the real row is visible immediately.
	c.Evict(ctx, "nope")
	if v, err := cachex.Get(ctx, c, "nope", cachex.Options{}, func(context.Context) (string, error) { return "created", nil }); err != nil || v != "created" {
		t.Fatal("evict after create", v, err)
	}

	// Bloom: before it is built nothing is rejected; after, absent ids never reach the DB.
	f := cachex.BloomKey("things")
	var dbHits atomic.Int32
	byID := func(id string) (string, error) {
		return cachex.Get(ctx, c, "thing:"+id, cachex.Options{Bloom: f, BloomItem: id}, func(context.Context) (string, error) {
			dbHits.Add(1)
			if id == "a" || id == "b" {
				return "row-" + id, nil
			}
			return "", cachex.ErrNotFound
		})
	}
	if _, err := byID("x0"); !errors.Is(err, cachex.ErrNotFound) || dbHits.Load() != 1 {
		t.Fatal("unbuilt filter must not reject")
	}
	if n, err := c.BloomRebuild(ctx, f, 1000, func(yield func(string) error) error {
		for _, id := range []string{"a", "b"} {
			if err := yield(id); err != nil {
				return err
			}
		}
		return nil
	}); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	before := dbHits.Load()
	for i := 0; i < 200; i++ {
		_, _ = byID(fmt.Sprintf("random-%d", i))
	}
	if extra := dbHits.Load() - before; extra > 10 { // 1% false positives at most, with margin
		t.Fatalf("bloom let %d of 200 absent ids through", extra)
	}
	if v, err := byID("a"); err != nil || v != "row-a" {
		t.Fatal("present id must pass", v, err)
	}
	c.BloomAdd(ctx, f, "c")
	if absent, _ := c.BloomAbsent(ctx, f, "c"); absent {
		t.Fatal("added id must be possibly-present")
	}
	if c.Snapshot()["bloom_rejects"] < 150 {
		t.Fatalf("stats: %v", c.Snapshot())
	}
}

func TestCachexStaleServedWhileRefreshing(t *testing.T) {
	c := newTestCache(t, []string{startRedis8(t)})
	ctx := context.Background()
	var gen atomic.Int32
	load := func(context.Context) (int32, error) { return gen.Add(1), nil }
	o := cachex.Options{TTL: 200 * time.Millisecond, StaleFor: 5 * time.Second}
	if v, _ := cachex.Get(ctx, c, "k", o, load); v != 1 {
		t.Fatal(v)
	}
	time.Sleep(300 * time.Millisecond) // logically expired, physically present
	if v, _ := cachex.Get(ctx, c, "k", o, load); v != 1 {
		t.Fatalf("stale value must be served, got %d", v)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if v, _ := cachex.Get(ctx, c, "k", o, load); v == 2 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("background refresh never landed")
}

func TestCachexRedisDownBoundedFallback(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 50 * time.Millisecond, MaxRetries: -1})
	c := cachex.New(rdb, "x:", 4)
	var inFlight, peak atomic.Int32
	load := func(context.Context) (int, error) {
		n := inFlight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		inFlight.Add(-1)
		return 1, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if _, err := cachex.Get(ctx, c, fmt.Sprintf("k%d", i), cachex.Options{}, load); err != nil {
				t.Errorf("fallback: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if peak.Load() > 4 {
		t.Fatalf("database saw %d concurrent loads, cap is 4", peak.Load())
	}
}

// Runs against the Compose cache cluster when CACHE_TEST_CLUSTER_ADDRS is set
// (e.g. 127.0.0.1:7001,...,127.0.0.1:7006).
func TestCachexOnCluster(t *testing.T) {
	raw := os.Getenv("CACHE_TEST_CLUSTER_ADDRS")
	if raw == "" {
		t.Skip("CACHE_TEST_CLUSTER_ADDRS unset")
	}
	c := newTestCache(t, cachex.ParseAddrs(raw))
	ctx := context.Background()
	for i := 0; i < 50; i++ { // keys spread over all slots
		k := fmt.Sprintf("spread:%d", i)
		v, err := cachex.Get(ctx, c, k, cachex.Options{TTL: time.Minute}, func(context.Context) (int, error) { return i, nil })
		if err != nil || v != i {
			t.Fatal(k, v, err)
		}
	}
	f := cachex.BloomKey("cluster-things")
	if _, err := c.BloomRebuild(ctx, f, 1000, func(yield func(string) error) error { return yield("a") }); err != nil {
		t.Fatal(err)
	}
	if absent, err := c.BloomAbsent(ctx, f, "zzz"); err != nil || !absent {
		t.Fatal("cluster bloom", absent, err)
	}
	keys := make([]string, 50)
	for i := range keys {
		keys[i] = fmt.Sprintf("spread:%d", i)
	}
	c.Evict(ctx, keys...)
}
