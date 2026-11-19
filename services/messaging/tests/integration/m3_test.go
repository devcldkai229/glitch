package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/communityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/identityclient"
	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/contentdeletion"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/retention"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/sendmessage"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func messageState(t *testing.T, db *sql.DB, id uuid.UUID) (status string, body *string, reason *string) {
	t.Helper()
	if err := db.QueryRow(`SELECT status, body_text, delete_reason FROM messaging.messages WHERE id=$1`, id).Scan(&status, &body, &reason); err != nil {
		t.Fatal(err)
	}
	return status, body, reason
}

// TestContentDeletionTombstonesInBatches: #28 erases one author's content across
// channels in keyset batches and is idempotent on a re-run.
func TestContentDeletionTombstonesInBatches(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	assets := postgres.NewAssetRepo(pool)
	internal := postgres.NewInternalRepo(pool)
	community := uuid.Must(uuid.NewV7())
	chA, chB := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	victim, bystander := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	var victimIDs []uuid.UUID
	for i := 0; i < 7; i++ {
		ch := chA
		if i%2 == 1 {
			ch = chB
		}
		in := sendInput(community, ch, victim, "secret")
		in.Now = time.Now().UTC().Add(time.Duration(i) * time.Millisecond)
		if i == 0 {
			in.AttachmentIDs = []uuid.UUID{uploadedAsset(t, assets, victim, community)}
		}
		m, err := msgs.Send(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		victimIDs = append(victimIDs, m.ID)
	}
	keep, err := msgs.Send(ctx, sendInput(community, chA, bystander, "keep me"))
	if err != nil {
		t.Fatal(err)
	}
	// Edit history, a pin and read cursors that must all go.
	if _, err := msgs.Edit(ctx, chA, victimIDs[0], victim, "secret v2", 1, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO messaging.message_pins (id, channel_id, message_id, pinned_by_user_id, pinned_at) VALUES ($1,$2,$3,$4,now())`,
		uuid.Must(uuid.NewV7()), chA, victimIDs[2], bystander)
	mustExec(t, db, `INSERT INTO messaging.read_cursors (id, user_id, channel_id, last_read_seq, read_at) VALUES ($1,$2,$3,1,now()),($4,$2,$5,1,now())`,
		uuid.Must(uuid.NewV7()), victim, chA, uuid.Must(uuid.NewV7()), chB)
	outboxBefore := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.deleted'`)

	h := &contentdeletion.Handler{Repo: internal}
	cursor, batches, total := "", 0, 0
	for {
		res, err := h.Handle(ctx, contentdeletion.Input{UserID: victim, Cursor: cursor, Limit: 3})
		if err != nil {
			t.Fatal(err)
		}
		batches++
		total += res.Tombstoned
		if res.Done {
			break
		}
		if res.NextCursor == "" || batches > 10 {
			t.Fatalf("batch %d not done but no cursor", batches)
		}
		cursor = res.NextCursor
	}
	if total != 7 || batches != 3 {
		t.Fatalf("tombstoned=%d batches=%d (want 7 in 3)", total, batches)
	}
	for _, id := range victimIDs {
		status, body, reason := messageState(t, db, id)
		if status != "DELETED" || body != nil || reason == nil || *reason != "ACCOUNT_DELETION" {
			t.Fatalf("%s: status=%s body=%v reason=%v", id, status, body, reason)
		}
	}
	if status, body, _ := messageState(t, db, keep.ID); status != "ACTIVE" || body == nil {
		t.Fatal("another author's message was touched")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_revisions WHERE message_id=$1 AND (previous_body IS NOT NULL OR new_body IS NOT NULL)`, victimIDs[0]); n != 0 {
		t.Fatalf("revision bodies kept: %d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_pins WHERE message_id=$1`, victimIDs[2]); n != 0 {
		t.Fatal("pin kept")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.read_cursors WHERE user_id=$1`, victim); n != 0 {
		t.Fatal("read cursors kept")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.uploaded_assets WHERE owner_user_id=$1 AND upload_state='PURGE_PENDING' AND purge_after IS NOT NULL`, victim); n != 1 {
		t.Fatalf("attachment not queued for purge: %d", n)
	}
	events := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.deleted' AND payload->>'reason'='ACCOUNT_DELETION'`)
	if events != 7 || countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.deleted'`)-outboxBefore != 7 {
		t.Fatalf("message.deleted events=%d", events)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.deleted' AND (payload->>'channel_id') IS NULL`); n != 0 {
		t.Fatal("events must carry channel_id for rt:ch routing")
	}

	// Re-run after a lost response: nothing new is tombstoned and no event is emitted.
	res, err := h.Handle(ctx, contentdeletion.Input{UserID: victim, Limit: 50})
	if err != nil || res.Tombstoned != 0 || !res.Done {
		t.Fatalf("idempotent re-run: %+v %v", res, err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.deleted'`) - outboxBefore; n != 7 {
		t.Fatalf("re-run emitted events: %d", n)
	}
}

func oldSend(community, channel, author uuid.UUID, body string, at time.Time) ports.SendInput {
	in := sendInput(community, channel, author, body)
	in.Now = at
	return in
}

// TestRetentionJobStopsAtCutoff: windows walk the channel in seq order and stop
// at the first message newer than the cutoff; the job ends DONE.
func TestRetentionJobStopsAtCutoff(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	repo := postgres.NewInternalRepo(pool)
	community, channel, other, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	old := time.Now().UTC().Add(-30 * 24 * time.Hour)

	var oldIDs, newIDs []uuid.UUID
	for i := 0; i < 10; i++ {
		m, err := msgs.Send(ctx, oldSend(community, channel, author, "old", old.Add(time.Duration(i)*time.Minute)))
		if err != nil {
			t.Fatal(err)
		}
		oldIDs = append(oldIDs, m.ID)
	}
	// One already deleted by its author: retention skips it but the cursor passes it.
	if _, err := msgs.Delete(ctx, channel, oldIDs[3], author, false, uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		m, err := msgs.Send(ctx, sendInput(community, channel, author, "new"))
		if err != nil {
			t.Fatal(err)
		}
		newIDs = append(newIDs, m.ID)
	}
	otherMsg, err := msgs.Send(ctx, oldSend(community, other, author, "other channel", old))
	if err != nil {
		t.Fatal(err)
	}

	enq := &retention.Enqueue{Repo: repo}
	cutoff := time.Now().UTC().Add(-7 * 24 * time.Hour)
	job, err := enq.Handle(ctx, retention.EnqueueInput{CommunityID: community, ChannelID: channel, CutoffAt: cutoff})
	if err != nil {
		t.Fatal(err)
	}
	// Second enqueue keeps one open job and the newest policy wins (looser here).
	looser := cutoff.Add(-24 * time.Hour)
	again, err := enq.Handle(ctx, retention.EnqueueInput{CommunityID: community, ChannelID: channel, CutoffAt: looser})
	if err != nil || again.ID != job.ID || !again.CutoffAt.Equal(looser.Truncate(time.Microsecond)) {
		t.Fatalf("enqueue twice: %+v vs %+v (%v)", again, job, err)
	}
	// A foreign community cannot touch the channel's open job: nothing is written.
	var versionBefore int64
	if err := db.QueryRow(`SELECT version FROM messaging.message_retention_jobs WHERE id=$1`, job.ID).Scan(&versionBefore); err != nil {
		t.Fatal(err)
	}
	if _, err := enq.Handle(ctx, retention.EnqueueInput{CommunityID: uuid.Must(uuid.NewV7()), ChannelID: channel, CutoffAt: time.Now().UTC().Add(-2 * time.Hour)}); err == nil {
		t.Fatal("a foreign community must not reuse the channel's job")
	}
	var versionAfter int64
	var cutoffAfter time.Time
	if err := db.QueryRow(`SELECT version, cutoff_at FROM messaging.message_retention_jobs WHERE id=$1`, job.ID).Scan(&versionAfter, &cutoffAfter); err != nil {
		t.Fatal(err)
	}
	if versionAfter != versionBefore || !cutoffAfter.Equal(looser.Truncate(time.Microsecond)) {
		t.Fatalf("foreign enqueue mutated the job: version %d→%d cutoff=%v", versionBefore, versionAfter, cutoffAfter)
	}

	w := &retention.Worker{Repo: repo, Owner: "it:1", Lease: time.Minute, Window: 4, MaxAttempts: 3}
	ran, err := w.RunOnce(ctx)
	if err != nil || !ran {
		t.Fatalf("run: %v %v", ran, err)
	}
	for i, id := range oldIDs {
		status, body, reason := messageState(t, db, id)
		want := "RETENTION"
		if i == 3 {
			want = "USER"
		}
		if status != "DELETED" || body != nil || reason == nil || *reason != want {
			t.Fatalf("old[%d]: %s %v %v", i, status, body, reason)
		}
	}
	for _, id := range append(newIDs, otherMsg.ID) {
		if status, _, _ := messageState(t, db, id); status != "ACTIVE" {
			t.Fatal("retention deleted a newer message or another channel")
		}
	}
	var state string
	var processed, cursor int64
	if err := db.QueryRow(`SELECT state, processed_count, cursor_seq FROM messaging.message_retention_jobs WHERE id=$1`, job.ID).Scan(&state, &processed, &cursor); err != nil {
		t.Fatal(err)
	}
	if state != "DONE" || processed != 9 || cursor != 10 {
		t.Fatalf("job state=%s processed=%d cursor=%d", state, processed, cursor)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE payload->>'reason'='RETENTION'`); n != 9 {
		t.Fatalf("retention events=%d", n)
	}
	// A finished job frees the slot: a new job starts after the DONE cursor
	// instead of rescanning the channel from seq 0.
	next, err := enq.Handle(ctx, retention.EnqueueInput{CommunityID: community, ChannelID: channel, CutoffAt: cutoff})
	if err != nil || next.ID == job.ID || next.State != "PENDING" || next.CursorSeq != 10 {
		t.Fatalf("new job after DONE: %+v %v", next, err)
	}
	// A channel whose messages belong to another community is refused outright.
	if _, err := enq.Handle(ctx, retention.EnqueueInput{CommunityID: uuid.Must(uuid.NewV7()), ChannelID: other, CutoffAt: cutoff}); err == nil {
		t.Fatal("retention for a channel of another community must be refused")
	}
	// A worker that lost its lease cannot write.
	if _, err := repo.RetentionBatch(ctx, ports.RetentionBatchInput{JobID: next.ID, Owner: "someone-else", Window: 4,
		Lease: time.Minute, EventIDs: make([]uuid.UUID, 4), Now: time.Now().UTC()}); !errors.Is(err, ports.ErrLeaseLost) {
		t.Fatalf("lease check: %v", err)
	}
}

// TestRetentionReclaimsExpiredLease: a crashed worker's job is picked up again.
func TestRetentionReclaimsExpiredLease(t *testing.T) {
	pool, _ := migrated(t)
	ctx := context.Background()
	repo := postgres.NewInternalRepo(pool)
	if _, err := repo.EnqueueRetention(ctx, ports.EnqueueRetentionInput{JobID: uuid.Must(uuid.NewV7()), CommunityID: uuid.Must(uuid.NewV7()),
		ChannelID: uuid.Must(uuid.NewV7()), CutoffAt: time.Now().Add(-48 * time.Hour), Now: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	first, ok, err := repo.ClaimRetention(ctx, "crashed", time.Minute, now)
	if err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	if _, ok, _ := repo.ClaimRetention(ctx, "w2", time.Minute, now.Add(30*time.Second)); ok {
		t.Fatal("a live lease must not be stolen")
	}
	second, ok, err := repo.ClaimRetention(ctx, "w2", time.Minute, now.Add(2*time.Minute))
	if err != nil || !ok || second.ID != first.ID || second.Attempts != 2 {
		t.Fatalf("expired lease must be reclaimed: %+v %v %v", second, ok, err)
	}
}

// TestClearReactionAndPurgeJanitor: #12 clears one key atomically; a deleted
// message's attachment is leased once by the janitor and then marked PURGED.
func TestClearReactionAndPurgeJanitor(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	reactions := postgres.NewReactionRepo(pool)
	assets := postgres.NewAssetRepo(pool)
	internal := postgres.NewInternalRepo(pool)
	community, channel, author, mod := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	m, err := msgs.Send(ctx, sendInput(community, channel, author, "react to me"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := reactions.AddReaction(ctx, reactionInput(channel, m.ID, uuid.Must(uuid.NewV7()), "u:👍")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := reactions.AddReaction(ctx, reactionInput(channel, m.ID, author, "u:🎉")); err != nil {
		t.Fatal(err)
	}
	clear := func() (bool, int64) {
		found, n, err := internal.ClearReaction(ctx, ports.ClearReactionInput{OutboxEventID: uuid.Must(uuid.NewV7()),
			ChannelID: channel, MessageID: m.ID, ActorID: mod, Key: "u:👍", Now: time.Now().UTC()})
		if err != nil {
			t.Fatal(err)
		}
		return found, n
	}
	if found, n := clear(); !found || n != 3 {
		t.Fatalf("clear: found=%v n=%d", found, n)
	}
	var count int64
	if err := db.QueryRow(`SELECT count FROM messaging.message_reaction_counts WHERE message_id=$1 AND emoji_key='u:👍'`, m.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_reactions WHERE message_id=$1 AND emoji_key='u:🎉' AND active`, m.ID); n != 1 {
		t.Fatal("another key was cleared")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='reaction.changed' AND payload->>'op'='clear'`); n != 1 {
		t.Fatalf("clear events=%d", n)
	}
	if found, n := clear(); !found || n != 0 || countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE payload->>'op'='clear'`) != 1 {
		t.Fatal("second clear must be a no-op without an event")
	}
	if found, _, _ := internal.ClearReaction(ctx, ports.ClearReactionInput{OutboxEventID: uuid.Must(uuid.NewV7()),
		ChannelID: uuid.Must(uuid.NewV7()), MessageID: m.ID, ActorID: mod, Key: "u:🎉", Now: time.Now().UTC()}); found {
		t.Fatal("IDOR: message must be scoped to the channel")
	}

	in := sendInput(community, channel, author, "")
	in.AttachmentIDs = []uuid.UUID{uploadedAsset(t, assets, author, community)}
	withFile, err := msgs.Send(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := msgs.Delete(ctx, channel, withFile.ID, author, false, uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	jobs, err := internal.LeasePurge(ctx, 10, time.Minute)
	if err != nil || len(jobs) != 1 || jobs[0].AssetID != in.AttachmentIDs[0] || jobs[0].ObjectKey == "" {
		t.Fatalf("lease: %+v %v", jobs, err)
	}
	if again, _ := internal.LeasePurge(ctx, 10, time.Minute); len(again) != 0 {
		t.Fatal("a leased asset must not be handed out twice")
	}
	if err := internal.MarkPurged(ctx, []uuid.UUID{jobs[0].AssetID}); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.uploaded_assets WHERE id=$1 AND upload_state='PURGED' AND purge_after IS NULL`, jobs[0].AssetID); n != 1 {
		t.Fatal("asset not PURGED")
	}
	// Deleting again (idempotent) must not re-queue a purged asset.
	if _, err := msgs.Delete(ctx, channel, withFile.ID, author, false, uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.uploaded_assets WHERE upload_state='PURGE_PENDING'`); n != 0 {
		t.Fatal("purged asset re-queued")
	}
}

// TestSendRetryAfterLostResponse is F-002: the ACK is lost after COMMIT and the
// client retries with the same client_message_id; it gets the original message
// and nothing is written twice.
func TestSendRetryAfterLostResponse(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	user, channel, community := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	h := &sendmessage.Handler{
		Users: &identityclient.MemoryResolver{Users: map[string]struct {
			ID     uuid.UUID
			Status string
		}{identityclient.Key("iss", "sub"): {ID: user, Status: "ACTIVE"}}},
		Authz: &communityclient.MemoryAuthz{Results: map[string]ports.AuthzResult{
			communityclient.Key(user, channel): {Allowed: true, CommunityID: community, ChannelType: "TEXT", ChannelState: "ACTIVE"},
		}},
		Repo: postgres.NewMessageRepo(pool),
	}
	clientID := uuid.Must(uuid.NewV7())
	in := sendmessage.Input{Issuer: "iss", Subject: "sub", ChannelID: channel, ClientMessageID: clientID, Body: "hello"}
	first, err := h.Handle(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	// The response is dropped here; the client retries.
	retry, err := h.Handle(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if retry.DTO.ID != first.DTO.ID || retry.DTO.Seq != first.DTO.Seq || retry.Created || !retry.Replayed {
		t.Fatalf("retry must return the committed message: first=%+v retry=%+v", first, retry)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE channel_id=$1`, channel); n != 1 {
		t.Fatalf("rows=%d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.created' AND aggregate_id=$1`, first.DTO.ID); n != 1 {
		t.Fatalf("events=%d", n)
	}
	in.Body = "different"
	if _, err := h.Handle(ctx, in); err == nil {
		t.Fatal("same client_message_id with another body must conflict")
	}
}

// TestSendKilledBeforeCommit is F-003: the database connection dies while the
// send is waiting inside its implicit transaction. No ACK, no row, no event,
// no sequence gap.
func TestSendKilledBeforeCommit(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := repo.Send(ctx, sendInput(community, channel, author, "first")); err != nil {
		t.Fatal(err)
	}

	// Hold the channel's sequence row so the next send blocks mid-statement.
	locker, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = locker.Rollback() }()
	if _, err := locker.Exec(`SELECT 1 FROM messaging.channel_sequences WHERE channel_id=$1 FOR UPDATE`, channel); err != nil {
		t.Fatal(err)
	}

	victimPool, err := pgxpool.New(ctx, pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer victimPool.Close()
	killed := sendInput(community, channel, author, "never committed")
	done := make(chan error, 1)
	go func() {
		_, err := postgres.NewMessageRepo(victimPool).Send(ctx, killed)
		done <- err
	}()

	// Wait until the send is blocked on the lock, then terminate its backend.
	deadline := time.Now().Add(10 * time.Second)
	for {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND query ILIKE '%channel_sequences%' AND pid <> pg_backend_pid()`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("send never blocked on the sequence row")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := db.Exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE wait_event_type = 'Lock' AND query ILIKE '%channel_sequences%' AND pid <> pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Fatal("a killed send must not ACK")
	}
	_ = locker.Rollback()

	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE id=$1`, killed.MessageID); n != 0 {
		t.Fatal("phantom message")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_id=$1`, killed.OutboxEventID); n != 0 {
		t.Fatal("phantom event")
	}
	next, err := repo.Send(ctx, sendInput(community, channel, author, "after"))
	if err != nil {
		t.Fatal(err)
	}
	if next.ChannelSeq != 2 {
		t.Fatalf("sequence gap after a killed send: seq=%d", next.ChannelSeq)
	}
}

// TestExplainM3Queries: the new statements walk their intended indexes.
func TestExplainM3Queries(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := postgres.NewMessageRepo(pool).Send(ctx, sendInput(community, channel, author, "seed")); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `
		INSERT INTO messaging.messages (id, community_id, channel_id, channel_seq, author_user_id, client_message_id, body_text, created_at)
		SELECT gen_random_uuid(), $1, c.id, g, gen_random_uuid(), gen_random_uuid(), 'x', now() - (g || ' minutes')::interval
		FROM (SELECT gen_random_uuid() AS id FROM generate_series(1, 40)) c, generate_series(1, 500) g`, community)
	mustExec(t, db, `
		INSERT INTO messaging.messages (id, community_id, channel_id, channel_seq, author_user_id, client_message_id, body_text, created_at)
		SELECT gen_random_uuid(), $1, $2, g, $3, gen_random_uuid(), 'mine', now() - (g || ' minutes')::interval
		FROM generate_series(2, 3000) g`, community, channel, author)
	mustExec(t, db, `INSERT INTO messaging.channel_sequences (id, channel_id, community_id, last_seq)
		SELECT gen_random_uuid(), id, $1, 500 FROM (SELECT DISTINCT channel_id AS id FROM messaging.messages WHERE channel_id <> $2) c`, community, channel)
	for _, tbl := range []string{"messages", "channel_sequences", "uploaded_assets", "message_retention_jobs"} {
		mustExec(t, db, `ANALYZE messaging.`+tbl)
	}
	jobID := uuid.Must(uuid.NewV7())
	mustExec(t, db, `INSERT INTO messaging.message_retention_jobs (id, community_id, channel_id, cursor_seq, cutoff_at, state, lease_owner, lease_until)
		VALUES ($1,$2,$3,100,now(),'RUNNING','o',now()+interval '1 hour')`, jobID, community, channel)
	now := time.Now().UTC()
	ids := make([]uuid.UUID, 500)
	for i := range ids {
		ids[i] = uuid.Must(uuid.NewV7())
	}

	cases := []struct {
		name, sql string
		args      []any
		mustHave  string
	}{
		{"last_seqs", postgres.LastSeqsSQL, []any{[]uuid.UUID{channel, uuid.Must(uuid.NewV7())}}, "uq_channel_sequences_channel_id"},
		{"content_deletion_first", postgres.ContentDeletionFirstSQL, []any{author, nil, uuid.Nil, 200, now, ids}, "idx_messages_author_created"},
		{"content_deletion_after", postgres.ContentDeletionAfterSQL, []any{author, now.Add(-24 * time.Hour), uuid.Must(uuid.NewV7()), 200, now, ids}, "idx_messages_author_created"},
		{"tombstone_cleanup", postgres.TombstoneCleanupSQL, []any{ids[:50]}, messagesPK},
		{"claim_retention", postgres.ClaimRetentionSQL, []any{"o2", 60.0, now}, "idx_message_retention_jobs_open_created"},
		{"retention_batch", postgres.RetentionBatchSQL, []any{jobID, "o", 500, 60.0, now, ids}, "uq_messages_channel_seq"},
		{"lease_purge", postgres.LeasePurgeSQL, []any{50, 60.0}, "idx_uploaded_assets_purge_pending"},
	}
	for _, c := range cases {
		plan := explain(t, db, c.sql, c.args...)
		if strings.Contains(plan, "Seq Scan on messages") {
			t.Fatalf("%s: seq scan on messages\n%s", c.name, plan)
		}
		if !containsAny(plan, strings.Split(c.mustHave, "|")...) {
			t.Fatalf("%s: expected %s\n%s", c.name, c.mustHave, plan)
		}
		t.Logf("%s ok", c.name)
	}
}
