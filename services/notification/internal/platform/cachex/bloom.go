package cachex

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"
)

// Bloom filters (penetration layer 3, RedisBloom / Redis 8). A filter answers
// "definitely absent" only after it was fully built (its ready marker is
// set); until then every lookup falls through to the cache and database, so
// a missing or rebuilding filter never hides real rows.

// BloomKey names a filter; the hash tag keeps the filter, its ready marker
// and its rebuild buffer in one cluster slot.
func BloomKey(entity string) string { return "bloom:{" + entity + "}" }

func readyKey(filter string) string { return filter + ":ready" }

// BloomAbsent reports whether item is definitely not in a ready filter.
func (c *Cache) BloomAbsent(ctx context.Context, filter, item string) (bool, error) {
	if c == nil {
		return false, nil
	}
	f := c.prefix + filter
	pipe := c.rdb.Pipeline()
	ready := pipe.Exists(ctx, readyKey(f))
	present := pipe.Exists(ctx, f)
	exists := pipe.Do(ctx, "BF.EXISTS", f, item)
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		c.stats.redisErrors.Add(1)
		return false, err
	}
	if ready.Val() == 0 {
		return false, nil
	}
	if present.Val() == 0 {
		// The filter was evicted while its ready marker survived: an empty
		// filter would answer "absent" for everything. Not ready any more.
		_ = c.rdb.Del(ctx, readyKey(f)).Err()
		return false, nil
	}
	// RESP3 answers a boolean, RESP2 an integer.
	switch v := exists.Val().(type) {
	case bool:
		return !v, nil
	case int64:
		return v == 0, nil
	default:
		return false, fmt.Errorf("cachex: BF.EXISTS returned %T", v)
	}
}

// BloomAdd records items (call on create, in the same use case that commits
// the row). Adding to a not-yet-built filter is harmless.
func (c *Cache) BloomAdd(ctx context.Context, filter string, items ...string) {
	if c == nil || len(items) == 0 {
		return
	}
	// NOCREATE: never recreate an evicted filter as a near-empty one (that
	// would turn every other member into a false "absent").
	args := []any{"BF.INSERT", c.prefix + filter, "NOCREATE", "ITEMS"}
	for _, it := range items {
		args = append(args, it)
	}
	if err := c.rdb.Do(ctx, args...).Err(); err != nil && !strings.Contains(strings.ToLower(err.Error()), "not found") {
		c.stats.redisErrors.Add(1)
	}
}

// BloomReady reports whether the filter was built.
func (c *Cache) BloomReady(ctx context.Context, filter string) bool {
	if c == nil {
		return false
	}
	n, err := c.rdb.Exists(ctx, readyKey(c.prefix+filter)).Result()
	return err == nil && n == 1
}

// BloomRebuild builds the filter from every member yielded by each (in
// batches), then marks it ready. capacity sizes the filter at 1% error.
// Members added concurrently by BloomAdd during the rebuild are kept: the
// build inserts into the live filter rather than swapping a new one in.
func (c *Cache) BloomRebuild(ctx context.Context, filter string, capacity int64, each func(yield func(string) error) error) (int, error) {
	if c == nil {
		return 0, nil
	}
	f := c.prefix + filter
	if capacity < 1000 {
		capacity = 1000
	}
	err := c.rdb.Do(ctx, "BF.RESERVE", f, 0.01, capacity, "EXPANSION", 2).Err()
	if err != nil && !strings.Contains(strings.ToLower(err.Error()), "exists") {
		return 0, fmt.Errorf("cachex: bloom reserve: %w", err)
	}
	batch := make([]string, 0, 500)
	total := 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		args := []any{"BF.MADD", f}
		for _, b := range batch {
			args = append(args, b)
		}
		if err := c.rdb.Do(ctx, args...).Err(); err != nil {
			return fmt.Errorf("cachex: bloom add: %w", err)
		}
		total += len(batch)
		batch = batch[:0]
		return nil
	}
	if err := each(func(item string) error {
		batch = append(batch, item)
		if len(batch) == cap(batch) {
			return flush()
		}
		return nil
	}); err != nil {
		return total, err
	}
	if err := flush(); err != nil {
		return total, err
	}
	if err := c.rdb.Set(ctx, readyKey(f), "1", 0).Err(); err != nil {
		return total, fmt.Errorf("cachex: bloom ready: %w", err)
	}
	return total, nil
}
