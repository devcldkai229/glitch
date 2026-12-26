package integration_test

import (
	"context"
	"errors"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/testenv"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func startRedis(t *testing.T) *redis.Client {
	t.Helper()
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "redis:7.4.2-alpine",
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor:   wait.ForLog("Ready to accept connections").WithStartupTimeout(60 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		testenv.Unavailable(t, "redis container", err)
	}
	t.Cleanup(func() { _ = c.Terminate(context.Background()) })
	host, err := c.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := c.MappedPort(ctx, "6379")
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: fmt.Sprintf("%s:%s", host, port.Port())})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

// TestSendLimiterScript runs the Lua send-limit script against real Redis:
// burst budget per (user, channel), window reset, slowmode precedence.
func TestSendLimiterScript(t *testing.T) {
	rdb := startRedis(t)
	ctx := context.Background()
	lim := &redisx.Limiter{Client: rdb, Send: redisx.SendPolicy{Limit: 3, Window: 400 * time.Millisecond}}
	user, ch, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	for i := 0; i < 3; i++ {
		if err := lim.AllowSend(ctx, ch, user, nil); err != nil {
			t.Fatalf("send %d: %v", i+1, err)
		}
	}
	if err := lim.AllowSend(ctx, ch, user, nil); !errors.Is(err, apperrors.ErrRateLimited) {
		t.Fatalf("4th send: want rate limited, got %v", err)
	}
	if err := lim.AllowSend(ctx, other, user, nil); err != nil {
		t.Fatalf("budget must be per channel: %v", err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := lim.AllowSend(ctx, ch, user, nil); err != nil {
		t.Fatalf("window must reset: %v", err)
	}

	// Slowmode: second send inside the slowmode interval is refused without
	// consuming the rate budget, and a refused send never re-arms slowmode.
	slowCh, slow := uuid.Must(uuid.NewV7()), 1
	if err := lim.AllowSend(ctx, slowCh, user, &slow); err != nil {
		t.Fatal(err)
	}
	if err := lim.AllowSend(ctx, slowCh, user, &slow); !errors.Is(err, apperrors.ErrSlowmode) {
		t.Fatalf("want slowmode, got %v", err)
	}
	ttl, err := rdb.PTTL(ctx, "slow:{"+slowCh.String()+":"+user.String()+"}").Result()
	if err != nil || ttl <= 0 || ttl > time.Second {
		t.Fatalf("slowmode key ttl=%v err=%v", ttl, err)
	}
	n, err := rdb.Get(ctx, "rl:send:{"+slowCh.String()+":"+user.String()+"}").Int()
	if err != nil || n != 1 {
		t.Fatalf("slowmode refusal must not consume budget: count=%d err=%v", n, err)
	}
}

// TestSendLimiterFailsOpen: a broken Redis never blocks sending (anti-spam, not security).
func TestSendLimiterFailsOpen(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 100 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	lim := &redisx.Limiter{Client: rdb}
	if err := lim.AllowSend(context.Background(), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), nil); err != nil {
		t.Fatalf("fail-open expected, got %v", err)
	}
}
