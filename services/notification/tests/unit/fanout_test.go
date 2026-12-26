package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/devcldkai229/glitch/services/notification/internal/adapters/inbound/sqsconsumer"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/notification/internal/application/fanout"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/notification"
	"github.com/devcldkai229/glitch/services/notification/internal/domain/preference"
	"github.com/devcldkai229/glitch/services/notification/internal/ports"
	"github.com/devcldkai229/glitch/services/notification/internal/relay"
	"github.com/google/uuid"
)

func id() uuid.UUID { return uuid.Must(uuid.NewV7()) }

func TestMessageCandidatesDedupeAndAuthor(t *testing.T) {
	t.Parallel()
	author, a, b, c := id(), id(), id(), id()
	ev := notification.MessageEvent{AuthorID: author, MentionUsers: []uuid.UUID{a, author, a},
		ReplyToAuthorID: &a, ThreadRootAuthorID: &b, Everyone: true}
	got := notification.MessageCandidates(ev, []uuid.UUID{c, b})
	want := map[uuid.UUID]notification.Type{a: notification.TypeMention, c: notification.TypeMention, b: notification.TypeMention}
	if len(got) != 3 {
		t.Fatalf("candidates: %+v", got)
	}
	for _, g := range got {
		if want[g.UserID] != g.Type {
			t.Fatalf("%s: %s", g.UserID, g.Type)
		}
	}
	// Reply only: REPLY; the author replying to themself gets nothing.
	got = notification.MessageCandidates(notification.MessageEvent{AuthorID: author, ReplyToAuthorID: &author, ThreadRootAuthorID: &b}, nil)
	if len(got) != 1 || got[0].UserID != b || got[0].Type != notification.TypeReply {
		t.Fatalf("reply: %+v", got)
	}
}

func TestPreviewTruncatesRunesAndWhitespace(t *testing.T) {
	t.Parallel()
	if p := notification.Preview("  hello \n\n world  "); p != "hello world" {
		t.Fatalf("%q", p)
	}
	long := strings.Repeat("ữ", 500)
	p := notification.Preview(long)
	if utf8.RuneCountInString(p) != notification.MaxPreviewRunes || !strings.HasSuffix(p, "…") {
		t.Fatalf("len %d", utf8.RuneCountInString(p))
	}
}

func TestPreferencePrecedenceAndMute(t *testing.T) {
	t.Parallel()
	user, comm, ch := id(), id(), id()
	now := time.Now()
	future, past := now.Add(time.Hour), now.Add(-time.Hour)
	rows := []preference.Preference{
		{UserID: user, ScopeType: preference.ScopeGlobal, DeliverInApp: true, MentionsOnly: true},
		{UserID: user, ScopeType: preference.ScopeCommunity, CommunityID: &comm, DeliverInApp: true},
		{UserID: id(), ScopeType: preference.ScopeGlobal, MuteUntil: &future},
	}
	e := preference.Resolve(rows, user, comm, ch, now)
	if e.Muted || e.MentionsOnly || !e.AllowsActivity(false) {
		t.Fatalf("community beats global: %+v", e)
	}
	rows = append(rows, preference.Preference{UserID: user, ScopeType: preference.ScopeChannel, ChannelID: &ch,
		CommunityID: &comm, DeliverInApp: true, MuteUntil: &past, MentionsOnly: true})
	e = preference.Resolve(rows, user, comm, ch, now)
	if e.Muted || !e.MentionsOnly || e.AllowsActivity(false) || !e.AllowsActivity(true) {
		t.Fatalf("channel beats community, expired mute ignored: %+v", e)
	}
	rows[1].MuteUntil = &future
	if e = preference.Resolve(rows, user, comm, ch, now); !e.Muted || e.AllowsActivity(true) {
		t.Fatalf("a mute on any scope mutes: %+v", e)
	}
	if e = preference.Resolve(nil, user, comm, ch, now); !e.AllowsActivity(false) {
		t.Fatal("no rows → in-app on")
	}
}

// memStore is the part of ports.Store and ports.PreferenceStore fan-out uses.
type memStore struct {
	ports.Store
	rows      map[string]ports.NewNotification
	prefs     []preference.Preference
	changed   map[uuid.UUID]*string
	cancelled int
}

func (m *memStore) Insert(_ context.Context, rows []ports.NewNotification, now time.Time) ([]ports.Item, error) {
	var out []ports.Item
	for _, r := range rows {
		k := r.RecipientID.String() + r.SourceEventID.String() + string(r.Type)
		if _, ok := m.rows[k]; ok {
			continue
		}
		m.rows[k] = r
		out = append(out, ports.Item{ID: r.ID, Type: r.Type, CreatedAt: now})
	}
	return out, nil
}

func (m *memStore) CancelMemberMessages(context.Context, uuid.UUID, uuid.UUID, time.Time) (int64, error) {
	m.cancelled++
	return 0, nil
}

func (m *memStore) OnMessageChanged(_ context.Context, mid uuid.UUID, _ int64, p *string, cancel bool, _ time.Time) (int64, error) {
	if cancel {
		s := "CANCELLED"
		p = &s
	}
	m.changed[mid] = p
	return 1, nil
}

func (m *memStore) ForRecipients(context.Context, []uuid.UUID, *uuid.UUID, *uuid.UUID) ([]preference.Preference, error) {
	return m.prefs, nil
}
func (m *memStore) ListForUser(context.Context, uuid.UUID, *uuid.UUID, int) ([]preference.Preference, error) {
	return nil, nil
}
func (m *memStore) Upsert(context.Context, preference.Preference, *int64, int, time.Time) (preference.Preference, error) {
	return preference.Preference{}, nil
}
func (m *memStore) Delete(context.Context, uuid.UUID, preference.ScopeType, *uuid.UUID, *uuid.UUID) error {
	return nil
}

func envelope(t *testing.T, typ string, payload map[string]any) fanout.Envelope {
	t.Helper()
	raw, _ := json.Marshal(payload)
	body, _ := json.Marshal(map[string]any{"event_id": id().String(), "event_type": typ, "schema_version": 1, "payload": json.RawMessage(raw)})
	env, err := fanout.Decode(body)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func TestFanoutFiltersACLBlocksPrefsAndRedelivery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	author, comm, ch, msg := id(), id(), id(), id()
	ok1, noACL, blocker, muted, roleA, roleB, bigRole, small := id(), id(), id(), id(), id(), id(), id(), id()
	future := time.Now().Add(time.Hour)
	store := &memStore{rows: map[string]ports.NewNotification{}, changed: map[uuid.UUID]*string{},
		prefs: []preference.Preference{{UserID: muted, ScopeType: preference.ScopeChannel, CommunityID: &comm, ChannelID: &ch, MuteUntil: &future, DeliverInApp: true}}}
	allowed := map[uuid.UUID]bool{ok1: true, blocker: true, muted: true, roleA: true, roleB: true}
	comm1 := &communityclient.Memory{Allowed: map[uuid.UUID]map[uuid.UUID]bool{ch: allowed},
		Roles: map[uuid.UUID][]uuid.UUID{small: {roleA, roleB}, bigRole: {id()}}, Truncated: map[uuid.UUID]bool{bigRole: true}}
	blocks := &identityclient.MemoryBlocks{Pairs: map[uuid.UUID]map[uuid.UUID]bool{blocker: {author: true}}}
	h := &fanout.Handler{Store: store, Prefs: store, Community: comm1, Blocks: blocks}

	env := envelope(t, "message.created", map[string]any{
		"id": msg, "channel_id": ch, "community_id": comm, "author_id": author, "body": "hey @all", "seq": 7,
		"mentions": map[string]any{"user_ids": []uuid.UUID{ok1, noACL, blocker, muted}, "role_ids": []uuid.UUID{small, bigRole}, "everyone": true},
	})
	res, err := h.Handle(ctx, env)
	if err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]bool{}
	for _, r := range store.rows {
		got[r.RecipientID] = true
		if r.BodyPreview == nil || *r.BodyPreview != "hey @all" || *r.ObjectSeq != 7 {
			t.Fatalf("row shape: %+v", r)
		}
	}
	if len(res.Inserted) != 3 || !got[ok1] || !got[roleA] || !got[roleB] {
		t.Fatalf("recipients: %v (no ACL, blocker, muted, truncated role and @everyone must be dropped)", got)
	}
	// F-005: redelivery inserts nothing.
	for i := 0; i < 2; i++ {
		if res, err = h.Handle(ctx, env); err != nil || len(res.Inserted) != 0 {
			t.Fatalf("redelivery: %v %d", err, len(res.Inserted))
		}
	}
	// Fail closed: Community down → error, nothing written.
	comm1.Down = true
	env2 := envelope(t, "message.created", map[string]any{"id": id(), "channel_id": ch, "community_id": comm,
		"author_id": author, "mentions": map[string]any{"user_ids": []uuid.UUID{ok1}}})
	if _, err := h.Handle(ctx, env2); !errors.Is(err, ports.ErrUnavailable) {
		t.Fatalf("community down: %v", err)
	}
	comm1.Down, blocks.Down = false, true
	if _, err := h.Handle(ctx, env2); !errors.Is(err, ports.ErrUnavailable) {
		t.Fatalf("identity down: %v", err)
	}
	if len(store.rows) != 3 {
		t.Fatal("no rows on dependency failure")
	}
	// Edit without body (moderated) clears the preview; delete cancels.
	if _, err := h.Handle(ctx, envelope(t, "message.edited", map[string]any{"id": msg, "channel_id": ch, "content_revision": 2})); err != nil || store.changed[msg] != nil {
		t.Fatalf("edit hidden: %v %v", err, store.changed[msg])
	}
	if _, err := h.Handle(ctx, envelope(t, "message.deleted", map[string]any{"id": msg})); err != nil || *store.changed[msg] != "CANCELLED" {
		t.Fatalf("delete: %v", err)
	}
	// SYSTEM: kicked user is told, the moderator is not recorded.
	kicked := id()
	if res, err := h.Handle(ctx, envelope(t, "member.kicked", map[string]any{"community_id": comm, "user_id": kicked, "actor_user_id": author})); err != nil || len(res.Inserted) != 1 {
		t.Fatalf("kicked: %v", err)
	}
	if store.cancelled != 1 {
		t.Fatal("kick must hide the member's message previews of that community")
	}
	if _, err := h.Handle(ctx, envelope(t, "message.edited", map[string]any{"id": msg})); !errors.Is(err, fanout.ErrPoison) {
		t.Fatalf("edit without revision: %v", err)
	}
	for _, r := range store.rows {
		if r.RecipientID == kicked && (r.ActorID != nil || r.Type != notification.TypeSystem) {
			t.Fatalf("system row leaks moderator: %+v", r)
		}
	}
	// Unknown events are acked.
	if res, err := h.Handle(ctx, envelope(t, "reaction.added", map[string]any{})); err != nil || !res.Skipped {
		t.Fatal("unknown event must be skipped")
	}
}

func TestDecodeRejectsPoison(t *testing.T) {
	t.Parallel()
	for _, body := range []string{`{`, `{"event_id":"x","event_type":"message.created"}`,
		`{"event_id":"` + id().String() + `","event_type":"message.created","schema_version":2}`} {
		if _, err := fanout.Decode([]byte(body)); !errors.Is(err, fanout.ErrPoison) {
			t.Fatalf("%s: %v", body, err)
		}
	}
	h := &fanout.Handler{}
	env := envelope(t, "message.created", map[string]any{"id": "nope"})
	if _, err := h.Handle(context.Background(), env); !errors.Is(err, fanout.ErrPoison) {
		t.Fatalf("bad ids: %v", err)
	}
}

func TestRelayRoutesOnlyToRecipient(t *testing.T) {
	t.Parallel()
	user, ch := id(), id()
	for _, typ := range []string{"notification.created", "notification.read"} {
		got, ok := relay.RedisChannelFor(relay.Target{EventType: typ, UserID: user.String(), ChannelID: ch.String()})
		if !ok || got != "rt:user:"+user.String() {
			t.Fatalf("%s → %q", typ, got)
		}
	}
	if _, ok := relay.RedisChannelFor(relay.Target{EventType: "message.created", ChannelID: ch.String()}); ok {
		t.Fatal("other events must not be routed")
	}
}

func TestSQSEndpointLocalOnly(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"https://sqs.ap-southeast-1.amazonaws.com", "http://localstack.example.com:4566", "nope"} {
		if err := sqsconsumer.ValidateLocalEndpoint(bad); err == nil {
			t.Fatalf("%s accepted", bad)
		}
	}
	if err := sqsconsumer.ValidateLocalEndpoint("http://127.0.0.1:4566"); err != nil {
		t.Fatal(err)
	}
	if _, err := sqsconsumer.New(sqsconsumer.Config{Endpoint: "http://127.0.0.1:4566",
		QueueURL: "https://sqs.ap-southeast-1.amazonaws.com/1/q"}); err == nil {
		t.Fatal("real AWS queue URL accepted")
	}
}

// A join request notifies every approver Community named (never the requester,
// never twice); ACTIVE joins and redeliveries insert nothing.
func TestJoinRequestNotifiesApprovers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := &memStore{rows: map[string]ports.NewNotification{}, changed: map[uuid.UUID]*string{}}
	h := &fanout.Handler{Store: store, Prefs: store}
	owner, mod, requester, comm, membership := id(), id(), id(), id(), id()
	env := envelope(t, "member.joined", map[string]any{
		"community_id": comm, "user_id": requester, "membership_id": membership, "status": "PENDING",
		"approver_user_ids": []uuid.UUID{owner, mod, owner, requester},
	})
	res, err := h.Handle(ctx, env)
	if err != nil || len(res.Inserted) != 2 {
		t.Fatalf("inserted=%d err=%v", len(res.Inserted), err)
	}
	for _, r := range store.rows {
		if r.RecipientID == requester || *r.Title != "member.join_requested" || *r.ActorID != requester ||
			*r.ObjectID != membership || *r.CommunityID != comm {
			t.Fatalf("row shape: %+v", r)
		}
	}
	if res, err := h.Handle(ctx, env); err != nil || len(res.Inserted) != 0 {
		t.Fatalf("redelivery: %v %d", err, len(res.Inserted))
	}
	active := envelope(t, "member.joined", map[string]any{
		"community_id": comm, "user_id": id(), "membership_id": id(), "status": "ACTIVE",
	})
	if res, err := h.Handle(ctx, active); err != nil || !res.Skipped {
		t.Fatalf("active join must be skipped: %+v %v", res, err)
	}
	if _, err := h.Handle(ctx, envelope(t, "member.joined", map[string]any{
		"community_id": "x", "user_id": requester, "membership_id": membership, "status": "PENDING",
		"approver_user_ids": []uuid.UUID{owner},
	})); !errors.Is(err, fanout.ErrPoison) {
		t.Fatalf("bad ids must be poison: %v", err)
	}
}

// The requester hears the outcome: approval (member.joined via approve) and
// rejection (member.left reason rejected) each give them one SYSTEM row; other
// joins/leaves give nothing.
func TestJoinOutcomeNotifiesRequester(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := &memStore{rows: map[string]ports.NewNotification{}, changed: map[uuid.UUID]*string{}}
	h := &fanout.Handler{Store: store, Prefs: store}
	user, approver, comm := id(), id(), id()
	check := func(env fanout.Envelope, code string) {
		t.Helper()
		res, err := h.Handle(ctx, env)
		if err != nil || len(res.Inserted) != 1 {
			t.Fatalf("%s: inserted=%d err=%v", code, len(res.Inserted), err)
		}
		for _, r := range store.rows {
			if *r.Title == code && (r.RecipientID != user || *r.ActorID != approver || *r.CommunityID != comm) {
				t.Fatalf("%s row: %+v", code, r)
			}
		}
	}
	check(envelope(t, "member.joined", map[string]any{"community_id": comm, "user_id": user, "membership_id": id(),
		"status": "ACTIVE", "via": "approve", "actor_user_id": approver}), "member.join_approved")
	check(envelope(t, "member.left", map[string]any{"community_id": comm, "user_id": user, "membership_id": id(),
		"reason": "rejected", "actor_user_id": approver}), "member.join_rejected")
	for _, env := range []fanout.Envelope{
		envelope(t, "member.joined", map[string]any{"community_id": comm, "user_id": id(), "membership_id": id(), "status": "ACTIVE"}),
		envelope(t, "member.left", map[string]any{"community_id": comm, "user_id": id(), "membership_id": id()}),
	} {
		if res, err := h.Handle(ctx, env); err != nil || !res.Skipped {
			t.Fatalf("plain join/leave must be skipped: %+v %v", res, err)
		}
	}
}
