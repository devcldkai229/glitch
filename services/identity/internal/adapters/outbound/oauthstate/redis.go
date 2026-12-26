// Package oauthstate stores short-lived OAuth records in Redis; Take uses
// GETDEL so a state or one-time code works exactly once.
package oauthstate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/ports"
	"github.com/redis/go-redis/v9"
)

// Redis implements ports.OAuthStore.
type Redis struct {
	Client redis.UniversalClient
}

var _ ports.OAuthStore = (*Redis)(nil)

func key(kind, k string) string { return "identity:oauth:" + kind + ":" + k }

// Put stores value for ttl.
func (r *Redis) Put(ctx context.Context, kind, k string, value []byte, ttl time.Duration) error {
	if err := r.Client.Set(ctx, key(kind, k), value, ttl).Err(); err != nil {
		return fmt.Errorf("oauthstate: set: %w", err)
	}
	return nil
}

// Take returns and deletes the value; ports.ErrOAuthNotFound when absent.
func (r *Redis) Take(ctx context.Context, kind, k string) ([]byte, error) {
	v, err := r.Client.GetDel(ctx, key(kind, k)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ports.ErrOAuthNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("oauthstate: getdel: %w", err)
	}
	return v, nil
}
