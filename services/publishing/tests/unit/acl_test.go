package unit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	app "github.com/devcldkai229/glitch/services/publishing/internal/application/glints"
	"github.com/devcldkai229/glitch/services/publishing/internal/domain/glint"
	"github.com/devcldkai229/glitch/services/publishing/internal/ports"
	"github.com/google/uuid"
)

// fakeStore embeds ports.Store: only the reads the ACL path uses exist.
type fakeStore struct {
	ports.Store
	glints map[uuid.UUID]glint.Glint
}

func (f *fakeStore) GetGlints(_ context.Context, ids []uuid.UUID) ([]glint.Glint, error) {
	var out []glint.Glint
	for _, id := range ids {
		if g, ok := f.glints[id]; ok {
			out = append(out, g)
		}
	}
	return out, nil
}
func (f *fakeStore) GetGlint(_ context.Context, id uuid.UUID) (glint.Glint, error) {
	if g, ok := f.glints[id]; ok {
		return g, nil
	}
	return glint.Glint{}, ports.ErrNotFound
}
func (f *fakeStore) MyReactions(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID][]string, error) {
	return map[uuid.UUID][]string{}, nil
}
func (f *fakeStore) MyBookmarks(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]bool, error) {
	return map[uuid.UUID]bool{}, nil
}
func (f *fakeStore) MyVotes(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]int, error) {
	return map[uuid.UUID]int{}, nil
}
func (f *fakeStore) SetReaction(context.Context, uuid.UUID, uuid.UUID, string, bool) (int64, error) {
	return 1, nil
}

type fakeUsers struct {
	ids       map[string]uuid.UUID
	inactive  map[string]bool
	blocked   map[[2]uuid.UUID]bool // unordered pair
	following map[[2]uuid.UUID]bool // viewer, author
	friends   map[[2]uuid.UUID]bool
	down      bool
}

func pair(a, b uuid.UUID) [2]uuid.UUID {
	if a.String() < b.String() {
		return [2]uuid.UUID{a, b}
	}
	return [2]uuid.UUID{b, a}
}

func (u *fakeUsers) Resolve(_ context.Context, _, sub string) (uuid.UUID, error) {
	if u.inactive[sub] {
		return uuid.Nil, ports.ErrInactive
	}
	return u.ids[sub], nil
}
func (u *fakeUsers) Blocked(_ context.Context, actor uuid.UUID, users []uuid.UUID) (map[uuid.UUID]bool, error) {
	if u.down {
		return nil, ports.ErrUnavailable
	}
	out := map[uuid.UUID]bool{}
	for _, x := range users {
		if u.blocked[pair(actor, x)] {
			out[x] = true
		}
	}
	return out, nil
}
func (u *fakeUsers) Following(_ context.Context, viewer uuid.UUID, authors []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, a := range authors {
		if u.following[[2]uuid.UUID{viewer, a}] {
			out[a] = true
		}
	}
	return out, nil
}
func (u *fakeUsers) Friends(_ context.Context, a, b uuid.UUID) (bool, error) {
	return u.friends[pair(a, b)], nil
}

type fakeCommunities struct {
	members  map[[2]uuid.UUID]bool // user, community
	channels map[[2]uuid.UUID]bool // user, channel
	channelC map[uuid.UUID]uuid.UUID
	public   map[uuid.UUID]bool
	down     bool
}

func (c *fakeCommunities) Channels(_ context.Context, user uuid.UUID, chs []uuid.UUID, _ []string) (map[uuid.UUID]ports.ChannelDecision, error) {
	if c.down {
		return nil, ports.ErrUnavailable
	}
	out := map[uuid.UUID]ports.ChannelDecision{}
	for _, ch := range chs {
		out[ch] = ports.ChannelDecision{Allowed: c.channels[[2]uuid.UUID{user, ch}], CommunityID: c.channelC[ch]}
	}
	return out, nil
}
func (c *fakeCommunities) Community(_ context.Context, user, community uuid.UUID, _ []string) (bool, error) {
	return c.members[[2]uuid.UUID{user, community}], nil
}
func (c *fakeCommunities) Readable(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}
func (c *fakeCommunities) Public(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		out[id] = c.public[id]
	}
	return out, nil
}

type world struct {
	svc                      *app.Service
	store                    *fakeStore
	users                    *fakeUsers
	comm                     *fakeCommunities
	author, viewer           uuid.UUID
	community, privCommunity uuid.UUID
	channel, privChannel     uuid.UUID
}

func newWorld() *world {
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	w := &world{author: id(), viewer: id(), community: id(), privCommunity: id(), channel: id(), privChannel: id()}
	w.store = &fakeStore{glints: map[uuid.UUID]glint.Glint{}}
	w.users = &fakeUsers{ids: map[string]uuid.UUID{"author": w.author, "viewer": w.viewer}, inactive: map[string]bool{},
		blocked: map[[2]uuid.UUID]bool{}, following: map[[2]uuid.UUID]bool{}, friends: map[[2]uuid.UUID]bool{}}
	w.comm = &fakeCommunities{members: map[[2]uuid.UUID]bool{}, channels: map[[2]uuid.UUID]bool{},
		channelC: map[uuid.UUID]uuid.UUID{w.channel: w.community, w.privChannel: w.community},
		public:   map[uuid.UUID]bool{w.community: true}}
	w.svc = &app.Service{Store: w.store, Users: w.users, Communities: w.comm}
	return w
}

func (w *world) add(origin, audience, state string, community, channel *uuid.UUID) uuid.UUID {
	now := time.Now().UTC()
	g := glint.Glint{ID: uuid.Must(uuid.NewV7()), AuthorID: w.author, Origin: origin, Audience: audience, State: state,
		CommunityID: community, ChannelID: channel, Format: glint.FormatText, Caption: "hello", ModerationState: "NONE",
		CreatedAt: now, UpdatedAt: now, Version: 1}
	if state == glint.StatePublished {
		g.PublishedAt = &now
	}
	w.store.glints[g.ID] = g
	return g.ID
}

func (w *world) sees(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	_, err := w.svc.Get(context.Background(), app.Principal{Issuer: "i", Subject: "viewer"}, id)
	if err != nil && !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("get: %v", err)
	}
	return err == nil
}

func TestACL_Personal(t *testing.T) {
	t.Parallel()
	w := newWorld()
	pub := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StatePublished, nil, nil)
	onlyMe := w.add(glint.OriginPersonal, glint.AudienceOnlyMe, glint.StatePublished, nil, nil)
	followers := w.add(glint.OriginPersonal, glint.AudienceFollowers, glint.StatePublished, nil, nil)
	friends := w.add(glint.OriginPersonal, glint.AudienceFriends, glint.StatePublished, nil, nil)
	draft := w.add(glint.OriginPersonal, glint.AudiencePublic, glint.StateDraft, nil, nil)

	if !w.sees(t, pub) || w.sees(t, onlyMe) || w.sees(t, followers) || w.sees(t, friends) || w.sees(t, draft) {
		t.Fatal("stranger: only the published PUBLIC Glint is visible")
	}
	w.users.following[[2]uuid.UUID{w.viewer, w.author}] = true
	if !w.sees(t, followers) || w.sees(t, friends) {
		t.Fatal("follower sees FOLLOWERS, not FRIENDS")
	}
	w.users.friends[pair(w.viewer, w.author)] = true
	if !w.sees(t, friends) || w.sees(t, onlyMe) {
		t.Fatal("friend sees FRIENDS, never ONLY_ME")
	}
	// A block (either direction) hides everything, even PUBLIC.
	w.users.blocked[pair(w.viewer, w.author)] = true
	if w.sees(t, pub) || w.sees(t, followers) {
		t.Fatal("a block must hide every Glint of the author")
	}
	// The author always sees their own drafts.
	if _, err := w.svc.Get(context.Background(), app.Principal{Issuer: "i", Subject: "author"}, draft); err != nil {
		t.Fatalf("author draft: %v", err)
	}
}

func TestACL_CommunityAndChannel(t *testing.T) {
	t.Parallel()
	w := newWorld()
	members := w.add(glint.OriginCommunity, glint.AudienceMembers, glint.StatePublished, &w.community, nil)
	public := w.add(glint.OriginCommunity, glint.AudiencePublic, glint.StatePublished, &w.community, nil)
	privPublic := w.add(glint.OriginCommunity, glint.AudiencePublic, glint.StatePublished, &w.privCommunity, nil)
	ch := w.add(glint.OriginChannel, glint.AudienceChannel, glint.StatePublished, &w.community, &w.channel)
	priv := w.add(glint.OriginChannel, glint.AudienceChannel, glint.StatePublished, &w.community, &w.privChannel)

	if w.sees(t, members) || !w.sees(t, public) || w.sees(t, privPublic) || w.sees(t, ch) {
		t.Fatal("non-member: only PUBLIC of a PUBLIC community; a PUBLIC Glint in a private community stays hidden")
	}
	w.comm.members[[2]uuid.UUID{w.viewer, w.community}] = true
	w.comm.channels[[2]uuid.UUID{w.viewer, w.channel}] = true
	if !w.sees(t, members) || !w.sees(t, ch) || w.sees(t, priv) {
		t.Fatal("member: MEMBERS and readable channel; never a channel without VIEW_CHANNEL")
	}
	// A channel moved to another community no longer matches the Glint's origin.
	w.comm.channelC[w.channel] = uuid.Must(uuid.NewV7())
	if w.sees(t, ch) {
		t.Fatal("a channel that left the Glint's community must not expose it")
	}
}

func TestACL_FailClosedAndInactive(t *testing.T) {
	t.Parallel()
	w := newWorld()
	ch := w.add(glint.OriginChannel, glint.AudienceChannel, glint.StatePublished, &w.community, &w.channel)
	w.comm.channels[[2]uuid.UUID{w.viewer, w.channel}] = true
	w.comm.down = true
	if _, err := w.svc.Get(context.Background(), app.Principal{Issuer: "i", Subject: "viewer"}, ch); !errors.Is(err, app.ErrUnavailable) {
		t.Fatalf("Community down must fail closed, got %v", err)
	}
	w.comm.down = false
	w.users.down = true
	if _, err := w.svc.Get(context.Background(), app.Principal{Issuer: "i", Subject: "viewer"}, ch); !errors.Is(err, app.ErrUnavailable) {
		t.Fatalf("Identity down must fail closed, got %v", err)
	}
	w.users.down = false
	w.users.inactive["viewer"] = true
	if _, err := w.svc.Get(context.Background(), app.Principal{Issuer: "i", Subject: "viewer"}, ch); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("inactive account: %v", err)
	}
}

func TestACL_ReactRequiresVisibility(t *testing.T) {
	t.Parallel()
	w := newWorld()
	hidden := w.add(glint.OriginPersonal, glint.AudienceOnlyMe, glint.StatePublished, nil, nil)
	if _, err := w.svc.React(context.Background(), app.Principal{Issuer: "i", Subject: "viewer"}, hidden, "like", true); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("reacting to an invisible Glint must look like not found, got %v", err)
	}
	if _, err := w.svc.React(context.Background(), app.Principal{Issuer: "i", Subject: "viewer"}, hidden, "<script>", true); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("unknown reaction key: %v", err)
	}
}

func TestDomainRules(t *testing.T) {
	t.Parallel()
	if glint.AudienceAllowed(glint.OriginChannel, glint.AudiencePublic) || !glint.AudienceAllowed(glint.OriginCommunity, glint.AudienceMembers) {
		t.Fatal("audience per origin")
	}
	if glint.CheckMedia(glint.FormatGallery, []string{glint.KindImage}) == nil ||
		glint.CheckMedia(glint.FormatVideo, []string{glint.KindVideo}) != nil ||
		glint.CheckMedia(glint.FormatAudio, []string{glint.KindAudio, glint.KindImage}) != nil ||
		glint.CheckMedia(glint.FormatText, []string{glint.KindImage}) == nil {
		t.Fatal("media shape per format")
	}
	if _, err := glint.NormalizeTopics([]string{"#Robotics", "robotics", "ai"}); err != nil {
		t.Fatal(err)
	}
	if _, err := glint.NormalizeTopics([]string{"bad topic!"}); err == nil {
		t.Fatal("topic with spaces accepted")
	}
	if glint.CheckPoll(glint.FormatPoll, []string{"only one"}) == nil || glint.CheckPoll(glint.FormatText, []string{"a", "b"}) == nil {
		t.Fatal("poll options")
	}
	now := time.Now()
	soon, far := now.Add(30*time.Minute), now.Add(100*time.Hour)
	if glint.CheckExpiry(&soon, now) == nil || glint.CheckExpiry(&far, now) == nil {
		t.Fatal("signal expiry bounds")
	}
}
