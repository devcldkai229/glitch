package integration_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/commerce/internal/relay"
)

type downPublisher struct{}

func (downPublisher) Publish(context.Context, string, []byte) error { return errors.New("redis down") }

// TestOutboxDeadLetters (GL-ADR-049): an event the relay cannot deliver is
// retried with backoff, becomes a dead letter after MaxAttempts (never due
// again, counted by Observe), and Replay puts it back with a fresh budget so
// a healthy relay delivers it.
func TestOutboxDeadLetters(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	id, bid := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `INSERT INTO commerce.outbox_events (event_id, aggregate_type, aggregate_id, event_type, occurred_at, payload)
		VALUES ($1, 'live_goal', $2, 'live.goal_changed', now(), jsonb_build_object('broadcast_id', $2::uuid))`, id, bid); err != nil {
		t.Fatal(err)
	}
	down := &relay.Relay{Pool: pool, Publisher: downPublisher{}}
	for i := 0; i < relay.MaxAttempts; i++ {
		if _, err := down.ProcessOnce(ctx); err != nil {
			t.Fatal(err)
		}
		// Skip the backoff wait.
		_, _ = pool.Exec(ctx, `UPDATE commerce.outbox_events SET next_attempt_at = now() WHERE event_id = $1 AND failure_code = 'publish_failed'`, id)
	}
	var code string
	var attempts int
	if err := pool.QueryRow(ctx, `SELECT failure_code, attempts FROM commerce.outbox_events WHERE event_id = $1`, id).Scan(&code, &attempts); err != nil {
		t.Fatal(err)
	}
	if code != "dead_letter" || attempts != relay.MaxAttempts {
		t.Fatalf("dead letter after %d attempts: %s %d", relay.MaxAttempts, code, attempts)
	}
	if n, _ := down.ProcessOnce(ctx); n != 0 {
		t.Fatal("a dead letter is never due")
	}
	if err := down.Observe(ctx); err != nil {
		t.Fatal(err)
	}
	dl, err := relay.DeadLetters(ctx, pool, 10)
	if err != nil || len(dl) != 1 || dl[0].EventID != id || dl[0].EventType != "live.goal_changed" {
		t.Fatalf("listed: %+v %v", dl, err)
	}
	if n, err := relay.Replay(ctx, pool, nil); err != nil || n != 1 {
		t.Fatalf("replay all: %d %v", n, err)
	}
	pub := &frames{}
	up := &relay.Relay{Pool: pool, Publisher: pub}
	if n, err := up.ProcessOnce(ctx); err != nil || n != 1 || len(pub.got) != 1 {
		t.Fatalf("replayed event delivered: %d %v %v", n, err, pub.got)
	}
	var delivered bool
	_ = pool.QueryRow(ctx, `SELECT published_at IS NOT NULL FROM commerce.outbox_events WHERE event_id = $1`, id).Scan(&delivered)
	if !delivered {
		t.Fatal("delivered after replay")
	}
}
