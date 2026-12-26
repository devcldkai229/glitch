package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	app "github.com/devcldkai229/glitch/services/cosmetics/internal/application/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/catalog"
	domain "github.com/devcldkai229/glitch/services/cosmetics/internal/domain/cosmetics"
	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
	"github.com/google/uuid"
)

func TestEmbeddedCatalogIsValid(t *testing.T) {
	t.Parallel()
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	items := 0
	for _, col := range c.Collections {
		items += len(col.Items)
	}
	if len(c.Collections) < 12 || items < 84 || len(c.Sets) != len(c.Collections) {
		t.Fatalf("catalog too small: %d collections, %d items, %d sets", len(c.Collections), items, len(c.Sets))
	}
	for _, s := range c.Sets {
		if len(s.Slots) != len(domain.SlotKind) {
			t.Fatalf("set %s fills %d slots", s.Slug, len(s.Slots))
		}
	}
	// Shields and domes do not compose with the packs; every entrance plays
	// its effect before the avatar and name appear.
	banned := map[string]bool{"pvfx/arcane/mana-shield": true, "pvfx/scifi/energy-shield": true, "pvfx/holy/shield-bubble": true, "pvfx/water/bubble-shield": true}
	for _, col := range c.Collections {
		for _, it := range col.Items {
			for _, k := range it.Render.AssetKeys() {
				if banned[strings.SplitN(k, "@", 2)[0]] {
					t.Errorf("%s uses %s", it.Slug, k)
				}
			}
			if it.Slot == domain.SlotEntrance && it.Render.Reveal != "effect_first" {
				t.Errorf("entrance %s reveals %q", it.Slug, it.Render.Reveal)
			}
		}
	}
}

func TestCatalogRejectsBadDocuments(t *testing.T) {
	t.Parallel()
	bad := []string{
		`{"schema":2}`,
		`{"schema":1,"collections":[{"slug":"a","items":[{"slug":"x","kind":"NAMEPLATE","slot":"avatar.frame","rarity":"RARE","render":{"asset":"pvfx/a/b"}}]}]}`,
		`{"schema":1,"collections":[{"slug":"a","items":[{"slug":"x","kind":"NAMEPLATE","slot":"nameplate.base","rarity":"RARE","render":{"asset":"https://evil/x.png"}}]}]}`,
		`{"schema":1,"collections":[{"slug":"a","items":[{"slug":"x","kind":"NAMEPLATE","slot":"nameplate.base","rarity":"MYTHIC","render":{"asset":"pvfx/a/b"}}]}]}`,
	}
	for _, b := range bad {
		if _, err := catalog.Parse([]byte(b)); err == nil {
			t.Fatalf("accepted %s", b)
		}
	}
}

func TestRenderSpecWhitelist(t *testing.T) {
	t.Parallel()
	ok := domain.RenderSpec{Asset: "pvfx/holy/halo-crown@void", Colors: []string{"#a1b2c3"}, Scale: 2}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []domain.RenderSpec{
		{Asset: "../etc/passwd"},
		{Asset: "pvfx/holy/halo-crown", Colors: []string{"red"}},
		{Asset: "pvfx/holy/halo-crown", Colors: []string{"#000000", "#111111", "#222222"}},
		{Asset: "pvfx/holy/halo-crown", Scale: 9},
		{Asset: "pvfx/holy/halo-crown", Opacity: 2},
	} {
		if s.Validate() == nil {
			t.Fatalf("accepted %+v", s)
		}
	}
}

func TestPlanAllOrNothing(t *testing.T) {
	t.Parallel()
	items := map[string]domain.Item{
		"halo":  {Slug: "halo", Kind: domain.KindAvatarDecoration, Slots: []string{"avatar.aura"}, Status: "PUBLISHED"},
		"plate": {Slug: "plate", Kind: domain.KindNameplate, Slots: []string{"nameplate.base"}, Status: "PUBLISHED"},
		"gone":  {Slug: "gone", Kind: domain.KindNameplate, Slots: []string{"nameplate.base"}, Status: "REVOKED"},
	}
	owned := map[string]bool{"halo": true, "gone": true}
	if _, err := domain.Plan([]domain.Change{{Slot: "avatar.aura", Item: "halo"}, {Slot: "profile.frame"}}, items, owned); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		changes []domain.Change
		want    error
	}{
		{[]domain.Change{{Slot: "avatar.aura", Item: "halo"}, {Slot: "nameplate.base", Item: "plate"}}, domain.ErrNotOwned},
		{[]domain.Change{{Slot: "avatar.frame", Item: "halo"}}, domain.ErrIncompatible},
		{[]domain.Change{{Slot: "nameplate.base", Item: "gone"}}, domain.ErrIncompatible},
		{[]domain.Change{{Slot: "hat", Item: "halo"}}, domain.ErrUnknownSlot},
		{[]domain.Change{{Slot: "avatar.aura", Item: "nope"}}, domain.ErrUnknownItem},
		{[]domain.Change{{Slot: "avatar.aura"}, {Slot: "avatar.aura", Item: "halo"}}, domain.ErrUnknownSlot},
	}
	for _, c := range cases {
		if _, err := domain.Plan(c.changes, items, owned); !errors.Is(err, c.want) {
			t.Fatalf("%v: got %v want %v", c.changes, err, c.want)
		}
	}
}

// --- fakes ---------------------------------------------------------------

type users struct{ id uuid.UUID }

func (u users) Resolve(context.Context, string, string) (uuid.UUID, error) { return u.id, nil }

type store struct {
	ports.Store
	loadout ports.Loadout
}

func (s *store) Loadout(context.Context, uuid.UUID) (ports.Loadout, error) { return s.loadout, nil }

type community struct {
	member  bool
	channel ports.ChannelInfo
	dm      bool
}

func (c community) IsMember(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return c.member, nil
}
func (c community) Channel(context.Context, uuid.UUID) (ports.ChannelInfo, error) {
	if c.dm {
		return ports.ChannelInfo{}, ports.ErrNotFound
	}
	return c.channel, nil
}

type messages struct{ m ports.MessageInfo }

func (m messages) Get(context.Context, uuid.UUID) (ports.MessageInfo, error) { return m.m, nil }

type effects struct {
	claimed   map[string]bool
	published []string
}

func (e *effects) Claim(_ context.Context, key string, _ time.Duration) (bool, error) {
	if e.claimed[key] {
		return false, nil
	}
	e.claimed[key] = true
	return true, nil
}

func (e *effects) Publish(_ context.Context, stream string, _ ports.Trigger) error {
	e.published = append(e.published, stream)
	return nil
}

func equippedWith(uid uuid.UUID, slots ...string) ports.Loadout {
	l := ports.Loadout{UserID: uid, Version: 3}
	for _, s := range slots {
		l.Slots = append(l.Slots, ports.Equipped{Slot: s, Item: "x", Revision: 1, Render: json.RawMessage(`{"asset":"pvfx/a/b"}`)})
	}
	return l
}

func TestEntranceRules(t *testing.T) {
	t.Parallel()
	uid, cid := uuid.New(), uuid.New()
	fx := &effects{claimed: map[string]bool{}}
	svc := &app.Service{Users: users{uid}, Store: &store{loadout: equippedWith(uid, domain.SlotEntrance)},
		Community: community{member: true}, Effects: fx}
	r, err := svc.Entrance(context.Background(), "iss", "sub", cid)
	if err != nil || !r.Played {
		t.Fatalf("first entrance: %+v %v", r, err)
	}
	r, _ = svc.Entrance(context.Background(), "iss", "sub", cid)
	if r.Played || r.Reason != "cooldown" {
		t.Fatalf("second entrance should be on cooldown: %+v", r)
	}
	if len(fx.published) != 1 || fx.published[0] != "rt:comm:"+cid.String() {
		t.Fatalf("published %v", fx.published)
	}

	outsider := &app.Service{Users: users{uid}, Store: &store{loadout: equippedWith(uid, domain.SlotEntrance)},
		Community: community{member: false}, Effects: &effects{claimed: map[string]bool{}}}
	if _, err := outsider.Entrance(context.Background(), "iss", "sub", cid); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("non-member: %v", err)
	}

	bare := &app.Service{Users: users{uid}, Store: &store{loadout: equippedWith(uid)},
		Community: community{member: true}, Effects: &effects{claimed: map[string]bool{}}}
	if r, _ := bare.Entrance(context.Background(), "iss", "sub", cid); r.Played || r.Reason != "no_item" {
		t.Fatalf("no item: %+v", r)
	}
}

func TestFirstMessageRules(t *testing.T) {
	t.Parallel()
	uid, ch, cid, mid := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	fresh := ports.MessageInfo{ID: mid, ChannelID: ch, AuthorID: uid, CreatedAt: now.Add(-5 * time.Second)}
	mk := func(m ports.MessageInfo, c community, fx *effects) *app.Service {
		return &app.Service{Users: users{uid}, Store: &store{loadout: equippedWith(uid, domain.SlotFirstMessage)},
			Community: c, Messages: messages{m}, Effects: fx, Now: func() time.Time { return now }}
	}
	okCommunity := community{channel: ports.ChannelInfo{CommunityID: cid, State: "ACTIVE"}}

	fx := &effects{claimed: map[string]bool{}}
	svc := mk(fresh, okCommunity, fx)
	if r, err := svc.FirstMessage(context.Background(), "i", "s", ch, mid); err != nil || !r.Played {
		t.Fatalf("first message: %+v %v", r, err)
	}
	if r, _ := svc.FirstMessage(context.Background(), "i", "s", ch, mid); r.Played {
		t.Fatal("second message in the same window must not play")
	}
	if len(fx.published) != 1 || fx.published[0] != "rt:ch:"+ch.String() {
		t.Fatalf("published %v", fx.published)
	}

	other := fresh
	other.AuthorID = uuid.New()
	old := fresh
	old.CreatedAt = now.Add(-10 * time.Minute)
	deleted := fresh
	deleted.Deleted = true
	for name, c := range map[string]struct {
		m  ports.MessageInfo
		cm community
	}{
		"someone else's message": {other, okCommunity},
		"old message":            {old, okCommunity},
		"deleted message":        {deleted, okCommunity},
		"direct message":         {fresh, community{dm: true}},
		"archived channel":       {fresh, community{channel: ports.ChannelInfo{CommunityID: cid, State: "ARCHIVED"}}},
	} {
		fx := &effects{claimed: map[string]bool{}}
		r, err := mk(c.m, c.cm, fx).FirstMessage(context.Background(), "i", "s", ch, mid)
		if err != nil || r.Played || len(fx.published) != 0 {
			t.Fatalf("%s: played=%v err=%v", name, r.Played, err)
		}
	}
}

type voiceAt struct {
	state ports.VoiceState
	err   error
}

func (v voiceAt) Active(context.Context, uuid.UUID) (ports.VoiceState, error) { return v.state, v.err }

// GL-ADR-036: joining a voice channel plays the entrance effect, only when
// Media confirms the caller is in that room, once per cooldown.
func TestVoiceJoinRules(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	uid, ch, comm := uuid.New(), uuid.New(), uuid.New()
	fx := &effects{claimed: map[string]bool{}}
	svc := &app.Service{Users: users{uid}, Store: &store{loadout: equippedWith(uid, domain.SlotEntrance)},
		Community: community{channel: ports.ChannelInfo{CommunityID: comm, Type: "VOICE", State: "ACTIVE"}}, Effects: fx,
		Voice: voiceAt{state: ports.VoiceState{Connected: true, ChannelID: ch, State: "CONNECTED"}}}
	r, err := svc.VoiceJoin(ctx, "iss", "sub", ch)
	if err != nil || !r.Played || len(fx.published) != 1 || fx.published[0] != "rt:comm:"+comm.String() {
		t.Fatalf("voice join: %+v %v %v", r, err, fx.published)
	}
	if r, _ := svc.VoiceJoin(ctx, "iss", "sub", ch); r.Played || r.Reason != "cooldown" {
		t.Fatalf("second join should be on cooldown: %+v", r)
	}
	// Claiming another room than the one Media sees: refused.
	if r, _ := svc.VoiceJoin(ctx, "iss", "sub", uuid.New()); r.Played || r.Reason != "not_eligible" {
		t.Fatalf("other room: %+v", r)
	}
	away := &app.Service{Users: users{uid}, Store: &store{loadout: equippedWith(uid, domain.SlotEntrance)},
		Community: community{}, Effects: &effects{claimed: map[string]bool{}}, Voice: voiceAt{}}
	if r, _ := away.VoiceJoin(ctx, "iss", "sub", ch); r.Played || r.Reason != "not_eligible" {
		t.Fatalf("not connected: %+v", r)
	}
	dm := &app.Service{Users: users{uid}, Store: &store{loadout: equippedWith(uid, domain.SlotEntrance)},
		Community: community{dm: true}, Effects: &effects{claimed: map[string]bool{}},
		Voice: voiceAt{state: ports.VoiceState{Connected: true, ChannelID: ch}}}
	if r, _ := dm.VoiceJoin(ctx, "iss", "sub", ch); r.Played {
		t.Fatalf("DM call played: %+v", r)
	}
	down := &app.Service{Users: users{uid}, Store: &store{loadout: equippedWith(uid, domain.SlotEntrance)},
		Community: community{}, Effects: &effects{claimed: map[string]bool{}}, Voice: voiceAt{err: errors.New("down")}}
	if _, err := down.VoiceJoin(ctx, "iss", "sub", ch); !errors.Is(err, app.ErrUnavailable) {
		t.Fatalf("media down must fail closed: %v", err)
	}
	bare := &app.Service{Users: users{uid}, Store: &store{loadout: equippedWith(uid)}, Community: community{},
		Effects: &effects{claimed: map[string]bool{}}, Voice: voiceAt{state: ports.VoiceState{Connected: true, ChannelID: ch}}}
	if r, _ := bare.VoiceJoin(ctx, "iss", "sub", ch); r.Played || r.Reason != "no_item" {
		t.Fatalf("no item: %+v", r)
	}
}
