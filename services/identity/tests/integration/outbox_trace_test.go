package integration_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/follows"
	"github.com/devcldkai229/glitch/services/identity/internal/application/syncprofile"
)

// TestOutboxCarriesTrace (GL-ADR-051): an event written inside a request
// span stores that span's traceparent, so the relay continues the trace; an
// event written without a span stores none.
func TestOutboxCarriesTrace(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	_, profileRepo := migrateAndRepo(t, dsn)
	db := mustOpenDB(t, dsn)
	ctx := context.Background()
	const iss = "https://cognito-idp.example.com/pool"
	syncH := &syncprofile.Handler{Repo: profileRepo, Preferences: pgadapter.NewPreferenceRepo(db)}
	mk := func(sub, handle string) (uuid.UUID, follows.Principal) {
		p, err := syncH.Handle(ctx, syncprofile.Input{Issuer: iss, Subject: sub, PreferredHandle: handle})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(ctx, `UPDATE identity.user_profiles SET profile_visibility = 'PUBLIC' WHERE id = $1`, p.ID); err != nil {
			t.Fatal(err)
		}
		return p.ID, follows.Principal{Issuer: iss, Subject: sub}
	}
	_, a := mk("sub-ta", "traceaa")
	bID, _ := mk("sub-tb", "tracebb")
	cID, _ := mk("sub-tc", "tracecc")
	fol := &follows.FollowHandler{Deps: follows.Deps{Profiles: profileRepo, Follows: pgadapter.NewFollowRepo(db)}}

	tp := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	spanCtx, span := tp.Tracer("test").Start(ctx, "POST /v1/me/follows")
	want := "00-" + span.SpanContext().TraceID().String() + "-" + span.SpanContext().SpanID().String() + "-01"
	if _, err := fol.Handle(spanCtx, follows.FollowInput{Principal: a, TargetUserID: bID}); err != nil {
		t.Fatal(err)
	}
	span.End()
	if _, err := fol.Handle(ctx, follows.FollowInput{Principal: a, TargetUserID: cID}); err != nil {
		t.Fatal(err)
	}

	got := func(target uuid.UUID) *string {
		var s *string
		if err := db.Pool.QueryRow(ctx, `SELECT traceparent FROM identity.outbox_events WHERE aggregate_id = $1 ORDER BY created_at DESC LIMIT 1`, target).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := got(bID); s == nil || *s != want {
		t.Fatalf("event in a span stores its traceparent: got %v, want %s", s, want)
	}
	if s := got(cID); s != nil {
		t.Fatalf("event without a span stores none: %q", *s)
	}
}
