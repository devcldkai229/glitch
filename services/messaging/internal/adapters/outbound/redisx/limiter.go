package redisx

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const sendRateLimitTTL = 10 * time.Second

// Limiter enforces slowmode and send rate-limit via Redis SET NX EX (fail-open).
type Limiter struct {
	Client *redis.Client
}

// AllowSend implements ports.SendLimiter.
func (l *Limiter) AllowSend(ctx context.Context, channelID, userID uuid.UUID, slowmodeSeconds *int) error {
	if l == nil || l.Client == nil {
		return nil
	}
	if slowmodeSeconds != nil && *slowmodeSeconds > 0 {
		key := fmt.Sprintf("slow:%s:%s", channelID.String(), userID.String())
		ok, err := l.Client.SetNX(ctx, key, "1", time.Duration(*slowmodeSeconds)*time.Second).Result()
		if err != nil {
			log.Printf("redisx: slowmode SET NX failed (fail-open): %v", err)
		} else if !ok {
			return apperrors.ErrSlowmode
		}
	}
	rlKey := fmt.Sprintf("rl:send:%s", userID.String())
	ok, err := l.Client.SetNX(ctx, rlKey, "1", sendRateLimitTTL).Result()
	if err != nil {
		log.Printf("redisx: rate-limit SET NX failed (fail-open): %v", err)
		return nil
	}
	if !ok {
		return apperrors.ErrRateLimited
	}
	return nil
}

// Allow implements ports.RateLimiter: fixed window via INCR + EXPIRE NX pipelined
// (1 RTT). EXPIRE NX sets the TTL only on the first hit of a window (Redis ≥ 7).
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) error {
	if l == nil || l.Client == nil {
		return nil
	}
	pipe := l.Client.Pipeline()
	incr := pipe.Incr(ctx, key)
	pipe.ExpireNX(ctx, key, window)
	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("redisx: rate-limit pipeline failed (fail-open): %v", err)
		return nil
	}
	if incr.Val() > int64(limit) {
		return apperrors.ErrRateLimited
	}
	return nil
}

// Ensure Limiter satisfies the ports.
var (
	_ ports.SendLimiter = (*Limiter)(nil)
	_ ports.RateLimiter = (*Limiter)(nil)
)

// NoopLimiter always allows (Redis unset / tests).
type NoopLimiter struct{}

// AllowSend always succeeds.
func (NoopLimiter) AllowSend(context.Context, uuid.UUID, uuid.UUID, *int) error { return nil }

// Allow always succeeds.
func (NoopLimiter) Allow(context.Context, string, int, time.Duration) error { return nil }

// MemoryLimiter is an in-process limiter for unit tests (safe for concurrent use).
type MemoryLimiter struct {
	mu      sync.Mutex
	keys    map[string]time.Time
	windows map[string]memWindow
}

type memWindow struct {
	count int
	reset time.Time
}

// NewMemoryLimiter constructs an empty MemoryLimiter.
func NewMemoryLimiter() *MemoryLimiter {
	return &MemoryLimiter{keys: map[string]time.Time{}, windows: map[string]memWindow{}}
}

// Allow mirrors the fixed-window semantics of Limiter.Allow.
func (m *MemoryLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.windows == nil {
		m.windows = map[string]memWindow{}
	}
	now := time.Now()
	w := m.windows[key]
	if now.After(w.reset) {
		w = memWindow{reset: now.Add(window)}
	}
	w.count++
	m.windows[key] = w
	if w.count > limit {
		return apperrors.ErrRateLimited
	}
	return nil
}

// AllowSend mirrors Redis SET NX semantics in memory.
func (m *MemoryLimiter) AllowSend(_ context.Context, channelID, userID uuid.UUID, slowmodeSeconds *int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.keys == nil {
		m.keys = map[string]time.Time{}
	}
	now := time.Now()
	for k, exp := range m.keys {
		if now.After(exp) {
			delete(m.keys, k)
		}
	}
	if slowmodeSeconds != nil && *slowmodeSeconds > 0 {
		key := fmt.Sprintf("slow:%s:%s", channelID.String(), userID.String())
		if exp, ok := m.keys[key]; ok && now.Before(exp) {
			return apperrors.ErrSlowmode
		}
		m.keys[key] = now.Add(time.Duration(*slowmodeSeconds) * time.Second)
	}
	rlKey := fmt.Sprintf("rl:send:%s", userID.String())
	if exp, ok := m.keys[rlKey]; ok && now.Before(exp) {
		return apperrors.ErrRateLimited
	}
	m.keys[rlKey] = now.Add(sendRateLimitTTL)
	return nil
}
