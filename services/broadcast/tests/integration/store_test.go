package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/broadcast/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/broadcast/internal/domain/live"
	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"
)

// TestStoreLifecycle drives the real SQL: one active broadcast per host,
// the generation fence on MarkLive, Finish once with its outbox event, the
// stream key lookup, and the latest chat action deciding a ban.
func TestStoreLifecycle(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	s := &postgres.Store{Pool: pool}
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	host, fan := id(), id()
	now := time.Now().UTC().Truncate(time.Microsecond)
	mk := func() live.Broadcast {
		b := live.Broadcast{ID: id(), HostID: host, Origin: live.OriginPersonal, Title: "Demo", Orientation: "LANDSCAPE",
			Audience: live.AudiencePublic, GiftsEnabled: true, ChatMode: "OPEN", StreamKey: live.NewStreamKey(), CreatedAt: now}
		if err := s.Create(ctx, b); err != nil {
			t.Fatal(err)
		}
		got, err := s.Get(ctx, b.ID)
		if err != nil || got.State != live.StateDraft {
			t.Fatalf("create: %v", err)
		}
		return got
	}
	a, b := mk(), mk()
	_, hash := live.NewPublishSecret()
	key := live.NewStreamKey()
	sa, err := s.StartGeneration(ctx, a.ID, a.Version, key, hash, "room-a", 0, now)
	if err != nil || sa.State != live.StateStarting || sa.Generation != 1 || sa.StreamKey != key {
		t.Fatalf("start: %v %+v", err, sa)
	}
	if _, err := s.StartGeneration(ctx, a.ID, a.Version, key, hash, "room-a", 0, now); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}
	if _, err := s.StartGeneration(ctx, b.ID, b.Version, live.NewStreamKey(), hash, "room-b", 0, now); !errors.Is(err, ports.ErrHostBusy) {
		t.Fatalf("second active broadcast of the host: %v", err)
	}
	// Platform cap: one broadcast on air and a cap of 1 refuses another host's start.
	other := live.Broadcast{ID: id(), HostID: fan, Origin: live.OriginPersonal, Title: "Other", Orientation: "PORTRAIT",
		Audience: live.AudiencePublic, GiftsEnabled: true, ChatMode: "OPEN", StreamKey: live.NewStreamKey(), CreatedAt: now}
	if err := s.Create(ctx, other); err != nil {
		t.Fatal(err)
	}
	og, _ := s.Get(ctx, other.ID)
	if _, err := s.StartGeneration(ctx, og.ID, og.Version, live.NewStreamKey(), hash, "room-o", 1, now); !errors.Is(err, ports.ErrCapacity) {
		t.Fatalf("over the concurrency cap: %v", err)
	}
	if got, _ := s.Get(ctx, og.ID); got.State != live.StateDraft {
		t.Fatalf("a refused start leaves the draft: %s", got.State)
	}
	if got, err := s.GetByStreamKey(ctx, key); err != nil || got.ID != a.ID {
		t.Fatalf("by stream key: %v", err)
	}
	if err := s.SetEgress(ctx, a.ID, 1, "EG_1", "STARTING", now); err != nil {
		t.Fatal(err)
	}
	if eid, _ := s.EgressOf(ctx, a.ID, 1); eid != "EG_1" {
		t.Fatalf("egress id: %q", eid)
	}
	// Fence: an old generation's success does nothing.
	if _, moved, err := s.MarkLive(ctx, a.ID, 0, now); err != nil || moved {
		t.Fatalf("stale generation moved: %v", err)
	}
	if got, moved, err := s.MarkLive(ctx, a.ID, 1, now); err != nil || !moved || got.State != live.StateLive || got.LiveAt == nil {
		t.Fatalf("mark live: %v", err)
	}
	if _, moved, _ := s.MarkLive(ctx, a.ID, 1, now); moved {
		t.Fatal("LIVE only once")
	}
	running, _ := s.Running(ctx, 10)
	if len(running) != 1 || running[0].ID != a.ID {
		t.Fatalf("running: %d", len(running))
	}
	listed, _ := s.ListLive(ctx, nil, false, 10)
	if len(listed) != 1 {
		t.Fatalf("live list: %d", len(listed))
	}
	if _, moved, err := s.Finish(ctx, a.ID, live.StateEnded, "HOST_ENDED", now); err != nil || !moved {
		t.Fatalf("finish: %v", err)
	}
	if _, moved, _ := s.Finish(ctx, a.ID, live.StateFailed, "LATE", now); moved {
		t.Fatal("terminal states never move")
	}
	var started, ended int
	_ = pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE event_type = 'broadcast.started'), count(*) FILTER (WHERE event_type = 'broadcast.ended')
		FROM broadcast.outbox_events WHERE aggregate_id = $1`, a.ID).Scan(&started, &ended)
	if started != 1 || ended != 1 {
		t.Fatalf("outbox: %d started, %d ended", started, ended)
	}
	// The host's slot is free again.
	if _, err := s.StartGeneration(ctx, b.ID, b.Version, live.NewStreamKey(), hash, "room-b", 0, now); err != nil {
		t.Fatalf("slot freed after the end: %v", err)
	}

	// Chat bans: the latest action decides; a timeout lapses.
	if banned, _ := s.ChatBanned(ctx, a.ID, fan, now); banned {
		t.Fatal("no action → not banned")
	}
	_ = s.Moderate(ctx, a.ID, host, fan, "BAN_CHAT", nil, now)
	if banned, _ := s.ChatBanned(ctx, a.ID, fan, now); !banned {
		t.Fatal("banned")
	}
	_ = s.Moderate(ctx, a.ID, host, fan, "UNBAN_CHAT", nil, now.Add(time.Second))
	if banned, _ := s.ChatBanned(ctx, a.ID, fan, now); banned {
		t.Fatal("unban wins")
	}
	until := now.Add(5 * time.Minute)
	_ = s.Moderate(ctx, a.ID, host, fan, "TIMEOUT_CHAT", &until, now.Add(2*time.Second))
	if banned, _ := s.ChatBanned(ctx, a.ID, fan, now.Add(time.Minute)); !banned {
		t.Fatal("timeout active")
	}
	if banned, _ := s.ChatBanned(ctx, a.ID, fan, now.Add(10*time.Minute)); banned {
		t.Fatal("timeout lapses")
	}
	// Restrictions: the latest action per viewer and kind, still restricting.
	troll, gone := id(), id()
	_ = s.Moderate(ctx, a.ID, host, troll, "BAN_CHAT", nil, now.Add(3*time.Second))
	_ = s.Moderate(ctx, a.ID, host, gone, "BAN_WATCH", nil, now.Add(3*time.Second))
	rs, err := s.Restrictions(ctx, a.ID, now.Add(time.Minute))
	if err != nil || len(rs) != 3 {
		t.Fatalf("fan timed out, troll chat-banned, gone removed: %+v %v", rs, err)
	}
	kinds := map[uuid.UUID]string{}
	for _, r := range rs {
		kinds[r.UserID] = r.Kind + ":" + r.Action
		if r.UserID == fan && (r.Until == nil || !r.Until.Equal(until)) {
			t.Fatalf("timeout keeps its end: %+v", r)
		}
	}
	if kinds[fan] != "CHAT:TIMEOUT_CHAT" || kinds[troll] != "CHAT:BAN_CHAT" || kinds[gone] != "WATCH:BAN_WATCH" {
		t.Fatalf("kinds: %v", kinds)
	}
	_ = s.Moderate(ctx, a.ID, host, gone, "UNBAN_WATCH", nil, now.Add(4*time.Second))
	if rs, _ := s.Restrictions(ctx, a.ID, now.Add(10*time.Minute)); len(rs) != 1 || rs[0].UserID != troll {
		t.Fatalf("lapsed timeout and lifted removal leave only the ban: %+v", rs)
	}
	if g, err := s.SetGifts(ctx, a.ID, host, false, now); err != nil || g.GiftsEnabled {
		t.Fatalf("gifts off: %v", err)
	}
}
