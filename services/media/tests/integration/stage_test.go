package integration_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/media/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/media/internal/application/voice"
)

// TestBroadcastStage: a Live stage is a BROADCAST_STAGE session — at most 8
// seats under concurrency, the user lease still moves a voice user onto the
// stage (one interactive connection), and closing the stage ends every seat.
func TestBroadcastStage(t *testing.T) {
	pool := migrated(t)
	ctx := context.Background()
	ch := uuid.Must(uuid.NewV7())
	az := &authz{voice: map[uuid.UUID]bool{ch: true}, deny: map[uuid.UUID]map[string]bool{}}
	us := users{}
	for i := 0; i < 20; i++ {
		us[fmt.Sprintf("u%d", i)] = uuid.Must(uuid.NewV7())
	}
	rm := &rooms{present: map[string]map[string]string{}}
	store := &postgres.Store{Pool: pool}
	svc := &voice.Service{Users: us, Authz: az, Store: store, Rooms: rm, Tokens: tokens{}, Publisher: &pub{},
		PublicURL: "ws://rtc.localhost", Now: func() time.Time { return time.Now().UTC() }}
	broadcast := uuid.Must(uuid.NewV7())

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, full := 0, 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := svc.JoinStage(ctx, us[fmt.Sprintf("u%d", i)], broadcast, uuid.Must(uuid.NewV7()), "x")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, voice.ErrRoomFull):
				full++
			default:
				t.Errorf("join stage %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	if ok != 8 || full != 12 {
		t.Fatalf("stage cap: %d ok, %d full", ok, full)
	}
	room, n, err := svc.StageRoom(ctx, broadcast)
	if err != nil || room == "" || n != 8 {
		t.Fatalf("stage room: %q %d %v", room, n, err)
	}

	// The voice reconciler never revokes stage seats: the stage id is a
	// broadcast, not a channel Community could authorize (regression: it
	// kicked the host as PERMISSION_REVOKED and Egress had nothing to record).
	seated, err := store.StageParticipants(ctx, broadcast)
	if err != nil || len(seated) == 0 {
		t.Fatal(err)
	}
	if _, err := store.MarkConnected(ctx, seated[0].RoomName, seated[0].Identity, "PA_1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	svc.Reconcile(ctx)
	if _, n, _ := svc.StageRoom(ctx, broadcast); n != 8 {
		t.Fatalf("reconcile revoked stage seats: %d left", n)
	}

	// Low-latency viewers: a subscribe-only token for the open stage room; the
	// RTC edge admits it for that room only; the reconciler ignores it.
	viewer := uuid.Must(uuid.NewV7())
	wr, err := svc.WatchStage(ctx, broadcast, viewer)
	if err != nil || wr.Room != room || wr.Token == "" {
		t.Fatalf("watch: %+v %v", wr, err)
	}
	if !svc.Admit(ctx, wr.Token) {
		t.Fatal("the edge admits a viewer token for the open stage room")
	}
	if svc.Admit(ctx, "other-room|"+wr.Token[len(room)+1:]) {
		t.Fatal("a viewer token is only good for its stage room")
	}
	if err := svc.HandleWebhook(ctx, voice.WebhookEvent{Event: "participant_joined", Room: room, Identity: wr.Token[len(room)+1:], SID: "PA_v"}); err != nil {
		t.Fatalf("viewer webhook ignored: %v", err)
	}
	if _, n, _ := svc.StageRoom(ctx, broadcast); n != 8 {
		t.Fatalf("a viewer never takes a seat: %d", n)
	}
	if _, err := svc.WatchStage(ctx, uuid.Must(uuid.NewV7()), viewer); !errors.Is(err, voice.ErrNotFound) {
		t.Fatalf("no stage, no viewer token: %v", err)
	}

	// A removed viewer is dropped from the SFU and its open token no longer admits.
	identity := wr.Token[len(room)+1:]
	rm.mu.Lock()
	rm.present[room] = map[string]string{identity: "PA_v", seated[1].Identity: "PA_2"}
	rm.mu.Unlock()
	if err := svc.KickViewer(ctx, broadcast, viewer); err != nil {
		t.Fatal(err)
	}
	rm.mu.Lock()
	kicked := len(rm.removed) > 0 && rm.removed[len(rm.removed)-1] == identity
	rm.mu.Unlock()
	if !kicked {
		t.Fatalf("viewer not removed from the SFU: %v", rm.removed)
	}
	if svc.Admit(ctx, wr.Token) {
		t.Fatal("a kicked viewer's token still admits")
	}
	other2 := uuid.Must(uuid.NewV7())
	if w2, err := svc.WatchStage(ctx, broadcast, other2); err != nil || !svc.Admit(ctx, w2.Token) {
		t.Fatalf("other viewers unaffected: %v", err)
	}

	// A user in a voice channel who goes on stage leaves the voice room (one lease).
	host := us["u19"]
	if _, err := svc.Join(ctx, "iss", "u19", ch, uuid.Must(uuid.NewV7()), "x"); err != nil {
		t.Fatal(err)
	}
	other := uuid.Must(uuid.NewV7())
	if _, err := svc.JoinStage(ctx, host, other, uuid.Must(uuid.NewV7()), "x"); err != nil {
		t.Fatal(err)
	}
	if cur, _ := svc.ActiveOf(ctx, host); cur == nil || cur.ChannelID != other {
		t.Fatal("the lease moved the user from voice onto the stage")
	}

	if err := svc.CloseStage(ctx, broadcast); err != nil {
		t.Fatal(err)
	}
	if svc.Admit(ctx, wr.Token) {
		t.Fatal("a closed stage admits no viewer")
	}
	if _, n, _ := svc.StageRoom(ctx, broadcast); n != 0 {
		t.Fatalf("closed stage still has %d seats", n)
	}
	if err := svc.CloseStage(ctx, broadcast); err != nil {
		t.Fatalf("close is idempotent: %v", err)
	}
}
