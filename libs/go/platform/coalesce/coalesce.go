// Package coalesce lets many callers that ask for the same thing at the same
// moment share one read, without ever serving an older answer than a caller
// would have read alone.
//
// singleflight hands a caller the result of a read that may have started
// before the caller arrived. After "write, then read" that can be the value
// from before the write. Group instead joins callers to the next read: while
// one runs, everyone who arrives waits for the single read that starts after
// it. A thousand simultaneous clicks cost two reads; each caller waits at
// most for the running read plus its own.
//
// Results are shared: treat them as read-only, or clone what you change.
//
// Memo adds a short in-process cache for public data that may be slightly
// old, with one refresh at a time and the old value served meanwhile.
package coalesce

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type flight[V any] struct {
	done chan struct{}
	v    V
	err  error
}

type slot[V any] struct {
	running *flight[V]
	next    *flight[V] // starts when running ends; nil when nobody waits
}

// Group coalesces reads by key. The zero value is ready to use.
type Group[V any] struct {
	// Timeout bounds one shared read (default 5 s). It replaces the callers'
	// own deadlines: one caller giving up must not fail the others.
	Timeout time.Duration

	mu    sync.Mutex
	slots map[string]*slot[V]
}

// Do returns fn's result from a read that started after this call did.
// ctx ends only this caller's wait.
func (g *Group[V]) Do(ctx context.Context, key string, fn func(context.Context) (V, error)) (V, error) {
	g.mu.Lock()
	if g.slots == nil {
		g.slots = map[string]*slot[V]{}
	}
	s := g.slots[key]
	var f *flight[V]
	switch {
	case s == nil:
		f = &flight[V]{done: make(chan struct{})}
		g.slots[key] = &slot[V]{running: f}
		go g.run(context.WithoutCancel(ctx), key, f, fn)
	case s.next != nil:
		f = s.next
	default:
		f = &flight[V]{done: make(chan struct{})}
		s.next = f
		go func(prev *flight[V]) {
			<-prev.done
			g.run(context.WithoutCancel(ctx), key, f, fn)
		}(s.running)
	}
	g.mu.Unlock()

	select {
	case <-f.done:
		return f.v, f.err
	case <-ctx.Done():
		var zero V
		return zero, ctx.Err()
	}
}

// run performs one read. The slot is moved on before done is closed, so the
// next read is "running" by the time its goroutine wakes.
func (g *Group[V]) run(ctx context.Context, key string, f *flight[V], fn func(context.Context) (V, error)) {
	d := g.Timeout
	if d <= 0 {
		d = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			f.err = fmt.Errorf("coalesce: read panicked: %v", p)
		}
		g.mu.Lock()
		if s := g.slots[key]; s.next != nil {
			s.running, s.next = s.next, nil
		} else {
			delete(g.slots, key)
		}
		g.mu.Unlock()
		close(f.done)
	}()
	f.v, f.err = fn(ctx)
}

type memoEntry[V any] struct {
	v          V
	at         time.Time
	refreshing bool
}

// Memo is a bounded in-process cache. A fresh value (younger than ttl) is
// returned at once. Between ttl and 2×ttl the old value is returned and one
// goroutine refreshes it. Older or absent values are loaded, one load per key.
type Memo[V any] struct {
	// Max entries (default 500). When full, expired entries go first, then
	// arbitrary ones: never the whole cache at once.
	Max int

	mu    sync.Mutex
	m     map[string]*memoEntry[V]
	epoch uint64
	group Group[V]
}

// Get returns the value for key, loading it when needed.
func (c *Memo[V]) Get(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	c.mu.Lock()
	if e := c.m[key]; e != nil {
		age := time.Since(e.at)
		if age < ttl {
			c.mu.Unlock()
			return e.v, nil
		}
		if age < 2*ttl {
			start := !e.refreshing
			e.refreshing = true
			c.mu.Unlock()
			if start {
				go func() { _, _ = c.fill(context.WithoutCancel(ctx), key, ttl, load) }()
			}
			return e.v, nil
		}
	}
	c.mu.Unlock()
	return c.fill(ctx, key, ttl, load)
}

func (c *Memo[V]) fill(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	return c.group.Do(ctx, key, func(ctx context.Context) (V, error) {
		c.mu.Lock()
		epoch := c.epoch
		if e := c.m[key]; e != nil && time.Since(e.at) < ttl { // filled while we waited
			c.mu.Unlock()
			return e.v, nil
		}
		c.mu.Unlock()
		v, err := load(ctx)
		c.mu.Lock()
		defer c.mu.Unlock()
		if err != nil {
			if e := c.m[key]; e != nil {
				e.refreshing = false
			}
			return v, err
		}
		if epoch == c.epoch { // a Reset during the load makes this value suspect
			c.put(key, v, ttl)
		}
		return v, nil
	})
}

func (c *Memo[V]) put(key string, v V, ttl time.Duration) {
	if c.m == nil {
		c.m = map[string]*memoEntry[V]{}
	}
	limit := c.Max
	if limit <= 0 {
		limit = 500
	}
	if _, ok := c.m[key]; !ok && len(c.m) >= limit {
		for k, e := range c.m {
			if time.Since(e.at) >= 2*ttl {
				delete(c.m, k)
			}
		}
		for k := range c.m {
			if len(c.m) < limit {
				break
			}
			delete(c.m, k)
		}
	}
	c.m[key] = &memoEntry[V]{v: v, at: time.Now()}
}

// Reset drops every entry (after a write this process made).
func (c *Memo[V]) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m = nil
	c.epoch++
}
