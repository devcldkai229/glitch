package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/application/erasure"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
)

// Account erasure of a heavy author while other members keep chatting and
// the author's own messages are being edited: every message of the author is
// tombstoned, nobody else's is touched, no deadlock surfaces, and the event
// volume is one message.author_purged per (batch, channel) — not per message.
func TestErasurePurgesHeavyAuthorUnderLoad(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	repo := postgres.NewErasureRepo(postgres.NewInternalRepo(pool))
	community, victim, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	channels := []uuid.UUID{uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())}

	const perChannel = 700 // 2100 messages → 5 batches of 500
	var victimMsgs []message.Message
	for _, ch := range channels {
		for i := 0; i < perChannel; i++ {
			m, err := msgs.Send(ctx, sendInput(community, ch, victim, "secret"))
			if err != nil {
				t.Fatal(err)
			}
			if i%50 == 0 {
				victimMsgs = append(victimMsgs, m)
			}
		}
	}
	baseEvents := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events`)

	request := uuid.Must(uuid.NewV7())
	c := &erasure.Consumer{Repo: repo}
	body := []byte(`{"event_type":"identity.user.deletion_started","payload":{"user_id":"` + victim.String() +
		`","request_id":"` + request.String() + `","services":["messaging","community"]}}`)
	for i := 0; i < 3; i++ { // redelivery maps to the same job
		if err := c.HandleMessage(ctx, body); err != nil {
			t.Fatal(err)
		}
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.user_content_purge_jobs WHERE request_id=$1`, request); n != 1 {
		t.Fatalf("jobs: %d", n)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var unexpected []error
	note := func(err error) {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			mu.Lock()
			unexpected = append(unexpected, err)
			mu.Unlock()
		}
	}
	stop := make(chan struct{})
	wg.Add(2)
	go func() { // other members keep sending to the same channels
		defer wg.Done()
		for i := 0; i < 150; i++ {
			if _, err := msgs.Send(ctx, sendInput(community, channels[i%3], other, "hello")); err != nil {
				note(err)
			}
		}
	}()
	go func() { // edits of the author's messages race the tombstones
		defer wg.Done()
		for {
			for _, m := range victimMsgs {
				select {
				case <-stop:
					return
				default:
				}
				_, err := msgs.Edit(ctx, m.ChannelID, m.ID, victim, "edited", m.Version, uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), time.Now().UTC())
				note(err)
			}
		}
	}()

	w := &erasure.Worker{Repo: repo, Owner: "w1", Lease: time.Minute, Batch: postgres.MaxTombstoneBatch, Pause: 5 * time.Millisecond, MaxAttempts: 3}
	ran, err := w.RunOnce(ctx)
	close(stop)
	wg.Wait()
	if err != nil || !ran {
		t.Fatalf("run: %v %v", ran, err)
	}
	if len(unexpected) > 0 {
		t.Fatalf("database errors under load (deadlock?): %v", unexpected[0])
	}

	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE author_user_id=$1 AND status <> 'DELETED'`, victim); n != 0 {
		t.Fatalf("%d messages of the erased author survived", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE author_user_id=$1 AND body_text IS NOT NULL`, victim); n != 0 {
		t.Fatalf("%d bodies survived", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.messages WHERE author_user_id=$1 AND status = 'ACTIVE'`, other); n != 150 {
		t.Fatalf("other member's messages: %d, want 150 untouched", n)
	}
	purged := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.author_purged'`)
	if purged == 0 || purged > 5*len(channels)+len(channels) {
		t.Fatalf("message.author_purged events: %d (want a handful, not one per message)", purged)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='message.deleted' AND created_at > now() - interval '1 hour' AND payload->>'reason' = 'ACCOUNT_DELETION'`); n != 0 {
		t.Fatalf("per-message deleted events: %d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='messaging.user_erasure_completed'`); n != 1 {
		t.Fatalf("completion events: %d", n)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.user_content_purge_jobs WHERE request_id=$1 AND state='DONE'`, request); n != 1 {
		t.Fatal("job must be DONE")
	}
	t.Logf("events: +%d total (%d author_purged) for %d tombstones", countRows(t, db, `SELECT count(*) FROM messaging.outbox_events`)-baseEvents, purged, perChannel*len(channels))

	// A re-emitted deletion_started (completion lost) re-answers without re-running.
	if err := c.HandleMessage(ctx, body); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='messaging.user_erasure_completed'`); n != 2 {
		t.Fatalf("re-emission must answer again: %d", n)
	}
	if ran, _ := w.RunOnce(ctx); ran {
		t.Fatal("a DONE job must not be claimed again")
	}
}
