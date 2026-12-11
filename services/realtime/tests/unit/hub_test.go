package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/realtime/internal/hub"
	"github.com/devcldkai229/glitch/services/realtime/internal/protocol"
	"github.com/google/uuid"
)

// fakePubSub records broker commands; Err makes Subscribe fail.
type fakePubSub struct {
	mu    sync.Mutex
	subs  []string
	unsub []string
	Err   error
}

func (f *fakePubSub) Subscribe(_ context.Context, ch ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	f.subs = append(f.subs, ch...)
	return nil
}

func (f *fakePubSub) Unsubscribe(_ context.Context, ch ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unsub = append(f.unsub, ch...)
	return nil
}

// counts reports channel-scoped (rt:ch:*) broker commands only.
func (f *fakePubSub) counts() (int, int) { return f.countsWith(protocol.ChannelPrefix) }

// userCounts reports per-user stream (rt:user:*) broker commands.
func (f *fakePubSub) userCounts() (int, int) { return f.countsWith(protocol.UserPrefix) }

func (f *fakePubSub) countsWith(prefix string) (s, u int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.subs {
		if strings.HasPrefix(c, prefix) {
			s++
		}
	}
	for _, c := range f.unsub {
		if strings.HasPrefix(c, prefix) {
			u++
		}
	}
	return s, u
}

func (f *fakePubSub) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Err = err
}

func register(t *testing.T, h *hub.Hub, userID uuid.UUID) *hub.Client {
	t.Helper()
	c, err := h.Register(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// relayEnvelope is byte-compatible with services/messaging/internal/relay.Envelope.
func relayEnvelope(t *testing.T, eventType string, channelID uuid.UUID, seq int64) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"event_id": uuid.Must(uuid.NewV7()).String(), "event_type": eventType, "schema_version": 1,
		"aggregate_type": "message", "aggregate_id": uuid.Must(uuid.NewV7()).String(),
		"channel_id": channelID.String(), "occurred_at": time.Now().UTC().Format(time.RFC3339Nano),
		"payload": map[string]any{"channel_id": channelID.String(), "seq": seq, "body": "hi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHubSubscribeRefCountsBroker(t *testing.T) {
	t.Parallel()
	ps := &fakePubSub{}
	h := hub.New(ps, hub.Options{})
	ch := uuid.Must(uuid.NewV7())
	a, b := register(t, h, uuid.Must(uuid.NewV7())), register(t, h, uuid.Must(uuid.NewV7()))
	ctx := context.Background()

	for _, c := range []*hub.Client{a, b, a} { // a twice: idempotent
		if err := h.Subscribe(ctx, c, []uuid.UUID{ch}); err != nil {
			t.Fatal(err)
		}
	}
	if s, _ := ps.counts(); s != 1 {
		t.Fatalf("SUBSCRIBE calls=%d, want 1 (first local subscriber only)", s)
	}
	if err := h.Unsubscribe(ctx, a, []uuid.UUID{ch}); err != nil {
		t.Fatal(err)
	}
	if _, u := ps.counts(); u != 0 {
		t.Fatal("UNSUBSCRIBE before last local subscriber left")
	}
	h.Unregister(ctx, b)
	if _, u := ps.counts(); u != 1 {
		t.Fatalf("UNSUBSCRIBE calls=%d, want 1", u)
	}
	if h.ChannelCount() != 0 {
		t.Fatalf("channels=%d", h.ChannelCount())
	}
}

func TestHubSubscribeRollsBackOnBrokerError(t *testing.T) {
	t.Parallel()
	ps := &fakePubSub{}
	h := hub.New(ps, hub.Options{})
	c := register(t, h, uuid.Must(uuid.NewV7()))
	ps.setErr(errors.New("redis down"))
	ch := uuid.Must(uuid.NewV7())
	if err := h.Subscribe(context.Background(), c, []uuid.UUID{ch}); err == nil {
		t.Fatal("expected broker error")
	}
	if c.Subscribed(ch) || h.ChannelCount() != 0 {
		t.Fatal("registry must not keep a subscription Redis does not have")
	}
}

func TestHubDispatchEncodesOnceAndFansOut(t *testing.T) {
	t.Parallel()
	h := hub.New(&fakePubSub{}, hub.Options{})
	ch, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	clients := make([]*hub.Client, 5)
	for i := range clients {
		clients[i] = register(t, h, uuid.Must(uuid.NewV7()))
		if err := h.Subscribe(context.Background(), clients[i], []uuid.UUID{ch}); err != nil {
			t.Fatal(err)
		}
	}
	h.Dispatch(protocol.ChannelName(ch), relayEnvelope(t, "message.created", ch, 42))
	h.Dispatch(protocol.ChannelName(other), relayEnvelope(t, "message.created", other, 1)) // nobody listens
	h.Dispatch("rt:ch:not-a-uuid", []byte(`{}`))                                           // ignored

	var first []byte
	for i, c := range clients {
		select {
		case f := <-c.Send():
			if i == 0 {
				first = f
			} else if &f[0] != &first[0] {
				t.Fatal("frame must be encoded once and shared")
			}
		default:
			t.Fatalf("client %d got nothing", i)
		}
		select {
		case f := <-c.Send():
			t.Fatalf("client %d got an extra frame %s", i, f)
		default:
		}
	}
	var got struct {
		Op string `json:"op"`
		D  struct {
			Type      string `json:"type"`
			ChannelID string `json:"channel_id"`
			Seq       *int64 `json:"seq"`
		} `json:"d"`
	}
	if err := json.Unmarshal(first, &got); err != nil {
		t.Fatal(err)
	}
	if got.Op != "ev" || got.D.Type != "message.created" || got.D.ChannelID != ch.String() || got.D.Seq == nil || *got.D.Seq != 42 {
		t.Fatalf("frame=%s", first)
	}
}

func TestHubSlowConsumerResyncThenClose(t *testing.T) {
	t.Parallel()
	h := hub.New(&fakePubSub{}, hub.Options{SendQueue: 2, MaxDrops: 3, DropWindow: time.Minute})
	ch := uuid.Must(uuid.NewV7())
	slow, fast := register(t, h, uuid.Must(uuid.NewV7())), register(t, h, uuid.Must(uuid.NewV7()))
	for _, c := range []*hub.Client{slow, fast} {
		if err := h.Subscribe(context.Background(), c, []uuid.UUID{ch}); err != nil {
			t.Fatal(err)
		}
	}
	// Fill slow's queue, then overflow it 3 times (≤ MaxDrops: still alive, resync pending).
	for i := 0; i < 5; i++ {
		h.Dispatch(protocol.ChannelName(ch), relayEnvelope(t, "message.created", ch, int64(i+1)))
		<-fast.Send() // the fast client keeps up and is unaffected
	}
	select {
	case <-slow.Dead():
		t.Fatal("closed before exceeding MaxDrops")
	default:
	}
	select {
	case <-slow.Kick():
	default:
		t.Fatal("overflow must wake the writer for a resync")
	}
	if ids := slow.TakeResync(); len(ids) != 1 || ids[0] != ch {
		t.Fatalf("resync=%v", ids)
	}
	if h.Dropped() != 3 {
		t.Fatalf("dropped=%d", h.Dropped())
	}
	h.Dispatch(protocol.ChannelName(ch), relayEnvelope(t, "message.created", ch, 6))
	select {
	case <-slow.Dead():
		code, _ := slow.CloseStatus()
		if code != protocol.CloseSlowConsumer {
			t.Fatalf("close code=%d", code)
		}
	default:
		t.Fatal("4th drop in window must close 4008")
	}
}

func TestHubResyncAllAfterBrokerReconnect(t *testing.T) {
	t.Parallel()
	h := hub.New(&fakePubSub{}, hub.Options{})
	c := register(t, h, uuid.Must(uuid.NewV7()))
	ids := []uuid.UUID{uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())}
	if err := h.Subscribe(context.Background(), c, ids); err != nil {
		t.Fatal(err)
	}
	h.ResyncAll()
	if got := c.TakeResync(); len(got) != 2 {
		t.Fatalf("resync=%v", got)
	}
}

func TestHubDrainSendsReconnectAndClosesStragglers(t *testing.T) {
	t.Parallel()
	h := hub.New(&fakePubSub{}, hub.Options{})
	c := register(t, h, uuid.Must(uuid.NewV7()))
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	h.Drain(ctx)
	if !h.Draining() {
		t.Fatal("not draining")
	}
	var f struct {
		Op string `json:"op"`
		D  struct {
			AfterMS int `json:"after_ms"`
		} `json:"d"`
	}
	if err := json.Unmarshal(<-c.Send(), &f); err != nil || f.Op != "reconnect" || f.D.AfterMS < 0 || f.D.AfterMS >= 10_000 {
		t.Fatalf("frame=%+v err=%v", f, err)
	}
	select {
	case <-c.Dead():
	default:
		t.Fatal("straggler must be closed at the drain deadline")
	}
}

func TestHubConcurrentSubscribeUnsubscribe(t *testing.T) {
	t.Parallel()
	ps := &fakePubSub{}
	h := hub.New(ps, hub.Options{})
	ch := uuid.Must(uuid.NewV7())
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := h.Register(context.Background(), uuid.Must(uuid.NewV7()))
			if err != nil {
				panic(fmt.Sprint(err))
			}
			for j := 0; j < 20; j++ {
				if err := h.Subscribe(context.Background(), c, []uuid.UUID{ch}); err != nil {
					panic(fmt.Sprint(err))
				}
				h.Dispatch(protocol.ChannelName(ch), relayEnvelope(t, "message.created", ch, int64(j)))
				if err := h.Unsubscribe(context.Background(), c, []uuid.UUID{ch}); err != nil {
					panic(fmt.Sprint(err))
				}
			}
			h.Unregister(context.Background(), c)
		}()
	}
	wg.Wait()
	s, u := ps.counts()
	if s != u || h.ChannelCount() != 0 || h.ClientCount() != 0 {
		t.Fatalf("subscribe=%d unsubscribe=%d channels=%d clients=%d", s, u, h.ChannelCount(), h.ClientCount())
	}
}

func TestHubUserStreamRefCountsAndFansOut(t *testing.T) {
	t.Parallel()
	ps := &fakePubSub{}
	h := hub.New(ps, hub.Options{})
	ctx := context.Background()
	me, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	laptop, phone := register(t, h, me), register(t, h, me)
	stranger := register(t, h, other)
	if s, _ := ps.userCounts(); s != 2 {
		t.Fatalf("user SUBSCRIBE calls=%d, want 2 (one per distinct user)", s)
	}

	ch := uuid.Must(uuid.NewV7())
	ev := userEnvelope(t, "read_cursor.advanced", me, ch)
	h.Dispatch(protocol.UserChannelName(me), ev)
	for name, c := range map[string]*hub.Client{"laptop": laptop, "phone": phone} {
		select {
		case f := <-c.Send():
			var got struct {
				Op string `json:"op"`
				D  struct {
					Type string `json:"type"`
				} `json:"d"`
			}
			if err := json.Unmarshal(f, &got); err != nil || got.Op != "ev" || got.D.Type != "read_cursor.advanced" {
				t.Fatalf("%s frame=%s err=%v", name, f, err)
			}
		default:
			t.Fatalf("%s did not receive its user event", name)
		}
	}
	select {
	case f := <-stranger.Send():
		t.Fatalf("another user's stream leaked: %s", f)
	default:
	}

	h.Unregister(ctx, laptop)
	if _, u := ps.userCounts(); u != 0 {
		t.Fatal("UNSUBSCRIBE while another device of the user is still connected")
	}
	h.Unregister(ctx, phone)
	if _, u := ps.userCounts(); u != 1 {
		t.Fatalf("user UNSUBSCRIBE calls=%d, want 1", u)
	}
	if h.UserCount() != 1 {
		t.Fatalf("users=%d want 1 (stranger)", h.UserCount())
	}
}

func TestHubRegisterFailsWhenBrokerDown(t *testing.T) {
	t.Parallel()
	ps := &fakePubSub{Err: errors.New("redis down")}
	h := hub.New(ps, hub.Options{})
	if _, err := h.Register(context.Background(), uuid.Must(uuid.NewV7())); err == nil {
		t.Fatal("expected broker error")
	}
	if h.ClientCount() != 0 || h.UserCount() != 0 {
		t.Fatal("failed register must leave no client or user stream behind")
	}
}

func TestHubUserStreamOverflowMarksUserResync(t *testing.T) {
	t.Parallel()
	h := hub.New(&fakePubSub{}, hub.Options{SendQueue: 1, MaxDrops: 10})
	me := uuid.Must(uuid.NewV7())
	c := register(t, h, me)
	ch := uuid.Must(uuid.NewV7())
	for i := 0; i < 3; i++ {
		h.Dispatch(protocol.UserChannelName(me), userEnvelope(t, "read_cursor.advanced", me, ch))
	}
	if h.Dropped() != 2 {
		t.Fatalf("dropped=%d want 2", h.Dropped())
	}
	if !c.TakeUserResync() {
		t.Fatal("dropped user event must request a user-scope resync")
	}
	if c.TakeUserResync() {
		t.Fatal("TakeUserResync must clear the flag")
	}
	if got := c.TakeResync(); len(got) != 0 {
		t.Fatalf("user drops must not resync channels: %v", got)
	}
}

func TestEventFrameAcceptsUserScopedEnvelope(t *testing.T) {
	t.Parallel()
	b, _ := json.Marshal(map[string]any{
		"event_id": uuid.NewString(), "event_type": "attachment.scanned", "schema_version": 1,
		"payload": map[string]any{"asset_id": uuid.NewString(), "scan_state": "CLEAN"},
	})
	frame, ch, err := protocol.EventFrame(b)
	if err != nil || ch != uuid.Nil || !strings.Contains(string(frame), `"attachment.scanned"`) || strings.Contains(string(frame), `"channel_id"`) {
		t.Fatalf("frame=%s ch=%v err=%v", frame, ch, err)
	}
	if _, _, err := protocol.EventFrame([]byte(`{"payload":{}}`)); err == nil {
		t.Fatal("envelope without event_type must be rejected")
	}
	if k, id, ok := protocol.ParseName("rt:user:" + uuid.Nil.String()); !ok || k != protocol.KindUser || id != uuid.Nil {
		t.Fatal("ParseName rt:user")
	}
	if _, _, ok := protocol.ParseName("rt:presence:" + uuid.NewString()); ok {
		t.Fatal("unknown family must not parse")
	}
}

// userEnvelope is byte-compatible with the relay envelope of read_cursor.advanced.
func userEnvelope(t *testing.T, eventType string, userID, channelID uuid.UUID) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"event_id": uuid.Must(uuid.NewV7()).String(), "event_type": eventType, "schema_version": 1,
		"aggregate_type": "read_cursor", "aggregate_id": userID.String(), "channel_id": channelID.String(),
		"occurred_at": time.Now().UTC().Format(time.RFC3339Nano),
		"payload":     map[string]any{"user_id": userID.String(), "channel_id": channelID.String(), "last_read_seq": 9},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestHubClosesSocketsOfAnInactiveUser: an operator suspended the account.
func TestHubClosesSocketsOfAnInactiveUser(t *testing.T) {
	t.Parallel()
	h := hub.New(&fakePubSub{}, hub.Options{})
	me, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	mine, stranger := register(t, h, me), register(t, h, other)
	send := func(status string) {
		ev, _ := json.Marshal(map[string]any{"event_id": uuid.NewString(), "event_type": "identity.user.status_changed",
			"payload": map[string]any{"user_id": me.String(), "status": status}})
		h.Dispatch(protocol.UserChannelName(me), ev)
	}
	dead := func(c *hub.Client) bool {
		select {
		case <-c.Dead():
			return true
		default:
			return false
		}
	}
	send("ACTIVE")
	if dead(mine) {
		t.Fatal("an ACTIVE user keeps the socket")
	}
	send("SUSPENDED")
	if !dead(mine) || dead(stranger) {
		t.Fatal("only the suspended user's sockets close")
	}
	select {
	case f := <-mine.Send():
		t.Fatalf("the event is not for clients: %s", f)
	default:
	}
}
