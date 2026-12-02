package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/application/fanout"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
)

type memFriends struct {
	of   map[uuid.UUID][]uuid.UUID
	page int
	err  error
}

func (m *memFriends) FriendIDs(_ context.Context, user uuid.UUID, cursor string) ([]uuid.UUID, string, error) {
	if m.err != nil {
		return nil, "", m.err
	}
	all := m.of[user]
	start := 0
	if cursor != "" {
		_ = json.Unmarshal([]byte(cursor), &start)
	}
	end := min(start+m.page, len(all))
	next := ""
	if end < len(all) {
		raw, _ := json.Marshal(end)
		next = string(raw)
	}
	return all[start:end], next, nil
}

func liveEnvelope(t *testing.T, payload map[string]any, occurred time.Time) fanout.Envelope {
	t.Helper()
	env := envelope(t, "broadcast.started", payload)
	env.OccurredAt = occurred.UTC().Format(time.RFC3339Nano)
	return env
}

// A friend went live (GL-ADR-040): every accepted friend of the host gets one
// LIVE_STARTED row (paged friend list), except blocked pairs and users with
// in-app off; audience-limited broadcasts and stale events notify nobody;
// redelivery inserts nothing new; Identity down retries (no silent drop).
func TestLiveStartedNotifiesFriends(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	host, a, b, blocked, quiet, bid := id(), id(), id(), id(), id(), id()
	store := &memStore{rows: map[string]ports.NewNotification{}, changed: map[uuid.UUID]*string{},
		prefs: []preference.Preference{{UserID: quiet, ScopeType: preference.ScopeGlobal, DeliverInApp: false}}}
	blocks := &identityclient.MemoryBlocks{Pairs: map[uuid.UUID]map[uuid.UUID]bool{blocked: {host: true}}}
	friends := &memFriends{of: map[uuid.UUID][]uuid.UUID{host: {a, b, blocked, quiet}}, page: 2}
	now := time.Now().UTC()
	h := &fanout.Handler{Store: store, Prefs: store, Community: &communityclient.Memory{}, Blocks: blocks, Friends: friends,
		Now: func() time.Time { return now }}

	payload := map[string]any{"broadcast_id": bid, "host_user_id": host, "title": "Late night jam", "audience": "PUBLIC", "origin_type": "PERSONAL"}
	env := liveEnvelope(t, payload, now)
	res, err := h.Handle(ctx, env)
	if err != nil || len(res.Inserted) != 2 {
		t.Fatalf("friends a and b: %+v %v", res, err)
	}
	got := map[uuid.UUID]bool{}
	for _, r := range store.rows {
		if r.Type != notification.TypeLiveStarted || *r.ObjectID != bid || *r.ActorID != host || *r.Title != "Late night jam" || r.ExpiresAt == nil {
			t.Fatalf("row shape: %+v", r)
		}
		got[r.RecipientID] = true
	}
	if !got[a] || !got[b] || got[blocked] || got[quiet] || got[host] {
		t.Fatalf("recipients: %v", got)
	}
	if res, _ := h.Handle(ctx, env); len(res.Inserted) != 0 || len(store.rows) != 2 {
		t.Fatalf("redelivery inserts nothing: %d", len(store.rows))
	}

	for name, p := range map[string]map[string]any{
		"followers only": {"broadcast_id": bid, "host_user_id": host, "audience": "FOLLOWERS"},
		"members only":   {"broadcast_id": bid, "host_user_id": host, "audience": "MEMBERS"},
	} {
		if res, err := h.Handle(ctx, liveEnvelope(t, p, now)); err != nil || !res.Skipped {
			t.Errorf("%s: %+v %v", name, res, err)
		}
	}
	if res, err := h.Handle(ctx, liveEnvelope(t, payload, now.Add(-time.Hour))); err != nil || !res.Skipped {
		t.Fatalf("stale event (relay catching up): %+v %v", res, err)
	}
	if _, err := h.Handle(ctx, liveEnvelope(t, map[string]any{"audience": "PUBLIC"}, now)); err == nil {
		t.Fatal("missing ids must be poison")
	}
	friends.err = ports.ErrUnavailable
	if _, err := h.Handle(ctx, liveEnvelope(t, payload, now)); !errors.Is(err, ports.ErrUnavailable) {
		t.Fatalf("identity down must retry: %v", err)
	}
}
