package redisx

import (
	"context"
	"fmt"
	"log"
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

// Ensure Limiter satisfies the port.
var _ ports.SendLimiter = (*Limiter)(nil)

// NoopLimiter always allows (Redis unset / tests).
type NoopLimiter struct{}

// AllowSend always succeeds.
func (NoopLimiter) AllowSend(context.Context, uuid.UUID, uuid.UUID, *int) error { return nil }

// MemoryLimiter is an in-process SET NX EX for unit tests.
type MemoryLimiter struct {
	keys map[string]time.Time
}

// NewMemoryLimiter constructs an empty MemoryLimiter.
func NewMemoryLimiter() *MemoryLimiter {
	return &MemoryLimiter{keys: map[string]time.Time{}}
}

// AllowSend mirrors Redis SET NX semantics in memory.
func (m *MemoryLimiter) AllowSend(_ context.Context, channelID, userID uuid.UUID, slowmodeSeconds *int) error {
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
