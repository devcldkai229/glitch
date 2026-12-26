// Package cachex is GLITCH's cache-aside layer over a Redis (cluster) cache
// tier. One copy lives in each service (repo convention: copied adapters, no
// shared module); tools/check-cachex-sync.mjs keeps the copies identical.
//
// A read goes through, in order:
//
//  1. Bloom filter (optional, penetration layer 3): a definite "absent"
//     answers ErrNotFound without touching the cache or the database.
//  2. Cache GET. A negative entry (layer 2) answers ErrNotFound. A fresh
//     entry may trigger an early background refresh (XFetch, stampede /
//     hot key). A stale entry is served while one refresh runs.
//  3. Miss: one loader per key — per-process singleflight plus a cross-node
//     lock (avalanche). Others wait briefly for the fill, then fall back to
//     the database through a bounded semaphore.
//
// Input validation and rate limiting (layer 1) belong to the callers (HTTP
// handlers, BFF) and run before any of this. When Redis is unavailable every
// read goes to the database behind the same semaphore, so a cache outage
// never becomes an unbounded database flood.
package cachex

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/devcldkai229/glitch/libs/go/platform/coalesce"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

// ErrNotFound is returned (and negatively cached) when the loader reports a
// missing row, or when the Bloom filter proves the key absent. Loaders must
// return it (errors.Is-compatible) for "not found".
var ErrNotFound = errors.New("cachex: not found")

// ErrBusy means the fallback semaphore stayed full until the context ended.
var ErrBusy = errors.New("cachex: database fallback saturated")

// Config opens the cache tier.
type Config struct {
	// Addrs: one address = single node, several = cluster. Empty disables
	// caching (Get calls the loader directly).
	Addrs []string
	// HostRemap rewrites announced cluster hostnames (glitch-redis-cache-N)
	// to 127.0.0.1 for services running on the host (local Compose).
	HostRemap bool
	// Prefix namespaces every key, e.g. "community:".
	Prefix string
	// MaxFallback bounds concurrent loader calls per process (default 16).
	MaxFallback int
}

// Cache is safe for concurrent use. A nil *Cache is valid and disabled.
type Cache struct {
	rdb    redis.UniversalClient
	prefix string
	sem    chan struct{}
	sf     singleflight.Group
	// Callers that want the same key or epoch at the same moment share one
	// Redis read that starts after they arrived, so an answer is never older
	// than their own read would have been. This keeps one hot key (everybody
	// opening the same community) from saturating its Redis node.
	gets     coalesce.Group[[]byte]
	versions coalesce.Group[int64]
	stats    stats
	now      func() time.Time
	rnd      func() float64
}

type stats struct {
	hits, misses, negativeHits, bloomRejects, earlyRefreshes, staleServed,
	lockWaits, fallbacks, redisErrors, loads atomic.Int64
}

// Snapshot returns the counters (for logs and tests).
func (c *Cache) Snapshot() map[string]int64 {
	if c == nil {
		return nil
	}
	s := &c.stats
	return map[string]int64{
		"hits": s.hits.Load(), "misses": s.misses.Load(), "negative_hits": s.negativeHits.Load(),
		"bloom_rejects": s.bloomRejects.Load(), "early_refreshes": s.earlyRefreshes.Load(),
		"stale_served": s.staleServed.Load(), "lock_waits": s.lockWaits.Load(),
		"fallbacks": s.fallbacks.Load(), "redis_errors": s.redisErrors.Load(), "loads": s.loads.Load(),
	}
}

// Options tune one cached read.
type Options struct {
	// TTL is the logical freshness window (jittered ±15%).
	TTL time.Duration
	// StaleFor keeps the value after TTL so callers are served while one
	// refresh runs (default TTL/2, at least 1s).
	StaleFor time.Duration
	// NegativeTTL caches "not found" (default 60s; negative disables).
	NegativeTTL time.Duration
	// Beta scales XFetch eagerness (default 1.0).
	Beta float64
	// Bloom is an optional filter key (see BloomKey) and the member to test.
	Bloom, BloomItem string
	// Bypass reads straight from the loader (bounded), e.g. when the epoch
	// that names the key could not be read.
	Bypass bool
}

// Open connects to the cache tier; empty cfg.Addrs returns a disabled (nil) cache.
func Open(ctx context.Context, cfg Config) (*Cache, error) {
	if len(cfg.Addrs) == 0 {
		return nil, nil
	}
	var dialer func(ctx context.Context, network, addr string) (net.Conn, error)
	if cfg.HostRemap {
		d := &net.Dialer{Timeout: 2 * time.Second}
		dialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return d.DialContext(ctx, network, RemapHost(addr))
		}
	}
	rdb := redis.NewUniversalClient(&redis.UniversalOptions{
		Addrs:          cfg.Addrs,
		Dialer:         dialer,
		DialTimeout:    2 * time.Second,
		ReadTimeout:    150 * time.Millisecond,
		WriteTimeout:   150 * time.Millisecond,
		PoolTimeout:    300 * time.Millisecond,
		MaxRetries:     1,
		RouteByLatency: len(cfg.Addrs) > 1,
	})
	pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := rdb.Ping(pctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("cachex: ping: %w", err)
	}
	return New(rdb, cfg.Prefix, cfg.MaxFallback), nil
}

// New wraps an existing client.
func New(rdb redis.UniversalClient, prefix string, maxFallback int) *Cache {
	if maxFallback <= 0 {
		maxFallback = 16
	}
	return &Cache{rdb: rdb, prefix: prefix, sem: make(chan struct{}, maxFallback), now: time.Now, rnd: cryptoFloat}
}

// Close releases connections.
func (c *Cache) Close() error {
	if c == nil {
		return nil
	}
	return c.rdb.Close()
}

// Client exposes the underlying client (bloom rebuild jobs, tests).
func (c *Cache) Client() redis.UniversalClient {
	if c == nil {
		return nil
	}
	return c.rdb
}

// RemapHost maps an announced "glitch-redis-cache-N:port" to "127.0.0.1:port".
func RemapHost(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || !strings.HasPrefix(host, "glitch-redis-cache-") {
		return addr
	}
	return net.JoinHostPort("127.0.0.1", port)
}

// ParseAddrs splits a comma list ("a:1,b:2").
func ParseAddrs(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// lockToken identifies the lock holder so only it can release the lock.
func lockToken() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func cryptoFloat() float64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return float64(binary.BigEndian.Uint64(b[:])>>11) / float64(1<<53)
}

// envelope is the stored value: Exp is the logical expiry (unix ms), Delta
// the last recompute time (ms) for XFetch, Neg marks "not found".
type envelope struct {
	V     json.RawMessage `json:"v,omitempty"`
	Neg   bool            `json:"n,omitempty"`
	Delta int64           `json:"d"`
	Exp   int64           `json:"x"`
}

func (o Options) withDefaults() Options {
	if o.TTL <= 0 {
		o.TTL = time.Minute
	}
	switch {
	case o.StaleFor == 0:
		o.StaleFor = max(o.TTL/2, time.Second)
	case o.StaleFor < 0:
		o.StaleFor = 0 // never serve past TTL (authorization decisions)
	}
	if o.NegativeTTL == 0 {
		o.NegativeTTL = 60 * time.Second
	}
	if o.Beta <= 0 {
		o.Beta = 1
	}
	return o
}

// Jitter spreads d by ±15% (r in [0,1)) so keys written together do not
// expire together (avalanche).
func Jitter(d time.Duration, r float64) time.Duration {
	return time.Duration(float64(d) * (0.85 + 0.30*r))
}

// ShouldRefreshEarly is the XFetch test: refresh when
// now − delta·β·ln(r) ≥ expiry. Closer to expiry and more traffic (more
// draws) make an early refresh likelier; a slower recompute (delta) starts
// it earlier.
func ShouldRefreshEarly(now, exp time.Time, delta time.Duration, beta, r float64) bool {
	if r <= 0 {
		r = math.SmallestNonzeroFloat64
	}
	gap := time.Duration(-float64(delta) * beta * math.Log(r))
	return !now.Add(gap).Before(exp)
}

type loaderFn func(context.Context) (any, error)
type decodeFn func(json.RawMessage) (any, error)

// Get reads key through the layers described in the package comment.
func Get[T any](ctx context.Context, c *Cache, key string, o Options, load func(context.Context) (T, error)) (T, error) {
	var zero T
	if c == nil {
		return load(ctx)
	}
	l := func(ctx context.Context) (any, error) { return load(ctx) }
	d := func(raw json.RawMessage) (any, error) {
		var v T
		err := json.Unmarshal(raw, &v)
		return v, err
	}
	v, err := c.get(ctx, key, o.withDefaults(), l, d)
	if err != nil {
		return zero, err
	}
	t, ok := v.(T)
	if !ok {
		return zero, fmt.Errorf("cachex: unexpected value type %T", v)
	}
	return t, nil
}

func (c *Cache) get(ctx context.Context, key string, o Options, load loaderFn, decode decodeFn) (any, error) {
	if o.Bypass {
		return c.bounded(ctx, load)
	}
	if o.Bloom != "" {
		if absent, err := c.BloomAbsent(ctx, o.Bloom, o.BloomItem); err == nil && absent {
			c.stats.bloomRejects.Add(1)
			return nil, ErrNotFound
		}
	}
	full := c.prefix + key
	raw, err := c.gets.Do(ctx, full, func(ctx context.Context) ([]byte, error) { return c.rdb.Get(ctx, full).Bytes() })
	switch {
	case err == nil:
		var env envelope
		if json.Unmarshal(raw, &env) == nil {
			if env.Neg {
				c.stats.negativeHits.Add(1)
				return nil, ErrNotFound
			}
			if v, derr := decode(env.V); derr == nil {
				now := c.now()
				exp := time.UnixMilli(env.Exp)
				if now.After(exp) {
					c.stats.staleServed.Add(1)
					c.refreshAsync(full, o, load)
				} else if ShouldRefreshEarly(now, exp, time.Duration(env.Delta)*time.Millisecond, o.Beta, c.rnd()) {
					c.stats.earlyRefreshes.Add(1)
					c.refreshAsync(full, o, load)
				}
				c.stats.hits.Add(1)
				return v, nil
			}
		}
		// Undecodable entry: a miss that overwrites it.
	case errors.Is(err, redis.Nil):
	default:
		c.stats.redisErrors.Add(1)
		return c.bounded(ctx, load)
	}
	c.stats.misses.Add(1)
	// The shared fill outlives the first caller's cancellation so concurrent
	// waiters for the same key are not failed by someone else's timeout.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	v, err, _ := c.sf.Do(full, func() (any, error) { return c.fill(fctx, full, o, load, decode) })
	return v, err
}

// fill runs one loader across the cluster for a missing key.
func (c *Cache) fill(ctx context.Context, full string, o Options, load loaderFn, decode decodeFn) (any, error) {
	lockKey := full + ":lock"
	token := lockToken()
	got, err := c.rdb.SetNX(ctx, lockKey, token, 3*time.Second).Result()
	if err != nil {
		c.stats.redisErrors.Add(1)
		return c.bounded(ctx, load)
	}
	if !got {
		c.stats.lockWaits.Add(1)
		for i := 0; i < 4; i++ {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
			if v, ok, neg := c.peek(ctx, full, decode); ok {
				if neg {
					return nil, ErrNotFound
				}
				return v, nil
			}
		}
		c.stats.fallbacks.Add(1)
		return c.bounded(ctx, load)
	}
	defer c.unlock(lockKey, token)
	return c.loadAndStore(ctx, full, o, load)
}

var unlockScript = redis.NewScript(`if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("DEL", KEYS[1]) end return 0`)

func (c *Cache) unlock(lockKey, token string) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_ = unlockScript.Run(ctx, c.rdb, []string{lockKey}, token).Err()
}

func (c *Cache) loadAndStore(ctx context.Context, full string, o Options, load loaderFn) (any, error) {
	start := c.now()
	v, err := c.bounded(ctx, load)
	delta := c.now().Sub(start)
	if errors.Is(err, ErrNotFound) {
		if o.NegativeTTL > 0 {
			ttl := Jitter(o.NegativeTTL, c.rnd())
			c.store(ctx, full, envelope{Neg: true, Delta: delta.Milliseconds(), Exp: c.now().Add(ttl).UnixMilli()}, ttl)
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	b, merr := json.Marshal(v)
	if merr != nil {
		return v, nil
	}
	ttl := Jitter(o.TTL, c.rnd())
	c.store(ctx, full, envelope{V: b, Delta: max(delta.Milliseconds(), 1), Exp: c.now().Add(ttl).UnixMilli()}, ttl+o.StaleFor)
	return v, nil
}

func (c *Cache) store(ctx context.Context, full string, env envelope, physical time.Duration) {
	b, err := json.Marshal(env)
	if err != nil {
		return
	}
	if err := c.rdb.Set(ctx, full, b, physical).Err(); err != nil {
		c.stats.redisErrors.Add(1)
	}
}

func (c *Cache) peek(ctx context.Context, full string, decode decodeFn) (v any, ok, neg bool) {
	raw, err := c.rdb.Get(ctx, full).Bytes()
	if err != nil {
		return nil, false, false
	}
	var env envelope
	if json.Unmarshal(raw, &env) != nil {
		return nil, false, false
	}
	if env.Neg {
		return nil, true, true
	}
	val, err := decode(env.V)
	if err != nil {
		return nil, false, false
	}
	return val, true, false
}

// refreshAsync recomputes in the background once per key per process and,
// across nodes, only for the lock holder; callers keep the current value.
func (c *Cache) refreshAsync(full string, o Options, load loaderFn) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _, _ = c.sf.Do(full+":refresh", func() (any, error) {
			lockKey := full + ":lock"
			token := lockToken()
			got, err := c.rdb.SetNX(ctx, lockKey, token, 3*time.Second).Result()
			if err != nil || !got {
				return nil, nil
			}
			defer c.unlock(lockKey, token)
			return c.loadAndStore(ctx, full, o, load)
		})
	}()
}

// bounded runs a loader through the fallback semaphore (avalanche guard).
func (c *Cache) bounded(ctx context.Context, load loaderFn) (any, error) {
	select {
	case c.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %v", ErrBusy, ctx.Err())
	}
	defer func() { <-c.sem }()
	c.stats.loads.Add(1)
	return load(ctx)
}

// Evict deletes keys (one DEL per key: keys may live in different slots).
func (c *Cache) Evict(ctx context.Context, keys ...string) {
	if c == nil || len(keys) == 0 {
		return
	}
	pipe := c.rdb.Pipeline()
	for _, k := range keys {
		pipe.Del(ctx, c.prefix+k)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		c.stats.redisErrors.Add(1)
	}
}

// Epochs are monotonic: a counter starts at the current unix-ms time and
// each bump moves it to max(current+1, now). If the counter key is evicted
// it restarts above every earlier value, so keys built from old epochs can
// never become reachable again.
var bumpScript = redis.NewScript(`
local v = tonumber(redis.call('GET', KEYS[1]) or '0')
local now = tonumber(ARGV[1])
if v + 1 > now then now = v + 1 end
redis.call('SET', KEYS[1], now)
return now`)

var initScript = redis.NewScript(`
local v = redis.call('GET', KEYS[1])
if v then return tonumber(v) end
redis.call('SET', KEYS[1], ARGV[1])
return tonumber(ARGV[1])`)

// Bump advances a version counter (e.g. an ACL epoch). Keys that embed the
// counter become unreachable at once: no mass delete. The error matters:
// callers that invalidate on events must retry when it fails.
func (c *Cache) Bump(ctx context.Context, key string) error {
	if c == nil {
		return nil
	}
	if err := bumpScript.Run(ctx, c.rdb, []string{c.prefix + key}, c.now().UnixMilli()).Err(); err != nil {
		c.stats.redisErrors.Add(1)
		return fmt.Errorf("cachex: bump %s: %w", key, err)
	}
	return nil
}

// Version reads (initializing when absent) a counter set by Bump. On error
// the caller must bypass the cache for this read: a guessed epoch could
// serve an entry written under an old one.
func (c *Cache) Version(ctx context.Context, key string) (int64, error) {
	if c == nil {
		return 0, nil
	}
	full := c.prefix + key
	n, err := c.versions.Do(ctx, full, func(ctx context.Context) (int64, error) {
		// A script runs on the master: a replica could return an old epoch.
		return initScript.Run(ctx, c.rdb, []string{full}, c.now().UnixMilli()).Int64()
	})
	if err != nil {
		c.stats.redisErrors.Add(1)
		return 0, fmt.Errorf("cachex: version %s: %w", key, err)
	}
	return n, nil
}

// Versions is Version for many counters in one round trip.
func (c *Cache) Versions(ctx context.Context, keys []string) ([]int64, error) {
	out := make([]int64, len(keys))
	if c == nil || len(keys) == 0 {
		return out, nil
	}
	pipe := c.rdb.Pipeline()
	cmds := make([]*redis.Cmd, len(keys))
	for i, k := range keys {
		cmds[i] = initScript.EvalSha(ctx, pipe, []string{c.prefix + k}, c.now().UnixMilli())
	}
	_, _ = pipe.Exec(ctx) // per-command errors are read below
	for i, cmd := range cmds {
		n, err := cmd.Int64()
		if err != nil { // e.g. NOSCRIPT on a node that has not seen the script
			if n, err = c.Version(ctx, keys[i]); err != nil {
				return nil, err
			}
		}
		out[i] = n
	}
	return out, nil
}

// GetStrings is GetString for many keys in one round trip; ok is false when
// any key is missing.
func (c *Cache) GetStrings(ctx context.Context, keys []string) (vals []string, ok bool) {
	if c == nil || len(keys) == 0 {
		return nil, len(keys) == 0
	}
	pipe := c.rdb.Pipeline()
	cmds := make([]*redis.StringCmd, len(keys))
	for i, k := range keys {
		cmds[i] = pipe.Get(ctx, c.prefix+k)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		if !errors.Is(err, redis.Nil) {
			c.stats.redisErrors.Add(1)
		}
		return nil, false
	}
	vals = make([]string, len(keys))
	for i, cmd := range cmds {
		vals[i] = cmd.Val()
	}
	return vals, true
}

// GetString reads a plain string value (immutable mappings).
func (c *Cache) GetString(ctx context.Context, key string) (string, bool) {
	if c == nil {
		return "", false
	}
	v, err := c.rdb.Get(ctx, c.prefix+key).Result()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			c.stats.redisErrors.Add(1)
		}
		return "", false
	}
	return v, true
}

// SetString writes a plain string value with a TTL.
func (c *Cache) SetString(ctx context.Context, key, value string, ttl time.Duration) {
	if c == nil {
		return
	}
	if err := c.rdb.Set(ctx, c.prefix+key, value, ttl).Err(); err != nil {
		c.stats.redisErrors.Add(1)
	}
}

// FromEnv opens the cache tier from CACHE_REDIS_ADDRS (comma list; empty
// disables caching) and CACHE_REDIS_HOST_REMAP=1 (host-run services against
// the Compose cluster). A connection failure disables caching with a log
// line instead of failing startup: the database stays the source of truth.
func FromEnv(ctx context.Context, prefix string) *Cache {
	addrs := ParseAddrs(os.Getenv("CACHE_REDIS_ADDRS"))
	if len(addrs) == 0 {
		log.Printf("cache: CACHE_REDIS_ADDRS unset, caching disabled")
		return nil
	}
	c, err := Open(ctx, Config{Addrs: addrs, HostRemap: os.Getenv("CACHE_REDIS_HOST_REMAP") == "1", Prefix: prefix})
	if err != nil {
		log.Printf("cache: %v — caching disabled", err)
		return nil
	}
	log.Printf("cache: %d node(s), prefix %q", len(addrs), prefix)
	return c
}

// FromEnvStrict is FromEnv for processes that invalidate (outbox relays):
// when CACHE_REDIS_ADDRS is set but unreachable it returns the error instead
// of disabling caching, so the process can refuse to start rather than run
// without invalidating what the API keeps caching.
func FromEnvStrict(ctx context.Context, prefix string) (*Cache, error) {
	addrs := ParseAddrs(os.Getenv("CACHE_REDIS_ADDRS"))
	if len(addrs) == 0 {
		return nil, nil
	}
	return Open(ctx, Config{Addrs: addrs, HostRemap: os.Getenv("CACHE_REDIS_HOST_REMAP") == "1", Prefix: prefix})
}

// LogStats logs the counters every interval until ctx ends.
func (c *Cache) LogStats(ctx context.Context, every time.Duration) {
	if c == nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			log.Printf("cache stats %s%v", c.prefix, c.Snapshot())
		}
	}
}

// GetMany reads many keys in one pipeline and loads all misses with one
// loader call (batch endpoints such as resolve-batch). load receives the
// indexes of the missing keys and returns values for the ones that exist;
// absent ones are negatively cached. No XFetch here: batch entries are
// refreshed by their single-key readers or expire with jitter.
func GetMany[T any](ctx context.Context, c *Cache, keys []string, o Options, load func(ctx context.Context, missing []int) (map[int]T, error)) ([]T, []bool, error) {
	out := make([]T, len(keys))
	found := make([]bool, len(keys))
	all := make([]int, len(keys))
	for i := range keys {
		all[i] = i
	}
	if c == nil || len(keys) == 0 {
		got, err := load(ctx, all)
		for i, v := range got {
			out[i], found[i] = v, true
		}
		return out, found, err
	}
	o = o.withDefaults()
	pipe := c.rdb.Pipeline()
	cmds := make([]*redis.StringCmd, len(keys))
	for i, k := range keys {
		cmds[i] = pipe.Get(ctx, c.prefix+k)
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		c.stats.redisErrors.Add(1)
		v, lerr := c.bounded(ctx, func(ctx context.Context) (any, error) { return load(ctx, all) })
		if lerr != nil {
			return out, found, lerr
		}
		for i, val := range v.(map[int]T) {
			out[i], found[i] = val, true
		}
		return out, found, nil
	}
	var missing []int
	for i, cmd := range cmds {
		raw, err := cmd.Bytes()
		if err != nil {
			missing = append(missing, i)
			continue
		}
		var env envelope
		if json.Unmarshal(raw, &env) != nil {
			missing = append(missing, i)
			continue
		}
		if env.Neg {
			c.stats.negativeHits.Add(1)
			continue
		}
		if json.Unmarshal(env.V, &out[i]) != nil {
			missing = append(missing, i)
			continue
		}
		found[i] = true
		c.stats.hits.Add(1)
	}
	if len(missing) == 0 {
		return out, found, nil
	}
	c.stats.misses.Add(int64(len(missing)))
	v, err := c.bounded(ctx, func(ctx context.Context) (any, error) { return load(ctx, missing) })
	if err != nil {
		return out, found, err
	}
	got := v.(map[int]T)
	wpipe := c.rdb.Pipeline()
	for _, i := range missing {
		ttl := Jitter(o.TTL, c.rnd())
		if val, ok := got[i]; ok {
			out[i], found[i] = val, true
			b, merr := json.Marshal(val)
			if merr != nil {
				continue
			}
			env, _ := json.Marshal(envelope{V: b, Delta: 1, Exp: c.now().Add(ttl).UnixMilli()})
			wpipe.Set(ctx, c.prefix+keys[i], env, ttl+o.StaleFor)
		} else if o.NegativeTTL > 0 {
			nttl := Jitter(o.NegativeTTL, c.rnd())
			env, _ := json.Marshal(envelope{Neg: true, Exp: c.now().Add(nttl).UnixMilli()})
			wpipe.Set(ctx, c.prefix+keys[i], env, nttl)
		}
	}
	if _, err := wpipe.Exec(ctx); err != nil {
		c.stats.redisErrors.Add(1)
	}
	return out, found, nil
}

// EvictRaw deletes one key (tests and maintenance; same as Evict but reports errors).
func (c *Cache) EvictRaw(ctx context.Context, key string) error {
	if c == nil {
		return nil
	}
	return c.rdb.Del(ctx, c.prefix+key).Err()
}
