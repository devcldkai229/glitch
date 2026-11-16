package unit_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/redisx"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/relay"
	"github.com/google/uuid"
)

func TestBackoffDuration(t *testing.T) {
	t.Parallel()
	if d := relay.BackoffDuration(0); d != time.Second {
		t.Fatalf("attempts=0 got %v", d)
	}
	// 2^8 = 256s (< 5m cap); attempts above 8 still clamp exponent to 8.
	if d := relay.BackoffDuration(8); d != 256*time.Second {
		t.Fatalf("attempts=8 got %v want 256s", d)
	}
	if d := relay.BackoffDuration(99); d != 256*time.Second {
		t.Fatalf("attempts=99 got %v", d)
	}
}

func TestBuildEnvelopeMessageCreated(t *testing.T) {
	t.Parallel()
	ch := uuid.Must(uuid.NewV7())
	comm := uuid.Must(uuid.NewV7())
	agg := uuid.Must(uuid.NewV7())
	payload, _ := json.Marshal(map[string]any{
		"id": agg.String(), "channel_id": ch.String(), "community_id": comm.String(), "seq": 1,
	})
	env, redisCh, err := relay.BuildEnvelope(relay.Event{
		EventID: uuid.Must(uuid.NewV7()), AggregateType: "message", AggregateID: agg,
		EventType: "message.created", SchemaVersion: 1, OccurredAt: time.Now().UTC(), Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	if redisCh != "rt:ch:"+ch.String() {
		t.Fatalf("redis channel=%s", redisCh)
	}
	if env.ChannelID != ch.String() || env.CommunityID != comm.String() {
		t.Fatalf("env=%+v", env)
	}
}

func TestBuildEnvelopeMissingChannel(t *testing.T) {
	t.Parallel()
	_, _, err := relay.BuildEnvelope(relay.Event{
		EventID: uuid.Must(uuid.NewV7()), AggregateID: uuid.Must(uuid.NewV7()),
		EventType: "message.created", SchemaVersion: 1, OccurredAt: time.Now().UTC(),
		Payload: []byte(`{"id":"x"}`),
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestMemoryLimiterSlowmodeAndRate(t *testing.T) {
	t.Parallel()
	lim := redisx.NewMemoryLimiter()
	ch := uuid.Must(uuid.NewV7())
	user := uuid.Must(uuid.NewV7())
	slow := 60
	if err := lim.AllowSend(context.Background(), ch, user, &slow); err != nil {
		t.Fatal(err)
	}
	if err := lim.AllowSend(context.Background(), ch, user, &slow); err != apperrors.ErrSlowmode {
		t.Fatalf("want slowmode, got %v", err)
	}
}

func TestRecordingPublisher(t *testing.T) {
	t.Parallel()
	pub := &relay.RecordingPublisher{}
	env := relay.Envelope{EventID: "e1", EventType: "message.created", ChannelID: "c1"}
	if err := pub.Publish(context.Background(), "rt:ch:c1", env); err != nil {
		t.Fatal(err)
	}
	if len(pub.Calls) != 1 || pub.Calls[0].Channel != "rt:ch:c1" {
		t.Fatalf("calls=%+v", pub.Calls)
	}
}
