package unit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	app "github.com/devcldkai229/glitch/services/publishing/internal/application/glints"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/devcldkai229/glitch/services/publishing/internal/relay"
	"github.com/google/uuid"
)

func (f *fakeStore) Hidden(context.Context, uuid.UUID) (map[uuid.UUID]bool, map[uuid.UUID]bool, error) {
	return map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, nil
}

// ListDiscoverable returns every PUBLISHED Glint (newest-first is not needed here).
func (f *fakeStore) ListDiscoverable(_ context.Context, q ports.ListQuery) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for id, g := range f.glints {
		if g.State == glint.StatePublished && len(out) < q.Limit {
			out = append(out, id)
		}
	}
	return out, nil
}

type fakeDiscovery struct {
	ids []uuid.UUID
	err error
}

func (d fakeDiscovery) TrendingGlints(context.Context, int) ([]uuid.UUID, error) { return d.ids, d.err }

func viewer() app.ListInput {
	return app.ListInput{Principal: app.Principal{Issuer: "i", Subject: "viewer"}, Limit: 10}
}

// Discovery ranks, Publishing decides: an id the viewer may not see is dropped
// even when the ranker returns it, and the order of the rest is kept.
func TestTrending_RecheckedAgainstViewer(t *testing.T) {
	t.Parallel()
	w := newWorld()
	a := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)
	hidden := w.add(glint.OriginPersonal, glint.AudienceOnlyMe, glint.StatePublished, nil, nil)
	priv := w.add(glint.OriginChannel, glint.AudienceChannel, glint.StatePublished, &w.community, &w.privChannel)
	b := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)
	w.svc.Discovery = fakeDiscovery{ids: []uuid.UUID{b, hidden, priv, a, uuid.Must(uuid.NewV7())}}

	pg, err := w.svc.Trending(context.Background(), viewer())
	if err != nil {
		t.Fatal(err)
	}
	if len(pg.Items) != 2 || pg.Items[0].Glint.ID != b || pg.Items[1].Glint.ID != a {
		t.Fatalf("want [b a], got %d items", len(pg.Items))
	}
	if pg.NextCursor != "" {
		t.Fatal("trending is one page")
	}
	// A block hides the author's Glints from the ranked list too.
	w.users.blocked[pair(w.viewer, w.author)] = true
	pg, err = w.svc.Trending(context.Background(), viewer())
	if err != nil || len(pg.Items) != 0 {
		t.Fatalf("blocked author must vanish: %v %d", err, len(pg.Items))
	}
}

// The ranker being down (or empty) never blanks the Flow.
func TestTrending_FallsBackToLatest(t *testing.T) {
	t.Parallel()
	w := newWorld()
	a := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)
	for _, d := range []fakeDiscovery{{err: errors.New("down")}, {}} {
		w.svc.Discovery = d
		pg, err := w.svc.Trending(context.Background(), viewer())
		if err != nil || len(pg.Items) != 1 || pg.Items[0].Glint.ID != a {
			t.Fatalf("fallback: %v %d", err, len(pg.Items))
		}
	}
}

func TestRelay_EnvelopeAndBackoff(t *testing.T) {
	t.Parallel()
	cid := uuid.Must(uuid.NewV7())
	env := relay.BuildEnvelope(relay.Event{EventID: uuid.Must(uuid.NewV7()), EventType: "glint.published", SchemaVersion: 1,
		AggregateType: "glints", AggregateID: uuid.Must(uuid.NewV7()), Payload: []byte(`{"community_id":"` + cid.String() + `","channel_id":null}`)})
	if env.CommunityID != cid.String() || env.ChannelID != "" || env.EventType != "glint.published" {
		t.Fatalf("envelope: %+v", env)
	}
	if string(relay.BuildEnvelope(relay.Event{Payload: []byte("null")}).Payload) != "{}" {
		t.Fatal("null payload must become {}")
	}
	if relay.Backoff(0) != time.Second || relay.Backoff(8) != 256*time.Second || relay.Backoff(20) != relay.Backoff(8) {
		t.Fatal("backoff bounds")
	}
	for _, bad := range []string{"https://sns.ap-southeast-1.amazonaws.com", "http://localstack.example.com:4566", "::"} {
		if relay.ValidateLocalEndpoint(bad) == nil {
			t.Fatalf("%s must be refused", bad)
		}
	}
	if relay.ValidateLocalEndpoint("http://127.0.0.1:4566") != nil {
		t.Fatal("LocalStack must be accepted")
	}
}
