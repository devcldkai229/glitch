package redisx

import (
	"context"
	"sync"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// SendPolicy is the per-user, per-channel send budget: at most Limit new
// messages per fixed Window (owner decision: 5 / 5s). Slowmode is separate and
// comes from the channel (Community authz).
type SendPolicy struct {
	Limit  int
	Window time.Duration
}

// DefaultSendPolicy is used when a limiter has no explicit policy.
var DefaultSendPolicy = SendPolicy{Limit: 5, Window: 5 * time.Second}

func (p SendPolicy) orDefault() SendPolicy {
	if p.Limit <= 0 || p.Window <= 0 {
		return DefaultSendPolicy
	}
	return p
}

// sendKeys share the {channel:user} hash tag so the script touches one slot
// (Redis Cluster safe).
func sendKeys(channelID, userID uuid.UUID) (slow, rate string) {
	tag := "{" + channelID.String() + ":" + userID.String() + "}"
	return "slow:" + tag, "rl:send:" + tag
}

// sendScript decides slowmode and the rate window atomically in one RTT.
// Returns 0 allowed, 1 slowmode, 2 rate limited. A refused send never arms
// slowmode, and slowmode refusals do not consume the rate budget.
var sendScript = redis.NewScript(`
local slow = tonumber(ARGV[1])
if slow > 0 and redis.call('EXISTS', KEYS[1]) == 1 then return 1 end
local n = redis.call('INCR', KEYS[2])
if n == 1 then redis.call('PEXPIRE', KEYS[2], ARGV[3]) end
if n > tonumber(ARGV[2]) then return 2 end
if slow > 0 then redis.call('SET', KEYS[1], '1', 'EX', slow) end
return 0`)

// Limiter enforces slowmode and the send rate window with one Lua call (fail-open).
type Limiter struct {
	Client *redis.Client
	Send   SendPolicy
}

// AllowSend implements ports.SendLimiter.
func (l *Limiter) AllowSend(ctx context.Context, channelID, userID uuid.UUID, slowmodeSeconds *int) error {
	if l == nil || l.Client == nil {
		return nil
	}
	p := l.Send.orDefault()
	slow := 0
	if slowmodeSeconds != nil && *slowmodeSeconds > 0 {
		slow = *slowmodeSeconds
	}
	slowKey, rateKey := sendKeys(channelID, userID)
	res, err := sendScript.Run(ctx, l.Client, []string{slowKey, rateKey},
		slow, p.Limit, p.Window.Milliseconds()).Int()
	if err != nil {
		obs.Logf(ctx, "redisx: send limit script failed (fail-open): %v", err)
		return nil
	}
	switch res {
	case 1:
		return apperrors.ErrSlowmode
	case 2:
		return apperrors.ErrRateLimited
	default:
		return nil
	}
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
		obs.Logf(ctx, "redisx: rate-limit pipeline failed (fail-open): %v", err)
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
	Send SendPolicy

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

// AllowSend mirrors sendScript in memory.
func (m *MemoryLimiter) AllowSend(_ context.Context, channelID, userID uuid.UUID, slowmodeSeconds *int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.keys == nil {
		m.keys = map[string]time.Time{}
	}
	if m.windows == nil {
		m.windows = map[string]memWindow{}
	}
	now := time.Now()
	slowKey, rateKey := sendKeys(channelID, userID)
	slow := slowmodeSeconds != nil && *slowmodeSeconds > 0
	if exp, ok := m.keys[slowKey]; slow && ok && now.Before(exp) {
		return apperrors.ErrSlowmode
	}
	p := m.Send.orDefault()
	w := m.windows[rateKey]
	if now.After(w.reset) {
		w = memWindow{reset: now.Add(p.Window)}
	}
	w.count++
	m.windows[rateKey] = w
	if w.count > p.Limit {
		return apperrors.ErrRateLimited
	}
	if slow {
		m.keys[slowKey] = now.Add(time.Duration(*slowmodeSeconds) * time.Second)
	}
	return nil
}
