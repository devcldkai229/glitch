package unit_test

import (
	"context"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/platform/cachex"
)

func TestXFetchProbabilityRisesNearExpiry(t *testing.T) {
	t.Parallel()
	now := time.Now()
	delta := 100 * time.Millisecond
	rate := func(left time.Duration) float64 {
		hits := 0
		for i := 1; i <= 1000; i++ {
			if cachex.ShouldRefreshEarly(now, now.Add(left), delta, 1, float64(i)/1001) {
				hits++
			}
		}
		return float64(hits) / 1000
	}
	far, near, past := rate(10*time.Second), rate(50*time.Millisecond), rate(-time.Millisecond)
	if far > 0.001 || near < 0.3 || past != 1 {
		t.Fatalf("far=%.3f near=%.3f past=%.3f", far, near, past)
	}
	// A slower recompute starts refreshing earlier.
	if !cachex.ShouldRefreshEarly(now, now.Add(time.Second), 2*time.Second, 1, 0.5) {
		t.Fatal("slow loaders must refresh earlier")
	}
}

func TestJitterBounds(t *testing.T) {
	t.Parallel()
	d := 10 * time.Second
	if lo, hi := cachex.Jitter(d, 0), cachex.Jitter(d, 0.999999); lo != 8500*time.Millisecond || hi < 11499*time.Millisecond || hi > 11500*time.Millisecond {
		t.Fatalf("jitter range %v..%v", lo, hi)
	}
}

func TestRemapAndAddrs(t *testing.T) {
	t.Parallel()
	if got := cachex.RemapHost("glitch-redis-cache-3:7003"); got != "127.0.0.1:7003" {
		t.Fatal(got)
	}
	if got := cachex.RemapHost("redis.internal:6379"); got != "redis.internal:6379" {
		t.Fatal(got)
	}
	if got := cachex.ParseAddrs(" a:1, ,b:2 "); len(got) != 2 || got[1] != "b:2" {
		t.Fatal(got)
	}
}

func TestDisabledCacheCallsLoader(t *testing.T) {
	t.Parallel()
	var c *cachex.Cache
	n := 0
	v, err := cachex.Get(context.Background(), c, "k", cachex.Options{}, func(context.Context) (int, error) { n++; return 7, nil })
	if err != nil || v != 7 || n != 1 {
		t.Fatal(v, err, n)
	}
	c.Evict(context.Background(), "k")
	if c.Snapshot() != nil {
		t.Fatal("nil cache has no stats")
	}
}
