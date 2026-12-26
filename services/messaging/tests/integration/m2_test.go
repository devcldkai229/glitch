package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
)

func sendInput(community, channel, author uuid.UUID, body string) ports.SendInput {
	return ports.SendInput{
		MessageID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
		CommunityID: community, ChannelID: channel, AuthorUserID: author,
		ClientMessageID: uuid.Must(uuid.NewV7()), BodyText: body,
		BodyFormat: message.BodyFormatPlain, Now: time.Now().UTC(),
	}
}

// TestSendPipelineConcurrency: F-001 (100 duplicates → 1 row) and 50 concurrent
// senders → contiguous seq, both through the 1-RTT implicit-transaction batch.
func TestSendPipelineConcurrency(t *testing.T) {
	pool, db := migrated(t)
	repo := postgres.NewMessageRepo(pool)
	ctx := context.Background()
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	dup := sendInput(community, channel, author, "same")
	var wg sync.WaitGroup
	var mu sync.Mutex
	okCount, dedup := 0, 0
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			in := dup
			in.MessageID, in.OutboxEventID = uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
			_, err := repo.Send(ctx, in)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				okCount++
			case postgres.IsDedupConflict(err):
				dedup++
			default:
				t.Errorf("send: %v", err)
			}
		}()
	}
	wg.Wait()
	if okCount != 1 || dedup != 99 {
		t.Fatalf("ok=%d dedup=%d", okCount, dedup)
	}

	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := repo.Send(ctx, sendInput(community, channel, uuid.Must(uuid.NewV7()), fmt.Sprintf("c%d", i))); err != nil {
				t.Errorf("send %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	var n, minSeq, maxSeq int64
	if err := db.QueryRow(`SELECT count(*), min(channel_seq), max(channel_seq) FROM messaging.messages WHERE channel_id=$1`, channel).Scan(&n, &minSeq, &maxSeq); err != nil {
		t.Fatal(err)
	}
	if n != 51 || minSeq != 1 || maxSeq != 51 {
		t.Fatalf("seq must be gapless 1..51: n=%d min=%d max=%d", n, minSeq, maxSeq)
	}
	if last, _ := repo.LastSeq(ctx, channel); last != 51 {
		t.Fatalf("last_seq=%d", last)
	}
	if got := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.created' AND (payload->>'seq')::bigint BETWEEN 1 AND 51`); got != 51 {
		t.Fatalf("message.created events with seq=%d", got)
	}
}

// TestReplyTargetMustBeSameChannel: reply_to from another channel is refused
// atomically (no seq consumed), closing the reply-preview leak.
func TestReplyTargetMustBeSameChannel(t *testing.T) {
	pool, _ := migrated(t)
	repo := postgres.NewMessageRepo(pool)
	ctx := context.Background()
	community, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	secret, public := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	hidden, err := repo.Send(ctx, sendInput(community, secret, author, "private text"))
	if err != nil {
		t.Fatal(err)
	}
	first, err := repo.Send(ctx, sendInput(community, public, author, "hello"))
	if err != nil {
		t.Fatal(err)
	}
	in := sendInput(community, public, author, "quoting")
	in.ReplyToID = &hidden.ID
	if _, err := repo.Send(ctx, in); !errors.Is(err, ports.ErrReplyInvalid) {
		t.Fatalf("cross-channel reply: %v", err)
	}
	if last, _ := repo.LastSeq(ctx, public); last != 1 {
		t.Fatalf("refused reply consumed a seq: %d", last)
	}
	in = sendInput(community, public, author, "ok reply")
	in.ReplyToID = &first.ID
	m, err := repo.Send(ctx, in)
	if err != nil || m.ChannelSeq != 2 {
		t.Fatalf("same-channel reply: seq=%d err=%v", m.ChannelSeq, err)
	}
	dtos, _ := repo.Enrich(ctx, author, []message.Message{m})
	if dtos[0].ReplyTo == nil || dtos[0].ReplyTo.Snippet != "hello" {
		t.Fatalf("reply preview=%+v", dtos[0].ReplyTo)
	}
}

func TestThreadLifecycle(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	threads := postgres.NewThreadRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	root, err := msgs.Send(ctx, sendInput(community, channel, author, "root"))
	if err != nil {
		t.Fatal(err)
	}
	create := func(rootID, ch, comm uuid.UUID) (ports.Thread, bool, error) {
		name := "design"
		return threads.CreateThread(ctx, ports.CreateThreadInput{
			ThreadID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()), CommunityID: comm,
			ChannelID: ch, RootMessageID: rootID, UserID: author, Name: &name, Now: time.Now().UTC(),
		})
	}

	// 20 concurrent opens of the same root → one thread, one created=true.
	var wg sync.WaitGroup
	var mu sync.Mutex
	ids := map[uuid.UUID]int{}
	createdCount := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			th, created, err := create(root.ID, channel, community)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Errorf("create: %v", err)
				return
			}
			ids[th.ID]++
			if created {
				createdCount++
			}
		}()
	}
	wg.Wait()
	if len(ids) != 1 || createdCount != 1 {
		t.Fatalf("threads=%v created=%d", ids, createdCount)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='thread.created'`); n != 1 {
		t.Fatalf("thread.created events=%d", n)
	}
	var th ports.Thread
	for id := range ids {
		th, _ = threads.GetThread(ctx, id)
	}

	// Refusals: other channel (IDOR), other community (M6), unknown root.
	if _, _, err := create(root.ID, uuid.Must(uuid.NewV7()), community); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("other channel: %v", err)
	}
	other, _ := msgs.Send(ctx, sendInput(community, channel, author, "second root"))
	if _, _, err := create(other.ID, channel, uuid.Must(uuid.NewV7())); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("other community: %v", err)
	}

	// Reply shares the channel seq and bumps counters + thread.updated atomically.
	reply := sendInput(community, channel, author, "in thread")
	reply.ThreadID, reply.ThreadRootID = &th.ID, &root.ID
	rm, err := msgs.Send(ctx, reply)
	if err != nil {
		t.Fatal(err)
	}
	if rm.ChannelSeq != 3 {
		t.Fatalf("reply seq=%d want 3 (shared channel sequence)", rm.ChannelSeq)
	}
	th, _ = threads.GetThread(ctx, th.ID)
	if th.ReplyCount != 1 || th.LastReplySeq == nil || *th.LastReplySeq != 3 {
		t.Fatalf("thread counters=%+v", th)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='thread.updated' AND (payload->>'reply_count')::int = 1`); n != 1 {
		t.Fatalf("thread.updated events=%d", n)
	}
	if _, _, err := create(rm.ID, channel, community); !errors.Is(err, ports.ErrNotThreadable) {
		t.Fatalf("reply as root: %v", err)
	}

	// Main timeline excludes replies; backfill includes them; replies page in order.
	page, _ := msgs.ListBefore(ctx, channel, 1<<62, 50)
	for _, m := range page {
		if m.ID == rm.ID {
			t.Fatal("thread reply leaked into the main timeline")
		}
	}
	if back, _ := msgs.ListAfter(ctx, channel, 0, 50); len(back) != 3 {
		t.Fatalf("backfill must include replies: %d", len(back))
	}
	gotT, replies, err := threads.ListReplies(ctx, th.ID, 0, 50)
	if err != nil || gotT.ID != th.ID || len(replies) != 1 || replies[0].ID != rm.ID {
		t.Fatalf("replies=%v err=%v", replies, err)
	}
	enriched, _ := msgs.Enrich(ctx, author, []message.Message{root})
	if enriched[0].Thread == nil || enriched[0].Thread.ReplyCount != 1 {
		t.Fatalf("root DTO thread summary=%+v", enriched[0].Thread)
	}

	// Lock: stale version conflicts; a reply to a locked thread rolls back (seq included).
	locked := "LOCKED"
	if _, err := threads.UpdateThread(ctx, ports.UpdateThreadInput{ThreadID: th.ID, OutboxEventID: uuid.Must(uuid.NewV7()),
		ExpectedVersion: th.Version - 1, State: &locked, Now: time.Now().UTC()}); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
	upd, err := threads.UpdateThread(ctx, ports.UpdateThreadInput{ThreadID: th.ID, OutboxEventID: uuid.Must(uuid.NewV7()),
		ExpectedVersion: th.Version, State: &locked, ClearName: true, Now: time.Now().UTC()})
	if err != nil || upd.State != "LOCKED" || upd.LockedAt == nil || upd.Name != nil || upd.Version != th.Version+1 {
		t.Fatalf("lock: %+v err=%v", upd, err)
	}
	if _, err := threads.UpdateThread(ctx, ports.UpdateThreadInput{ThreadID: uuid.Must(uuid.NewV7()), ExpectedVersion: 1,
		State: &locked, Now: time.Now().UTC()}); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("missing thread: %v", err)
	}
	seqBefore, _ := msgs.LastSeq(ctx, channel)
	outboxBefore := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events`)
	late := sendInput(community, channel, author, "too late")
	late.ThreadID, late.ThreadRootID = &th.ID, &root.ID
	if _, err := msgs.Send(ctx, late); !errors.Is(err, ports.ErrThreadClosed) {
		t.Fatalf("reply to locked thread: %v", err)
	}
	if seq, _ := msgs.LastSeq(ctx, channel); seq != seqBefore {
		t.Fatalf("locked reply consumed seq %d → %d", seqBefore, seq)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events`); n != outboxBefore {
		t.Fatal("locked reply left outbox rows")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE id=$1`, late.MessageID); n != 0 {
		t.Fatal("locked reply left a message row")
	}
}

func TestThreadListKeyset(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	threads := postgres.NewThreadRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	base := time.Now().UTC().Truncate(time.Second)
	var want []uuid.UUID
	for i := 0; i < 7; i++ {
		root, err := msgs.Send(ctx, sendInput(community, channel, author, fmt.Sprintf("root %d", i)))
		if err != nil {
			t.Fatal(err)
		}
		// Two threads share each timestamp so the id tie-break is exercised.
		at := base.Add(time.Duration(i/2) * time.Second)
		th, _, err := threads.CreateThread(ctx, ports.CreateThreadInput{
			ThreadID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()), CommunityID: community,
			ChannelID: channel, RootMessageID: root.ID, UserID: author, Now: at,
		})
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, th.ID)
	}
	if _, err := db.Exec(`UPDATE messaging.threads SET state='ARCHIVED' WHERE id=$1`, want[0]); err != nil {
		t.Fatal(err)
	}
	want = want[1:]
	var got []ports.Thread
	var after *ports.ThreadCursor
	for pageNo := 0; pageNo < 10; pageNo++ {
		page, err := threads.ListThreads(ctx, channel, "OPEN", after, 3)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, page...)
		if len(page) < 3 {
			break
		}
		last := page[len(page)-1]
		after = &ports.ThreadCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
	}
	if len(got) != len(want) {
		t.Fatalf("keyset returned %d threads, want %d", len(got), len(want))
	}
	seen := map[uuid.UUID]bool{}
	for i, th := range got {
		if seen[th.ID] {
			t.Fatalf("duplicate %s", th.ID)
		}
		seen[th.ID] = true
		if i > 0 {
			prev := got[i-1]
			if th.UpdatedAt.After(prev.UpdatedAt) || (th.UpdatedAt.Equal(prev.UpdatedAt) && th.ID.String() > prev.ID.String()) {
				t.Fatalf("order broken at %d", i)
			}
		}
	}
}

func TestListAroundSeq(t *testing.T) {
	pool, _ := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	threads := postgres.NewThreadRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	all := sendN(t, msgs, community, channel, 30) // seq 1..30
	th, _, err := threads.CreateThread(ctx, ports.CreateThreadInput{ThreadID: uuid.Must(uuid.NewV7()),
		OutboxEventID: uuid.Must(uuid.NewV7()), CommunityID: community, ChannelID: channel,
		RootMessageID: all[0].ID, UserID: author, Now: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	reply := sendInput(community, channel, author, "hidden from timeline")
	reply.ThreadID, reply.ThreadRootID = &th.ID, &all[0].ID
	if _, err := msgs.Send(ctx, reply); err != nil { // seq 31
		t.Fatal(err)
	}

	seqs := func(p ports.AroundPage) []int64 {
		out := make([]int64, len(p.Messages))
		for i, m := range p.Messages {
			out[i] = m.ChannelSeq
		}
		return out
	}
	p, err := msgs.ListAround(ctx, channel, 15, 5, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(seqs(p)); got != "[20 19 18 17 16 15 14 13 12 11]" || !p.HasMoreBefore || !p.HasMoreAfter {
		t.Fatalf("middle: %s before=%v after=%v", got, p.HasMoreBefore, p.HasMoreAfter)
	}
	p, _ = msgs.ListAround(ctx, channel, 2, 5, 5)
	if got := fmt.Sprint(seqs(p)); got != "[7 6 5 4 3 2 1]" || p.HasMoreBefore || !p.HasMoreAfter {
		t.Fatalf("near start: %s before=%v after=%v", got, p.HasMoreBefore, p.HasMoreAfter)
	}
	p, _ = msgs.ListAround(ctx, channel, 31, 3, 3) // anchor is a thread reply: nearest timeline rows
	if got := fmt.Sprint(seqs(p)); got != "[30 29 28]" || !p.HasMoreBefore || p.HasMoreAfter {
		t.Fatalf("at end: %s before=%v after=%v", got, p.HasMoreBefore, p.HasMoreAfter)
	}
}

func TestEditDeleteRevisionsAndPins(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	revs := postgres.NewRevisionRepo(pool)
	pins := postgres.NewPinRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	m, err := msgs.Send(ctx, sendInput(community, channel, author, "v1"))
	if err != nil {
		t.Fatal(err)
	}
	edit := func(body string, ver int64) (message.Message, error) {
		return msgs.Edit(ctx, channel, m.ID, author, body, ver, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), time.Now().UTC())
	}
	e1, err := edit("v2", 1)
	if err != nil || e1.Version != 2 || e1.ContentRevision != 2 || *e1.BodyText != "v2" || e1.EditedAt == nil {
		t.Fatalf("edit1=%+v err=%v", e1, err)
	}
	// F-017: two concurrent edits on the same version → exactly one wins.
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = edit(fmt.Sprintf("race %d", i), 2)
		}(i)
	}
	wg.Wait()
	wins, conflicts := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, postgres.ErrVersionConflict):
			conflicts++
		default:
			t.Fatalf("edit race: %v", err)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatalf("wins=%d conflicts=%d", wins, conflicts)
	}
	if _, err := msgs.Edit(ctx, channel, m.ID, uuid.Must(uuid.NewV7()), "not yours", 3, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), time.Now().UTC()); !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("edit by other user: %v", err)
	}
	if _, err := msgs.Edit(ctx, uuid.Must(uuid.NewV7()), m.ID, author, "other channel", 3, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), time.Now().UTC()); !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("edit via other channel: %v", err)
	}

	found, list, err := revs.ListRevisions(ctx, channel, m.ID, 1<<31-1, 10)
	if err != nil || !found || len(list) != 2 || list[0].Revision != 2 || list[1].Revision != 1 ||
		*list[1].PreviousBody != "v1" || *list[1].NewBody != "v2" {
		t.Fatalf("revisions found=%v list=%+v err=%v", found, list, err)
	}
	if _, page, _ := revs.ListRevisions(ctx, channel, m.ID, 2, 10); len(page) != 1 || page[0].Revision != 1 {
		t.Fatalf("keyset before=2: %+v", page)
	}
	if found, _, _ := revs.ListRevisions(ctx, uuid.Must(uuid.NewV7()), m.ID, 1<<31-1, 10); found {
		t.Fatal("revisions via another channel must be not found")
	}

	// Pin (version untouched), then delete: tombstone wipes revision bodies and the pin.
	pinIn := ports.PinInput{PinID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()), ChannelID: channel,
		MessageID: m.ID, UserID: author, Max: 50, Now: time.Now().UTC()}
	if out, err := pins.Pin(ctx, pinIn); err != nil || !out.Changed {
		t.Fatalf("pin: %+v %v", out, err)
	}
	cur, _ := msgs.GetByIDInChannel(ctx, channel, m.ID)
	if cur.PinnedAt == nil || cur.Version != 3 {
		t.Fatalf("pin must set pinned_at without bumping version: %+v", cur)
	}
	if _, err := edit("after pin", 3); err != nil {
		t.Fatalf("author edit after pin must not conflict: %v", err)
	}
	stranger := uuid.Must(uuid.NewV7())
	if _, err := msgs.Delete(ctx, channel, m.ID, stranger, false, uuid.Must(uuid.NewV7()), time.Now().UTC()); !errors.Is(err, postgres.ErrNotFound) {
		t.Fatalf("delete by stranger: %v", err)
	}
	d, err := msgs.Delete(ctx, channel, m.ID, stranger, true, uuid.Must(uuid.NewV7()), time.Now().UTC())
	if err != nil || d.Status != message.StatusDeleted || d.BodyText != nil || d.PinnedAt != nil ||
		d.DeleteReason == nil || *d.DeleteReason != message.DeleteReasonModerator {
		t.Fatalf("moderator delete=%+v err=%v", d, err)
	}
	if again, err := msgs.Delete(ctx, channel, m.ID, author, false, uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil || again.Version != d.Version {
		t.Fatalf("delete must be idempotent: %+v %v", again, err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_revisions WHERE message_id=$1 AND (previous_body IS NOT NULL OR new_body IS NOT NULL)`, m.ID); n != 0 {
		t.Fatalf("revision bodies must be wiped on delete: %d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_pins WHERE message_id=$1`, m.ID); n != 0 {
		t.Fatal("delete must unpin")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.deleted' AND aggregate_id=$1 AND (payload->>'was_pinned')::bool`, m.ID); n != 1 {
		t.Fatalf("message.deleted events=%d", n)
	}
	if found, _, _ := revs.ListRevisions(ctx, channel, m.ID, 1<<31-1, 10); found {
		t.Fatal("revisions of a deleted message must be not found")
	}
}

// TestPinCapExactUnderConcurrency: 60 concurrent pins against a cap of 50 →
// exactly 50 (advisory lock per channel), list newest first, unpin idempotent.
func TestPinCapExactUnderConcurrency(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	pins := postgres.NewPinRepo(pool)
	community, channel := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	all := sendN(t, msgs, community, channel, 60)
	mod := uuid.Must(uuid.NewV7())
	var wg sync.WaitGroup
	var mu sync.Mutex
	changed, limited := 0, 0
	for i, m := range all {
		wg.Add(1)
		go func(i int, id uuid.UUID) {
			defer wg.Done()
			out, err := pins.Pin(ctx, ports.PinInput{PinID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
				ChannelID: channel, MessageID: id, UserID: mod, Max: 50, Now: time.Now().UTC().Add(time.Duration(i) * time.Millisecond)})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Errorf("pin: %v", err)
				return
			}
			if out.Changed {
				changed++
			}
			if out.LimitReached {
				limited++
			}
		}(i, m.ID)
	}
	wg.Wait()
	if changed != 50 || limited != 10 {
		t.Fatalf("changed=%d limited=%d", changed, limited)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_pins WHERE channel_id=$1`, channel); n != 50 {
		t.Fatalf("pins=%d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE channel_id=$1 AND pinned_at IS NOT NULL`, channel); n != 50 {
		t.Fatalf("pinned_at rows=%d", n)
	}
	list, err := pins.ListPins(ctx, channel, 50)
	if err != nil || len(list) != 50 {
		t.Fatalf("list=%d err=%v", len(list), err)
	}
	if !sort.SliceIsSorted(list, func(i, j int) bool { return list[i].PinnedAt.After(list[j].PinnedAt) }) {
		t.Fatal("pins must be newest first")
	}
	target := list[0].Message.ID
	for i := 0; i < 2; i++ {
		out, err := pins.Unpin(ctx, ports.PinInput{OutboxEventID: uuid.Must(uuid.NewV7()), ChannelID: channel, MessageID: target, UserID: mod, Now: time.Now().UTC()})
		if err != nil || out.Changed != (i == 0) {
			t.Fatalf("unpin %d: %+v %v", i, out, err)
		}
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.unpinned'`); n != 1 {
		t.Fatalf("unpinned events=%d", n)
	}
	if out, _ := pins.Pin(ctx, ports.PinInput{PinID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()), ChannelID: uuid.Must(uuid.NewV7()),
		MessageID: target, UserID: mod, Max: 50, Now: time.Now().UTC()}); out.MessageFound {
		t.Fatal("pin through another channel must not find the message")
	}
}

// TestExplainM2Queries: realistic cardinality (20k messages in one channel, 20%
// thread replies, 50 busy channels, threads, pins, revisions), then every M2 hot
// query must avoid Seq Scan and Sort and use the intended index.
func TestExplainM2Queries(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	msgs := postgres.NewMessageRepo(pool)
	root, err := msgs.Send(ctx, sendInput(community, channel, author, "root"))
	if err != nil {
		t.Fatal(err)
	}
	thread, _, err := postgres.NewThreadRepo(pool).CreateThread(ctx, ports.CreateThreadInput{ThreadID: uuid.Must(uuid.NewV7()),
		OutboxEventID: uuid.Must(uuid.NewV7()), CommunityID: community, ChannelID: channel, RootMessageID: root.ID,
		UserID: author, Now: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `
		INSERT INTO messaging.messages (id, community_id, channel_id, channel_seq, author_user_id, client_message_id, body_text, thread_root_message_id, content_revision)
		SELECT gen_random_uuid(), $1, $2, g, $3, gen_random_uuid(), 'm' || g, CASE WHEN g % 5 = 0 THEN $4::uuid END, 3
		FROM generate_series(2, 20000) g`, community, channel, author, root.ID)
	mustExec(t, db, `UPDATE messaging.channel_sequences SET last_seq = 20000 WHERE channel_id = $1`, channel)
	mustExec(t, db, `
		INSERT INTO messaging.messages (id, community_id, channel_id, channel_seq, author_user_id, client_message_id, body_text)
		SELECT gen_random_uuid(), $1, c.id, g, $2, gen_random_uuid(), 'x'
		FROM (SELECT gen_random_uuid() AS id FROM generate_series(1, 50)) c, generate_series(1, 400) g`, community, author)
	mustExec(t, db, `
		INSERT INTO messaging.threads (id, community_id, channel_id, root_message_id, created_by_user_id, state, updated_at)
		SELECT gen_random_uuid(), $1, $2, m.id, $3, CASE WHEN m.channel_seq % 3 = 0 THEN 'ARCHIVED' ELSE 'OPEN' END,
		       now() - (m.channel_seq || ' seconds')::interval
		FROM messaging.messages m
		WHERE m.channel_id = $2 AND m.thread_root_message_id IS NULL AND m.channel_seq BETWEEN 2 AND 3000`, community, channel, author)
	mustExec(t, db, `
		INSERT INTO messaging.message_pins (id, channel_id, message_id, pinned_by_user_id, pinned_at)
		SELECT gen_random_uuid(), channel_id, id, $2, now() - (channel_seq || ' seconds')::interval
		FROM messaging.messages WHERE channel_id = $1 AND thread_root_message_id IS NULL AND channel_seq BETWEEN 100 AND 160`, channel, author)
	mustExec(t, db, `
		INSERT INTO messaging.message_revisions (id, message_id, revision, editor_user_id, previous_body, new_body, edited_at)
		SELECT gen_random_uuid(), m.id, r, $2, 'a', 'b', now()
		FROM messaging.messages m, generate_series(1, 2) r
		WHERE m.channel_id = $1 AND m.channel_seq <= 4000`, channel, author)
	for _, tbl := range []string{"messages", "threads", "message_pins", "message_revisions", "channel_sequences"} {
		mustExec(t, db, `ANALYZE messaging.`+tbl)
	}
	var target uuid.UUID
	if err := db.QueryRow(`SELECT id FROM messaging.messages WHERE channel_id=$1 AND channel_seq=1001`, channel).Scan(&target); err != nil {
		t.Fatal(err)
	}
	// A long edit history on the target: the case where paging revisions matters.
	mustExec(t, db, `
		INSERT INTO messaging.message_revisions (id, message_id, revision, editor_user_id, previous_body, new_body, edited_at)
		SELECT gen_random_uuid(), $1, r, $2, 'a', 'b', now() FROM generate_series(3, 80) r`, target, author)
	mustExec(t, db, `UPDATE messaging.messages SET content_revision = 81 WHERE id = $1`, target)
	// 2k reactors on the target, 20 keys across the channel: realistic reactor-list stats.
	mustExec(t, db, `
		INSERT INTO messaging.message_reactions (id, message_id, user_id, emoji_key, active, reacted_at)
		SELECT gen_random_uuid(), $1, gen_random_uuid(), 'u:👍', g % 10 <> 0, now() FROM generate_series(1, 2000) g`, target)
	mustExec(t, db, `
		INSERT INTO messaging.message_reactions (id, message_id, user_id, emoji_key, active, reacted_at)
		SELECT gen_random_uuid(), m.id, gen_random_uuid(), 'u:' || chr(128512 + (g % 20)), true, now()
		FROM messaging.messages m, generate_series(1, 3) g
		WHERE m.channel_id = $1 AND m.channel_seq BETWEEN 2 AND 3000`, channel)
	mustExec(t, db, `ANALYZE messaging.message_reactions`)
	mustExec(t, db, `ANALYZE messaging.message_revisions`)
	now := time.Now().UTC()

	cases := []struct {
		name, sql string
		args      []any
		mustHave  string
	}{
		{"send_message", postgres.SendMessageSQL, []any{uuid.Must(uuid.NewV7()), community, channel, uuid.Must(uuid.NewV7()), author,
			uuid.Must(uuid.NewV7()), "hi", "PLAIN", &target, nil, now, int16(0), nil, nil, "USER"}, "uq_channel_sequences_channel_id"},
		{"send_thread_reply", postgres.SendThreadReplySQL, []any{thread.ID, target, channel, now, uuid.Must(uuid.NewV7()), nil}, "threads_pkey"},
		{"list_around", postgres.ListAroundSQL, []any{channel, int64(10000), 26, 26}, "uq_messages_channel_seq"},
		{"list_revisions", postgres.ListRevisionsSQL, []any{target, int32(1 << 30), 21}, "uq_message_revisions_message_revision"},
		{"revision_gate", postgres.RevisionGateSQL, []any{target, channel}, messagesPK},
		{"threads_first_page", postgres.ListThreadsFirstSQL, []any{channel, "OPEN", 21}, "idx_threads_channel_state_updated"},
		{"threads_next_page", postgres.ListThreadsAfterSQL, []any{channel, "OPEN", 21, now.Add(-500 * time.Second), uuid.Must(uuid.NewV7())}, "idx_threads_channel_state_updated"},
		{"thread_replies", postgres.ListThreadRepliesSQL, []any{thread.ID, int64(5000), 51}, "idx_messages_thread_replies"},
		{"create_thread", postgres.CreateThreadSQL, []any{uuid.Must(uuid.NewV7()), community, channel, target, author, nil, now, uuid.Must(uuid.NewV7()), nil}, "uq_threads_root_message_id"},
		{"update_thread", postgres.UpdateThreadSQL, []any{thread.ID, int64(1), nil, false, "LOCKED", now, uuid.Must(uuid.NewV7()), nil}, "threads_pkey"},
		{"pin", postgres.PinSQL, []any{channel, target, uuid.Must(uuid.NewV7()), author, now, 50, uuid.Must(uuid.NewV7()), nil}, "uq_message_pins_channel_message"},
		{"unpin", postgres.UnpinSQL, []any{channel, target, uuid.Must(uuid.NewV7()), now, author, nil}, "uq_message_pins_channel_message"},
		{"list_pins", postgres.ListPinsSQL, []any{channel, 50}, "idx_message_pins_channel_pinned"},
		{"list_reactors", postgres.ListReactorsSQL, []any{target, "u:👍", uuid.Nil, 51}, "Index Only Scan using idx_message_reactions_reactors"},
		{"edit_message", postgres.EditMessageSQL, []any{target, channel, "new", author, int64(1), now, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), nil}, messagesPK},
		{"delete_message", postgres.DeleteMessageSQL, []any{target, channel, author, now, false, uuid.Must(uuid.NewV7()), nil}, messagesPK},
		// Revisions/pins/unpublished bodies are cleared by the second statement of a delete.
		{"tombstone_cleanup", postgres.TombstoneCleanupSQL, []any{[]uuid.UUID{target}}, "uq_message_revisions_message_revision"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := explain(t, db, tc.sql, tc.args...)
			if strings.Contains(plan, "Seq Scan") {
				t.Fatalf("unexpected Seq Scan:\n%s", plan)
			}
			if strings.Contains(plan, "Sort ") || strings.Contains(plan, "Sort\n") {
				t.Fatalf("unexpected Sort node:\n%s", plan)
			}
			if !containsAny(plan, strings.Split(tc.mustHave, "|")...) {
				t.Fatalf("plan must use %s:\n%s", tc.mustHave, plan)
			}
			t.Logf("%s:\n%s", tc.name, plan)
		})
	}
}

// messagesPK: a PK probe on messages may use either the PK or uq_messages_id,
// which duplicates it (MX-1 kept by 00007 because child FKs reference it).
const messagesPK = "messages_pkey|uq_messages_id"

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
}

// explain runs EXPLAIN (ANALYZE, BUFFERS) inside a rolled-back transaction with
// seqscan disabled, so a missing index shows up as a Seq Scan even on small tables.
func explain(t *testing.T, db *sql.DB, q string, args ...any) string {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(`EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) `+q, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var line string
		_ = rows.Scan(&line)
		b.WriteString(line + "\n")
	}
	return b.String()
}

// TestSendMentionsInOneStatement: user, role and @everyone mentions (nullable
// uuid arrays) are inserted by the single unnest statement of the pipeline.
func TestSendMentionsInOneStatement(t *testing.T) {
	pool, db := migrated(t)
	repo := postgres.NewMessageRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	user, role := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	in := sendInput(community, channel, author, "hi")
	in.Mentions = []ports.ParsedMention{
		{Type: message.MentionTypeUser, UserID: &user},
		{Type: message.MentionTypeRole, RoleID: &role},
		{Type: message.MentionTypeEveryone},
		{Type: message.MentionTypeUser, UserID: &user}, // duplicate → ON CONFLICT DO NOTHING
	}
	if _, err := repo.Send(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	var users, roles, everyone int
	if err := db.QueryRow(`
		SELECT count(*) FILTER (WHERE mentioned_user_id = $2), count(*) FILTER (WHERE mentioned_role_id = $3),
		       count(*) FILTER (WHERE mentioned_user_id IS NULL AND mentioned_role_id IS NULL)
		FROM messaging.message_mentions WHERE message_id = $1`, in.MessageID, user, role).Scan(&users, &roles, &everyone); err != nil {
		t.Fatal(err)
	}
	if users != 1 || roles != 1 || everyone != 1 {
		t.Fatalf("mentions users=%d roles=%d everyone=%d", users, roles, everyone)
	}
}

// TestArchivedThreadReopensOnReply: replying to an ARCHIVED thread reopens it in
// the same atomic send; LOCKED keeps refusing.
func TestArchivedThreadReopensOnReply(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	threads := postgres.NewThreadRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	root, err := msgs.Send(ctx, sendInput(community, channel, author, "root"))
	if err != nil {
		t.Fatal(err)
	}
	th, _, err := threads.CreateThread(ctx, ports.CreateThreadInput{ThreadID: uuid.Must(uuid.NewV7()),
		OutboxEventID: uuid.Must(uuid.NewV7()), CommunityID: community, ChannelID: channel,
		RootMessageID: root.ID, UserID: author, Now: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	archived := "ARCHIVED"
	th, err = threads.UpdateThread(ctx, ports.UpdateThreadInput{ThreadID: th.ID, OutboxEventID: uuid.Must(uuid.NewV7()),
		ExpectedVersion: th.Version, State: &archived, Now: time.Now().UTC()})
	if err != nil || th.ArchivedAt == nil {
		t.Fatalf("archive: %+v %v", th, err)
	}
	reply := sendInput(community, channel, author, "revive")
	reply.ThreadID, reply.ThreadRootID = &th.ID, &root.ID
	m, err := msgs.Send(ctx, reply)
	if err != nil {
		t.Fatalf("reply to archived thread: %v", err)
	}
	got, _ := threads.GetThread(ctx, th.ID)
	if got.State != "OPEN" || got.ArchivedAt != nil || got.ReplyCount != 1 || got.LastReplySeq == nil || *got.LastReplySeq != m.ChannelSeq {
		t.Fatalf("reopened thread=%+v", got)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events
		WHERE event_type='thread.updated' AND aggregate_id=$1 AND (payload->>'reopened')::bool AND payload->>'state'='OPEN'`, th.ID); n != 1 {
		t.Fatalf("reopen events=%d", n)
	}
	// A further reply on the now-OPEN thread is not a reopen.
	again := sendInput(community, channel, author, "again")
	again.ThreadID, again.ThreadRootID = &th.ID, &root.ID
	if _, err := msgs.Send(ctx, again); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events
		WHERE event_type='thread.updated' AND aggregate_id=$1 AND NOT (payload->>'reopened')::bool`, th.ID); n != 1 {
		t.Fatalf("plain reply events=%d", n)
	}
	locked := "LOCKED"
	got, _ = threads.GetThread(ctx, th.ID)
	if _, err := threads.UpdateThread(ctx, ports.UpdateThreadInput{ThreadID: th.ID, OutboxEventID: uuid.Must(uuid.NewV7()),
		ExpectedVersion: got.Version, State: &locked, Now: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	late := sendInput(community, channel, author, "locked out")
	late.ThreadID, late.ThreadRootID = &th.ID, &root.ID
	if _, err := msgs.Send(ctx, late); !errors.Is(err, ports.ErrThreadClosed) {
		t.Fatalf("locked reply: %v", err)
	}
}

// TestReactorsKeysetPaging: 120 reactors (+ removed ones) page 50/50/20 by user id.
func TestReactorsKeysetPaging(t *testing.T) {
	pool, _ := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	reactions := postgres.NewReactionRepo(pool)
	community, channel := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	m := sendN(t, msgs, community, channel, 1)[0]
	var removed uuid.UUID
	for i := 0; i < 125; i++ {
		u := uuid.Must(uuid.NewV7())
		if _, err := reactions.AddReaction(ctx, reactionInput(channel, m.ID, u, "u:👍")); err != nil {
			t.Fatal(err)
		}
		if i >= 120 {
			if _, err := reactions.RemoveReaction(ctx, reactionInput(channel, m.ID, u, "u:👍")); err != nil {
				t.Fatal(err)
			}
			removed = u
		}
	}
	seen := map[uuid.UUID]bool{}
	after := uuid.Nil
	var sizes []int
	for {
		found, page, err := reactions.ListReactors(ctx, channel, m.ID, "u:👍", after, 50)
		if err != nil || !found {
			t.Fatalf("found=%v err=%v", found, err)
		}
		sizes = append(sizes, len(page))
		for _, u := range page {
			if seen[u] {
				t.Fatalf("duplicate reactor %s", u)
			}
			seen[u] = true
		}
		if len(page) < 50 {
			break
		}
		after = page[len(page)-1]
	}
	if fmt.Sprint(sizes) != "[50 50 20]" || len(seen) != 120 || seen[removed] {
		t.Fatalf("pages=%v total=%d removedListed=%v", sizes, len(seen), seen[removed])
	}
	if found, _, _ := reactions.ListReactors(ctx, uuid.Must(uuid.NewV7()), m.ID, "u:👍", uuid.Nil, 50); found {
		t.Fatal("reactors through another channel must be not found")
	}
}
