package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/apperrors"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/dmaccess"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/listhistory"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/devcldkai229/glitch/services/messaging/internal/relay"
)

// fakeEligibility answers the DM rule per (sender, recipient); err simulates Identity down.
type fakeEligibility struct {
	reasons map[[2]uuid.UUID]string
	err     error
	calls   int
}

func (f *fakeEligibility) DMEligibility(_ context.Context, s, r uuid.UUID) (string, bool, error) {
	f.calls++
	if f.err != nil {
		return "", false, f.err
	}
	if v, ok := f.reasons[[2]uuid.UUID{s, r}]; ok {
		return v, false, nil
	}
	return "OK", false, nil
}

// denyCommunity proves DMs never reach Community.
type denyCommunity struct{ calls int }

func (d *denyCommunity) Check(context.Context, uuid.UUID, uuid.UUID, []string) (ports.AuthzResult, error) {
	d.calls++
	return ports.AuthzResult{Allowed: false}, nil
}

func (d *denyCommunity) CheckBatch(_ context.Context, _ uuid.UUID, ids []uuid.UUID, _ []string) (map[uuid.UUID]bool, error) {
	d.calls++
	return map[uuid.UUID]bool{}, nil
}

// TestDirectMessages: open, send through the real pipeline (community NULL,
// conversation activity, sender cursor), inbox keyset + unread + preview,
// hide/unhide, relay fan-out to both user streams, and the negative authz
// paths (third user, Identity down, BLOCKING, no threads/pins/files).
func TestDirectMessages(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	dms := postgres.NewDirectRepo(pool)
	repo := postgres.NewMessageRepo(pool)
	a, b, stranger := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	elig := &fakeEligibility{reasons: map[[2]uuid.UUID]string{}}
	community := &denyCommunity{}
	checker := &dmaccess.Checker{Community: community, CommunityBatch: community, DMs: dms, Eligibility: elig}
	users := &identityclient.MemoryResolver{Users: map[string]struct {
		ID     uuid.UUID
		Status string
	}{
		identityclient.Key("iss", "a"): {ID: a, Status: "ACTIVE"},
		identityclient.Key("iss", "b"): {ID: b, Status: "ACTIVE"},
		identityclient.Key("iss", "x"): {ID: stranger, Status: "ACTIVE"},
	}}
	send := &sendmessage.Handler{Users: users, Authz: checker, Repo: repo}
	list := &listhistory.Handler{Users: users, Authz: checker, Repo: repo, Around: repo}

	conv, created, err := dms.Open(ctx, b, a, time.Now().UTC())
	if err != nil || !created || !conv.Involves(a) || !conv.Involves(b) {
		t.Fatalf("open: %+v created=%v err=%v", conv, created, err)
	}
	again, created, err := dms.Open(ctx, a, b, time.Now().UTC())
	if err != nil || created || again.ID != conv.ID {
		t.Fatalf("reopen must return the same pair: %+v created=%v err=%v", again, created, err)
	}

	msg := func(sub, body string) (sendmessage.Result, error) {
		return send.Handle(ctx, sendmessage.Input{Issuer: "iss", Subject: sub, ChannelID: conv.ID,
			ClientMessageID: uuid.Must(uuid.NewV7()), Body: body + " <@" + stranger.String() + ">"})
	}
	if _, err := msg("a", "hello"); err != nil {
		t.Fatalf("send a: %v", err)
	}
	r2, err := msg("b", "hi back")
	if err != nil {
		t.Fatalf("send b: %v", err)
	}
	if community.calls != 0 {
		t.Fatalf("DM must not ask Community (calls=%d)", community.calls)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE channel_id=$1 AND community_id IS NULL AND direct_conversation_id=$1`, conv.ID); n != 2 {
		t.Fatalf("dm rows=%d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_mentions mm JOIN messaging.messages m ON m.id = mm.message_id WHERE m.channel_id=$1`, conv.ID); n != 0 {
		t.Fatalf("DMs store no mentions, got %d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.created' AND payload->>'direct_conversation_id'=$1 AND NOT payload ? 'community_id'`, conv.ID.String()); n != 2 {
		t.Fatalf("dm outbox events=%d", n)
	}

	// Inbox: a sees one conversation, last message from b, one unread (b's).
	items, err := dms.Inbox(ctx, a, nil, 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("inbox a: %+v err=%v", items, err)
	}
	it := items[0]
	if it.PeerUserID != b || it.LastSeq != 2 || it.LastReadSeq != 1 || it.LastAuthorID == nil || *it.LastAuthorID != b ||
		it.LastMessageID == nil || *it.LastMessageID != r2.DTO.ID {
		t.Fatalf("inbox row: %+v", it)
	}
	if n, _ := dms.UnreadTotal(ctx, a, 99); n != 1 {
		t.Fatalf("a unread conversations=%d", n)
	}
	if n, _ := dms.UnreadTotal(ctx, b, 99); n != 0 {
		t.Fatalf("b wrote last, unread=%d", n)
	}
	// Keyset: page size 1 with a cursor past the only row is empty.
	more, err := dms.Inbox(ctx, a, &ports.InboxCursor{LastMessageAt: *it.LastMessageAt, ID: it.ID}, 10)
	if err != nil || len(more) != 0 {
		t.Fatalf("page 2: %+v err=%v", more, err)
	}
	// Hide → gone until a newer message arrives.
	if err := dms.Hide(ctx, a, conv.ID, time.Now().UTC().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if items, _ := dms.Inbox(ctx, a, nil, 10); len(items) != 0 {
		t.Fatalf("hidden conversation listed: %+v", items)
	}
	if err := dms.Hide(ctx, stranger, conv.ID, time.Now().UTC()); !errors.Is(err, ports.ErrConversationNotFound) {
		t.Fatalf("stranger hide err=%v", err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := msg("b", "are you there"); err != nil {
		t.Fatal(err)
	}
	if items, _ := dms.Inbox(ctx, a, nil, 10); len(items) != 1 {
		t.Fatalf("a newer message must unhide: %+v", items)
	}

	// History works for both participants and is a 404 for anyone else.
	if _, err := list.Handle(ctx, listhistory.Input{Issuer: "iss", Subject: "a", ChannelID: conv.ID, Limit: 50}); err != nil {
		t.Fatalf("history a: %v", err)
	}
	if _, err := list.Handle(ctx, listhistory.Input{Issuer: "iss", Subject: "x", ChannelID: conv.ID, Limit: 50}); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("stranger history err=%v", err)
	}
	if _, err := msg("x", "let me in"); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("stranger send err=%v", err)
	}
	// Never moderation in a DM (pins are granted by the pin use case).
	for _, need := range [][]string{{"MANAGE_MESSAGES"}, {"MANAGE_THREADS"}, {"VIEW_CHANNEL", "MANAGE_MESSAGES"}} {
		if az, err := checker.Check(ctx, a, conv.ID, need); err != nil || az.Allowed {
			t.Fatalf("need %v must be refused: %+v err=%v", need, az, err)
		}
	}
	// The rule: a blocked sender is refused with the reason; Identity down → 503.
	elig.reasons[[2]uuid.UUID{a, b}] = "BLOCKING"
	checker2 := &dmaccess.Checker{Community: community, CommunityBatch: community, DMs: dms, Eligibility: elig}
	send2 := &sendmessage.Handler{Users: users, Authz: checker2, Repo: repo}
	_, err = send2.Handle(ctx, sendmessage.Input{Issuer: "iss", Subject: "a", ChannelID: conv.ID, ClientMessageID: uuid.Must(uuid.NewV7()), Body: "x"})
	var denied *apperrors.DMDeniedError
	if !errors.As(err, &denied) || denied.Reason != "BLOCKING" {
		t.Fatalf("blocking send err=%v", err)
	}
	down := &dmaccess.Checker{Community: community, CommunityBatch: community, DMs: dms, Eligibility: &fakeEligibility{err: errors.New("down")}}
	send3 := &sendmessage.Handler{Users: users, Authz: down, Repo: repo}
	if _, err := send3.Handle(ctx, sendmessage.Input{Issuer: "iss", Subject: "b", ChannelID: conv.ID, ClientMessageID: uuid.Must(uuid.NewV7()), Body: "x"}); !errors.Is(err, apperrors.ErrUnavailable) {
		t.Fatalf("identity down must fail closed, err=%v", err)
	}
	// Reading still works while Identity is down (no eligibility needed).
	list3 := &listhistory.Handler{Users: users, Authz: down, Repo: repo, Around: repo}
	if _, err := list3.Handle(ctx, listhistory.Input{Issuer: "iss", Subject: "b", ChannelID: conv.ID, Limit: 10}); err != nil {
		t.Fatalf("history with identity down: %v", err)
	}
	// Batch check (read-states query): participant yes, stranger no.
	if ok, _ := checker.CheckBatch(ctx, a, []uuid.UUID{conv.ID}, []string{"VIEW_CHANNEL"}); !ok[conv.ID] {
		t.Fatal("batch: participant must see the DM")
	}
	if ok, _ := checker.CheckBatch(ctx, stranger, []uuid.UUID{conv.ID}, []string{"VIEW_CHANNEL"}); ok[conv.ID] {
		t.Fatal("batch: stranger must not see the DM")
	}

	// Relay: DM events go to both participants' private streams, never rt:ch.
	// next_attempt_at comes from the app clock: poll until all three are due.
	pub := &relay.RecordingPublisher{}
	got := map[string]int{}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if _, err := (&relay.Claimer{Pool: pool, Limit: 100}).ProcessOnce(ctx, pub); err != nil {
			t.Fatal(err)
		}
		got = map[string]int{}
		for _, c := range pub.Calls {
			got[c.Channel]++
		}
		if got["rt:user:"+a.String()] >= 3 {
			break
		}
	}
	if got["rt:ch:"+conv.ID.String()] != 0 || got["rt:user:"+a.String()] < 3 || got["rt:user:"+b.String()] < 3 {
		t.Fatalf("relay channels=%v", got)
	}
}
