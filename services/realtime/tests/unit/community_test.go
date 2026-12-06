package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/inbound/ws"
	"github.com/devcldkai229/glitch/services/realtime/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"
)

func communityEnvelope(t *testing.T, eventType string, communityID, userID uuid.UUID) []byte {
	t.Helper()
	payload := map[string]any{"community_id": communityID.String()}
	if userID != uuid.Nil {
		payload["user_id"] = userID.String()
	}
	b, err := json.Marshal(map[string]any{
		"event_id": uuid.Must(uuid.NewV7()).String(), "event_type": eventType, "schema_version": 1,
		"community_id": communityID.String(), "payload": payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func waitFrame(t *testing.T, c *hub.Client, op string) []byte {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case f := <-c.Send():
			if strings.Contains(string(f), `"op":"`+op+`"`) {
				return f
			}
		case <-deadline:
			t.Fatalf("no %s frame", op)
		}
	}
}

func TestParseCommunityName(t *testing.T) {
	t.Parallel()
	id := uuid.Must(uuid.NewV7())
	kind, got, ok := protocol.ParseName(protocol.CommunityChannelName(id))
	if !ok || kind != protocol.KindCommunity || got != id {
		t.Fatalf("parse: %v %v %v", kind, got, ok)
	}
	if _, _, ok := protocol.ParseName("rt:other:" + id.String()); ok {
		t.Fatal("unknown family accepted")
	}
}

func TestCommunityStreamRefCountAndFanOut(t *testing.T) {
	t.Parallel()
	ps := &fakePubSub{}
	h := hub.New(ps, hub.Options{})
	comm := uuid.Must(uuid.NewV7())
	a, b := register(t, h, uuid.Must(uuid.NewV7())), register(t, h, uuid.Must(uuid.NewV7()))
	for _, c := range []*hub.Client{a, b} {
		if err := h.SubscribeCommunities(context.Background(), c, []uuid.UUID{comm}); err != nil {
			t.Fatal(err)
		}
	}
	if s, _ := ps.countsWith(protocol.CommunityPrefix); s != 1 {
		t.Fatalf("one SUBSCRIBE per community per node, got %d", s)
	}
	h.Dispatch(protocol.CommunityChannelName(comm), communityEnvelope(t, "channel.created", comm, uuid.Nil))
	for _, c := range []*hub.Client{a, b} {
		if f := waitFrame(t, c, "ev"); !strings.Contains(string(f), "channel.created") {
			t.Fatalf("frame %s", f)
		}
	}
	h.Unregister(context.Background(), a)
	h.Unregister(context.Background(), b)
	if _, u := ps.countsWith(protocol.CommunityPrefix); u != 1 || h.CommunityCount() != 0 {
		t.Fatalf("last leave must UNSUBSCRIBE: %d", u)
	}
	// Broker failure rolls the registry back.
	c := register(t, h, uuid.Must(uuid.NewV7()))
	ps.setErr(errors.New("down"))
	if err := h.SubscribeCommunities(context.Background(), c, []uuid.UUID{comm}); err == nil || h.CommunityCount() != 0 {
		t.Fatal("rollback on broker error")
	}
}

func TestKickRevokesChannelsAndCommunity(t *testing.T) {
	t.Parallel()
	h := hub.New(&fakePubSub{}, hub.Options{})
	comm, private, public := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	authz := &communityclient.MemoryAuthz{Allowed: map[uuid.UUID]bool{private: true, public: true}}
	authz.SetMember(comm, true)
	h.SetPermissionHook((&ws.Revalidator{Hub: h, Authz: authz}).Handle)

	victim, bystander := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	vc, bc := register(t, h, victim), register(t, h, bystander)
	for _, c := range []*hub.Client{vc, bc} {
		if err := h.SubscribeCommunities(context.Background(), c, []uuid.UUID{comm}); err != nil {
			t.Fatal(err)
		}
		if err := h.Subscribe(context.Background(), c, []uuid.UUID{private, public}); err != nil {
			t.Fatal(err)
		}
	}
	// The victim loses access; Community answers per user, the fake per id,
	// so flip the decisions only for the victim's re-check.
	authz.SetMember(comm, false)
	authz.SetAllowed(private, false)
	authz.SetAllowed(public, false)
	h.Dispatch(protocol.CommunityChannelName(comm), communityEnvelope(t, "member.kicked", comm, victim))

	f := waitFrame(t, vc, "revoked")
	var got struct {
		D struct {
			Channels    []string `json:"channel_ids"`
			Communities []string `json:"community_ids"`
		} `json:"d"`
	}
	_ = json.Unmarshal(f, &got)
	if len(got.D.Channels) != 2 || len(got.D.Communities) != 1 {
		t.Fatalf("revoked: %s", f)
	}
	if vc.Subscribed(private) || vc.InCommunity(comm) {
		t.Fatal("victim still subscribed")
	}
	// The bystander is not re-checked for a user-scoped event.
	time.Sleep(50 * time.Millisecond)
	if !bc.Subscribed(private) || !bc.InCommunity(comm) {
		t.Fatal("bystander must keep its subscriptions")
	}
	// A private channel message no longer reaches the victim.
	h.Dispatch(protocol.ChannelName(private), relayEnvelope(t, "message.created", private, 7))
	select {
	case f := <-vc.Send():
		if strings.Contains(string(f), "message.created") {
			t.Fatalf("kicked member received %s", f)
		}
	case <-time.After(50 * time.Millisecond):
	}
}

func TestRoleChangeRechecksEveryoneAndFailsClosed(t *testing.T) {
	t.Parallel()
	h := hub.New(&fakePubSub{}, hub.Options{})
	comm, ch := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	authz := &communityclient.MemoryAuthz{Allowed: map[uuid.UUID]bool{ch: true}}
	authz.SetMember(comm, true)
	h.SetPermissionHook((&ws.Revalidator{Hub: h, Authz: authz}).Handle)
	c := register(t, h, uuid.Must(uuid.NewV7()))
	if err := h.SubscribeCommunities(context.Background(), c, []uuid.UUID{comm}); err != nil {
		t.Fatal(err)
	}
	if err := h.Subscribe(context.Background(), c, []uuid.UUID{ch}); err != nil {
		t.Fatal(err)
	}
	authz.SetAllowed(ch, false)
	h.Dispatch(protocol.CommunityChannelName(comm), communityEnvelope(t, "channel.permissions_changed", comm, uuid.Nil))
	waitFrame(t, c, "revoked")
	if c.Subscribed(ch) || !c.InCommunity(comm) {
		t.Fatal("override change revokes the channel, keeps the community")
	}
	// Community down during a re-check: the socket is closed (fail closed).
	authz.SetAllowed(ch, true)
	if err := h.Subscribe(context.Background(), c, []uuid.UUID{ch}); err != nil {
		t.Fatal(err)
	}
	authz.SetErr(errors.New("down"))
	h.Dispatch(protocol.CommunityChannelName(comm), communityEnvelope(t, "role.updated", comm, uuid.Nil))
	select {
	case <-c.Dead():
	case <-time.After(2 * time.Second):
		t.Fatal("client must be closed when re-authorization fails")
	}
}

// A channel subscribed without its community stream gets no permission
// events; the periodic Recheck still ends access that was lost.
func TestRecheckRevokesWithoutCommunityStream(t *testing.T) {
	t.Parallel()
	h := hub.New(&fakePubSub{}, hub.Options{})
	comm, private, public := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	authz := &communityclient.MemoryAuthz{Allowed: map[uuid.UUID]bool{private: true, public: true}}
	authz.SetMember(comm, true)
	r := &ws.Revalidator{Hub: h, Authz: authz}

	c := register(t, h, uuid.Must(uuid.NewV7()))
	if err := h.Subscribe(context.Background(), c, []uuid.UUID{private, public}); err != nil {
		t.Fatal(err)
	}
	// Nothing changed: nothing is revoked.
	r.Recheck(c)
	if !c.Subscribed(private) || !c.Subscribed(public) {
		t.Fatal("recheck revoked an allowed channel")
	}

	authz.SetAllowed(private, false)
	r.Recheck(c)
	f := waitFrame(t, c, "revoked")
	if !strings.Contains(string(f), private.String()) || strings.Contains(string(f), public.String()) {
		t.Fatalf("revoked: %s", f)
	}
	if c.Subscribed(private) || !c.Subscribed(public) {
		t.Fatal("recheck must drop only the lost channel")
	}

	// Community streams are re-checked too.
	if err := h.SubscribeCommunities(context.Background(), c, []uuid.UUID{comm}); err != nil {
		t.Fatal(err)
	}
	authz.SetMember(comm, false)
	r.Recheck(c)
	waitFrame(t, c, "revoked")
	if c.InCommunity(comm) {
		t.Fatal("former member still on the community stream")
	}
}
