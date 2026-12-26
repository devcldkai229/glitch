package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/publishing/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/devcldkai229/glitch/services/publishing/internal/relay"
)

type recorder struct {
	got []relay.Envelope
	err error
}

func (r *recorder) Publish(_ context.Context, env relay.Envelope) error {
	if r.err != nil {
		return r.err
	}
	r.got = append(r.got, env)
	return nil
}

// TestRelayAndEngagement: outbox rows are published once and marked; a failed
// publish is retried later with backoff; engagement is announced only when
// the counters changed since the last announcement.
func TestRelayAndEngagement(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	s := &postgres.Store{Pool: pool}
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	author, fan := id(), id()
	now := time.Now().UTC().Truncate(time.Microsecond)

	g, err := s.CreateGlint(ctx, ports.NewGlint{ID: id(), AuthorID: author, Origin: glint.OriginPersonal, Format: glint.FormatText,
		Caption: "hi", Audience: glint.AudiencePublic, Discoverable: true, AllowComments: true, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if g, err = s.RequestPublish(ctx, g.ID, g.Version, now); err != nil || g.State != glint.StatePublished {
		t.Fatalf("publish: %s %v", g.State, err)
	}

	// A failing publisher leaves the row unpublished and pushes it into the future.
	bad := &relay.Relay{Pool: pool, Publisher: &recorder{err: errors.New("sns down")}}
	if n, err := bad.ProcessOnce(ctx); err != nil || n == 0 {
		t.Fatalf("failed batch: %d %v", n, err)
	}
	var unpublished int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM publishing.outbox_events WHERE published_at IS NULL AND next_attempt_at > now()`).Scan(&unpublished)
	if unpublished == 0 {
		t.Fatal("failed rows must back off")
	}
	if n, _ := bad.ProcessOnce(ctx); n != 0 {
		t.Fatal("backed-off rows are not due yet")
	}
	_, _ = pool.Exec(ctx, `UPDATE publishing.outbox_events SET next_attempt_at = now() - interval '1 second'`)

	rec := &recorder{}
	good := &relay.Relay{Pool: pool, Publisher: rec}
	good.Drain(ctx)
	if len(rec.got) == 0 {
		t.Fatal("nothing published")
	}
	var sawPublished bool
	for _, e := range rec.got {
		if e.EventType == "glint.published" && e.AggregateID == g.ID.String() {
			sawPublished = true
		}
	}
	if !sawPublished {
		t.Fatal("glint.published missing")
	}
	before := len(rec.got)
	good.Drain(ctx)
	if len(rec.got) != before {
		t.Fatal("a published row must not be sent again")
	}

	// Engagement: first scan announces the new Glint, an unchanged one is quiet,
	// a reaction makes it announce again.
	if n, err := relay.EmitEngagement(ctx, pool, now); err != nil || n != 1 {
		t.Fatalf("first engagement: %d %v", n, err)
	}
	if n, _ := relay.EmitEngagement(ctx, pool, now.Add(time.Minute)); n != 0 {
		t.Fatalf("unchanged must be quiet: %d", n)
	}
	if _, err := s.SetReaction(ctx, g.ID, fan, "like", true); err != nil {
		t.Fatal(err)
	}
	if n, _ := relay.EmitEngagement(ctx, pool, now.Add(2*time.Minute)); n != 1 {
		t.Fatalf("changed must announce: %d", n)
	}
	good.Drain(ctx)
	var engaged int
	for _, e := range rec.got[before:] {
		if e.EventType == "glint.engagement" {
			engaged++
		}
	}
	if engaged != 2 {
		t.Fatalf("want 2 glint.engagement events, got %d", engaged)
	}
}
