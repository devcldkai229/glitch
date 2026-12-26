package integration_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/contentdeletion"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Each race test holds transaction A open on a row, starts B (which must block
// on A's lock), commits A, then checks B's outcome. waitBlocked polls
// pg_stat_activity so the interleaving is deterministic, not timing-based.

func waitBlocked(t *testing.T, db *sql.DB, like string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND query ILIKE $1 AND pid <> pg_backend_pid()`, like).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no backend blocked on %q", like)
}

func beginA(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

func drainQuery(t *testing.T, tx pgx.Tx, q string, args ...any) {
	t.Helper()
	rows, err := tx.Query(context.Background(), q, args...)
	if err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

// TestDeleteWaitingOnEditStillWipesRevision: the edit's revision commits while
// the delete waits for the row lock; the cleanup statement still wipes it.
func TestDeleteWaitingOnEditStillWipesRevision(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	m, err := repo.Send(ctx, sendInput(community, channel, author, "v1 secret"))
	if err != nil {
		t.Fatal(err)
	}

	a := beginA(t, pool)
	drainQuery(t, a, postgres.EditMessageSQL, m.ID, channel, "v2 secret", author, m.Version, time.Now().UTC(),
		uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), nil)

	done := make(chan error, 1)
	go func() {
		_, err := repo.Delete(ctx, channel, m.ID, author, false, uuid.Must(uuid.NewV7()), time.Now().UTC())
		done <- err
	}()
	waitBlocked(t, db, "%status = 'DELETED'%")
	if err := a.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_revisions
		WHERE message_id=$1 AND (previous_body IS NOT NULL OR new_body IS NOT NULL)`, m.ID); n != 0 {
		t.Fatalf("revision bodies survived the delete: %d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events
		WHERE aggregate_id=$1 AND published_at IS NULL AND payload ? 'body'`, m.ID); n != 0 {
		t.Fatalf("unpublished events still carry the body: %d", n)
	}
}

// TestPinWaitingOnDeleteIsRefused: a pin that waits behind a delete must not
// leave a pin row (or pinned_at) on the tombstone.
func TestPinWaitingOnDeleteIsRefused(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	pins := postgres.NewPinRepo(pool)
	community, channel, author, mod := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	m, err := repo.Send(ctx, sendInput(community, channel, author, "pin me"))
	if err != nil {
		t.Fatal(err)
	}
	a := beginA(t, pool)
	drainQuery(t, a, postgres.DeleteMessageSQL, m.ID, channel, author, time.Now().UTC(), false, uuid.Must(uuid.NewV7()), nil)

	type res struct {
		out ports.PinOutcome
		err error
	}
	done := make(chan res, 1)
	go func() {
		out, err := pins.Pin(ctx, ports.PinInput{PinID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
			ChannelID: channel, MessageID: m.ID, UserID: mod, Max: 50, Now: time.Now().UTC()})
		done <- res{out, err}
	}()
	waitBlocked(t, db, "%message_pins%")
	if err := a.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil || r.out.Changed {
		t.Fatalf("pin after delete: %+v %v", r.out, r.err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.message_pins WHERE message_id=$1`, m.ID); n != 0 {
		t.Fatal("pin row left on a tombstone")
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE id=$1 AND pinned_at IS NOT NULL`, m.ID); n != 0 {
		t.Fatal("pinned_at set on a tombstone")
	}
}

// TestRetentionWaitingOnUserDeleteKeepsReason: retention must not re-tombstone
// a message the user deleted while retention waited for the lock.
func TestRetentionWaitingOnUserDeleteKeepsReason(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	internal := postgres.NewInternalRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	old := time.Now().UTC().Add(-30 * 24 * time.Hour)
	m, err := repo.Send(ctx, oldSend(community, channel, author, "old", old))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := internal.EnqueueRetention(ctx, ports.EnqueueRetentionInput{JobID: uuid.Must(uuid.NewV7()), CommunityID: community,
		ChannelID: channel, CutoffAt: time.Now().UTC().Add(-24 * time.Hour), Now: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	job, ok, err := internal.ClaimRetention(ctx, "w1", time.Minute, time.Now().UTC())
	if err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}

	a := beginA(t, pool)
	drainQuery(t, a, postgres.DeleteMessageSQL, m.ID, channel, author, time.Now().UTC(), false, uuid.Must(uuid.NewV7()), nil)
	done := make(chan error, 1)
	go func() {
		ids := make([]uuid.UUID, 10)
		for i := range ids {
			ids[i] = uuid.Must(uuid.NewV7())
		}
		_, err := internal.RetentionBatch(ctx, ports.RetentionBatchInput{JobID: job.ID, Owner: "w1", Window: 10,
			Lease: time.Minute, EventIDs: ids, Now: time.Now().UTC()})
		done <- err
	}()
	waitBlocked(t, db, "%RETENTION%")
	if err := a.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	_, _, reason := messageState(t, db, m.ID)
	if reason == nil || *reason != "USER" {
		t.Fatalf("delete reason overwritten: %v", reason)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.deleted' AND aggregate_id=$1`, m.ID); n != 1 {
		t.Fatalf("message.deleted events=%d (want 1)", n)
	}
}

// TestClearReactionWaitingOnAddKeepsCount: an add that commits while the clear
// waits for the count row keeps its +1, so count matches active rows.
func TestClearReactionWaitingOnAddKeepsCount(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	reactions := postgres.NewReactionRepo(pool)
	internal := postgres.NewInternalRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	m, err := repo.Send(ctx, sendInput(community, channel, author, "x"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := reactions.AddReaction(ctx, reactionInput(channel, m.ID, uuid.Must(uuid.NewV7()), "u:👍")); err != nil {
			t.Fatal(err)
		}
	}
	late := reactionInput(channel, m.ID, uuid.Must(uuid.NewV7()), "u:👍")
	a := beginA(t, pool)
	drainQuery(t, a, postgres.AddReactionSQL, late.MessageID, late.ChannelID, late.UserID, late.Key,
		late.ReactionID, late.CountID, late.Now, late.MaxDistinct, late.OutboxEventID, nil)

	done := make(chan error, 1)
	go func() {
		_, _, err := internal.ClearReaction(ctx, ports.ClearReactionInput{OutboxEventID: uuid.Must(uuid.NewV7()),
			ChannelID: channel, MessageID: m.ID, ActorID: author, Key: "u:👍", Now: time.Now().UTC()})
		done <- err
	}()
	waitBlocked(t, db, "%clear_reaction%")
	if err := a.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.QueryRow(`SELECT count FROM messaging.message_reaction_counts WHERE message_id=$1 AND emoji_key='u:👍'`, m.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	active := countRows(t, db, `SELECT count(*) FROM messaging.message_reactions WHERE message_id=$1 AND emoji_key='u:👍' AND active`, m.ID)
	if count != int64(active) {
		t.Fatalf("count=%d but active rows=%d", count, active)
	}
	// The reaction that survived can still be removed (no negative count).
	late.OutboxEventID = uuid.Must(uuid.NewV7())
	if _, err := reactions.RemoveReaction(ctx, late); err != nil {
		t.Fatalf("remove after clear: %v", err)
	}
}

// TestRestrictedEditKeepsBodyOutOfEvents: §5.2 — a non-VISIBLE body never
// reaches realtime/SNS through message.edited.
func TestRestrictedEditKeepsBodyOutOfEvents(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	m, err := repo.Send(ctx, sendInput(community, channel, author, "before"))
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `UPDATE messaging.messages SET moderation_state='RESTRICTED' WHERE id=$1`, m.ID)
	if _, err := repo.Edit(ctx, channel, m.ID, author, "after", m.Version, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events
		WHERE event_type='message.edited' AND aggregate_id=$1 AND payload->>'body' IS NOT NULL`, m.ID); n != 0 {
		t.Fatal("restricted body leaked into message.edited")
	}
}

// TestContentDeletionScrubsUnpublishedEvents: #28 removes the body from events
// that the relay has not published yet (e.g. while SNS is down).
func TestContentDeletionScrubsUnpublishedEvents(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	repo := postgres.NewMessageRepo(pool)
	community, channel, author := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	m, err := repo.Send(ctx, sendInput(community, channel, author, "erase me"))
	if err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE aggregate_id=$1 AND payload ? 'body'`, m.ID); n != 1 {
		t.Fatalf("precondition: message.created carries the body (%d)", n)
	}
	h := &contentdeletion.Handler{Repo: postgres.NewInternalRepo(pool)}
	if _, err := h.Handle(ctx, contentdeletion.Input{UserID: author}); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE aggregate_id=$1 AND payload ? 'body'`, m.ID); n != 0 {
		t.Fatal("unpublished message.created still carries the deleted body")
	}
}
