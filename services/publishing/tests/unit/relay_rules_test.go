package unit_test

import (
	"context"
	"errors"
	"testing"

	app "github.com/devcldkai229/glitch/services/publishing/internal/application/glints"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
)

func (u *fakeUsers) FollowingIDs(_ context.Context, viewer uuid.UUID) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for k, v := range u.following {
		if v && k[0] == viewer {
			out = append(out, k[1])
		}
	}
	return out, nil
}

func (f *fakeStore) CreateGlint(_ context.Context, n ports.NewGlint) (glint.Glint, error) {
	g := glint.Glint{ID: n.ID, AuthorID: n.AuthorID, Origin: n.Origin, CommunityID: n.CommunityID, ChannelID: n.ChannelID,
		Format: n.Format, Caption: n.Caption, Audience: n.Audience, State: glint.StateDraft, ModerationState: "NONE",
		ParentID: n.ParentID, RootID: n.RootID, RelayKind: n.RelayKind, RelayDepth: n.RelayDepth,
		AllowRelay: n.AllowRelay, AllowRemix: n.AllowRemix, CTAType: n.CTAType, CTATarget: n.CTATarget, Version: 1,
		CreatedAt: n.Now, UpdatedAt: n.Now}
	f.glints[g.ID] = g
	return g, nil
}

func (f *fakeStore) ListByAuthors(_ context.Context, authors []uuid.UUID, q ports.ListQuery) ([]uuid.UUID, error) {
	want := map[uuid.UUID]bool{}
	for _, a := range authors {
		want[a] = true
	}
	var out []uuid.UUID
	for id, g := range f.glints {
		if want[g.AuthorID] && g.Origin == glint.OriginPersonal && g.State == glint.StatePublished && len(out) < q.Limit {
			out = append(out, id)
		}
	}
	return out, nil
}

func as(sub string) app.Principal { return app.Principal{Issuer: "i", Subject: sub} }

func relayIn(sub string, parent uuid.UUID, kind string) app.CreateInput {
	return app.CreateInput{Principal: as(sub), Origin: glint.OriginPersonal, Format: glint.FormatText, Caption: "answer",
		Audience: glint.AudiencePublic, ParentID: &parent, RelayKind: kind}
}

func (w *world) setFlags(id uuid.UUID, relay, remix bool) {
	g := w.store.glints[id]
	g.AllowRelay, g.AllowRemix = relay, remix
	w.store.glints[id] = g
}

func TestRelay_CreateRules(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	parent := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)

	if _, err := w.svc.Create(ctx, relayIn("viewer", parent, "")); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("relay without allow_relay: %v", err)
	}
	w.setFlags(parent, true, false)
	v, err := w.svc.Create(ctx, relayIn("viewer", parent, ""))
	if err != nil || v.Glint.ParentID == nil || *v.Glint.ParentID != parent || *v.Glint.RootID != parent || v.Glint.RelayDepth != 1 {
		t.Fatalf("relay: %+v %v", v.Glint, err)
	}
	if _, err := w.svc.Create(ctx, relayIn("viewer", parent, glint.RelayKindRemix)); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("remix without allow_remix: %v", err)
	}
	if _, err := w.svc.Create(ctx, relayIn("viewer", parent, "QUOTE")); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("unknown kind: %v", err)
	}
	// The author may always relay their own Glint.
	w.setFlags(parent, false, false)
	if _, err := w.svc.Create(ctx, relayIn("author", parent, glint.RelayKindRemix)); err != nil {
		t.Fatalf("own remix: %v", err)
	}
	// An invisible parent is not found (never forbidden: existence stays hidden).
	private := w.add(glint.OriginPersonal, glint.AudienceOnlyMe, glint.StatePublished, nil, nil)
	w.setFlags(private, true, true)
	if _, err := w.svc.Create(ctx, relayIn("viewer", private, "")); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("invisible parent: %v", err)
	}
	// Depth: a parent at MaxRelayDepth cannot be answered.
	deep := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)
	g := w.store.glints[deep]
	root := parent
	g.ParentID, g.RootID, g.RelayDepth, g.AllowRelay = &parent, &root, glint.MaxRelayDepth, true
	k := glint.RelayKindRelay
	g.RelayKind = &k
	w.store.glints[deep] = g
	if _, err := w.svc.Create(ctx, relayIn("viewer", deep, "")); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("too deep: %v", err)
	}
}

// A remix carries the parent's media: it is hidden when the viewer cannot see
// the parent or its author withdrew allow_remix; a plain relay is not.
func TestRelay_RemixGate(t *testing.T) {
	t.Parallel()
	w := newWorld()
	parent := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)
	w.setFlags(parent, true, true)
	other := uuid.Must(uuid.NewV7())
	mk := func(kind string) uuid.UUID {
		id := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)
		g := w.store.glints[id]
		g.AuthorID, g.ParentID, g.RootID, g.RelayKind, g.RelayDepth = other, &parent, &parent, &kind, 1
		w.store.glints[id] = g
		return id
	}
	remix, relay := mk(glint.RelayKindRemix), mk(glint.RelayKindRelay)
	if !w.sees(t, remix) || !w.sees(t, relay) {
		t.Fatal("both visible while the parent allows remixes")
	}
	v, err := w.svc.Get(context.Background(), as("viewer"), relay)
	if err != nil || v.Parent == nil || v.Parent.Glint.ID != parent || v.ParentUnavailable {
		t.Fatalf("relay embeds a visible parent: %v", err)
	}
	w.setFlags(parent, true, false)
	if w.sees(t, remix) || !w.sees(t, relay) {
		t.Fatal("withdrawn remix grant hides only the remix")
	}
	w.setFlags(parent, true, true)
	p := w.store.glints[parent]
	p.Audience = glint.AudienceOnlyMe
	w.store.glints[parent] = p
	if w.sees(t, remix) {
		t.Fatal("a parent the viewer cannot see hides the remix")
	}
	v, err = w.svc.Get(context.Background(), as("viewer"), relay)
	if err != nil || v.Parent != nil || !v.ParentUnavailable {
		t.Fatalf("relay of a hidden parent shows no parent metadata: %v", err)
	}
}

func TestFollowingFlow(t *testing.T) {
	t.Parallel()
	w := newWorld()
	followersOnly := w.add(glint.OriginPersonal, glint.AudienceFollowers, glint.StatePublished, nil, nil)
	in := app.ListInput{Principal: as("viewer"), Limit: 10}
	pg, err := w.svc.Following(context.Background(), in)
	if err != nil || len(pg.Items) != 0 {
		t.Fatalf("no follows → empty: %v %d", err, len(pg.Items))
	}
	w.users.following[[2]uuid.UUID{w.viewer, w.author}] = true
	pg, err = w.svc.Following(context.Background(), in)
	if err != nil || len(pg.Items) != 1 || pg.Items[0].Glint.ID != followersOnly {
		t.Fatalf("follower sees FOLLOWERS Glint: %v %d", err, len(pg.Items))
	}
	w.users.blocked[pair(w.viewer, w.author)] = true
	if pg, _ = w.svc.Following(context.Background(), in); len(pg.Items) != 0 {
		t.Fatal("a block wins over a follow")
	}
}

func TestDropIn_Rules(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ctx := context.Background()
	room := w.channel
	personal := app.CreateInput{Principal: as("author"), Origin: glint.OriginPersonal, Format: glint.FormatText, Caption: "come",
		Audience: glint.AudiencePublic, CTAType: glint.CTAVoice, CTATarget: &room}
	if _, err := w.svc.Create(ctx, personal); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("personal Glint cannot point into a community: %v", err)
	}
	live := personal
	live.Origin, live.CommunityID, live.Audience, live.CTAType = glint.OriginCommunity, &w.community, glint.AudienceMembers, glint.CTABroadcast
	w.comm.members[[2]uuid.UUID{w.author, w.community}] = true
	if _, err := w.svc.Create(ctx, live); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("broadcast CTA arrives with Live: %v", err)
	}
}
