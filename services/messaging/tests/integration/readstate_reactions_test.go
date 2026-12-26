package integration_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/messaging/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/messaging/internal/domain/message"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
	"github.com/devcldkai229/glitch/services/messaging/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// migrated starts Postgres, applies every goose migration and returns a pool + sql.DB.
func migrated(t *testing.T) (*pgxpool.Pool, *sql.DB) {
	t.Helper()
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS messaging`); err != nil {
		t.Fatal(err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("messaging.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, db
}

func sendN(t *testing.T, repo *postgres.MessageRepo, community, channel uuid.UUID, n int) []message.Message {
	t.Helper()
	out := make([]message.Message, n)
	author := uuid.Must(uuid.NewV7())
	for i := range out {
		m, err := repo.Send(context.Background(), ports.SendInput{
			MessageID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
			CommunityID: community, ChannelID: channel, AuthorUserID: author,
			ClientMessageID: uuid.Must(uuid.NewV7()), BodyText: fmt.Sprintf("m%d", i),
			BodyFormat: message.BodyFormatPlain, Now: time.Now().UTC(),
		})
		if err != nil {
			t.Fatal(err)
		}
		out[i] = m
	}
	return out
}

func countRows(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func reactionInput(channel, msg, user uuid.UUID, key string) ports.ReactionInput {
	return ports.ReactionInput{
		ReactionID: uuid.Must(uuid.NewV7()), CountID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
		ChannelID: channel, MessageID: msg, UserID: user, Key: key, MaxDistinct: 20, Now: time.Now().UTC(),
	}
}

func TestReactionsAtomicConcurrentAndCapped(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	reacts := postgres.NewReactionRepo(pool)
	community, channel := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	msg := sendN(t, msgs, community, channel, 1)[0]
	const key = "u:👍"

	users := make([]uuid.UUID, 50)
	for i := range users {
		users[i] = uuid.Must(uuid.NewV7())
	}
	outboxBefore := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='reaction.changed'`)

	t.Run("50_concurrent_adds_each_twice", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make(chan error, 2*len(users))
		for _, u := range users {
			for range 2 { // duplicate PUT must not double count
				wg.Add(1)
				go func() {
					defer wg.Done()
					if _, err := reacts.AddReaction(ctx, reactionInput(channel, msg.ID, u, key)); err != nil {
						errs <- err
					}
				}()
			}
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		if c := countRows(t, db, `SELECT count FROM messaging.message_reaction_counts WHERE message_id=$1 AND emoji_key=$2`, msg.ID, key); c != 50 {
			t.Fatalf("count=%d want 50", c)
		}
		if n := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='reaction.changed'`) - outboxBefore; n != 50 {
			t.Fatalf("reaction.changed events=%d want 50 (no event for no-op)", n)
		}
	})

	t.Run("concurrent_remove_and_readd_count_matches_active_rows", func(t *testing.T) {
		var wg sync.WaitGroup
		for i, u := range users {
			wg.Add(2)
			go func() {
				defer wg.Done()
				_, _ = reacts.RemoveReaction(ctx, reactionInput(channel, msg.ID, u, key))
			}()
			go func() {
				defer wg.Done()
				if i%2 == 0 {
					_, _ = reacts.AddReaction(ctx, reactionInput(channel, msg.ID, u, key))
				} else {
					_, _ = reacts.RemoveReaction(ctx, reactionInput(channel, msg.ID, u, key))
				}
			}()
		}
		wg.Wait()
		active := countRows(t, db, `SELECT count(*) FROM messaging.message_reactions WHERE message_id=$1 AND emoji_key=$2 AND active`, msg.ID, key)
		c := countRows(t, db, `SELECT count FROM messaging.message_reaction_counts WHERE message_id=$1 AND emoji_key=$2`, msg.ID, key)
		if c != active {
			t.Fatalf("count=%d active rows=%d", c, active)
		}
	})

	t.Run("distinct_key_cap_and_idor", func(t *testing.T) {
		m2 := sendN(t, msgs, community, channel, 1)[0]
		u := uuid.Must(uuid.NewV7())
		for i := 0; i < 20; i++ {
			out, err := reacts.AddReaction(ctx, reactionInput(channel, m2.ID, u, fmt.Sprintf("u:%c", rune(0x1F600+i))))
			if err != nil || !out.Changed {
				t.Fatalf("emoji %d: %+v %v", i, out, err)
			}
		}
		out, err := reacts.AddReaction(ctx, reactionInput(channel, m2.ID, u, "u:🚀"))
		if err != nil || !out.LimitReached || out.Changed {
			t.Fatalf("21st distinct key must be refused: %+v %v", out, err)
		}
		// An existing key is still allowed for another user.
		out, err = reacts.AddReaction(ctx, reactionInput(channel, m2.ID, uuid.Must(uuid.NewV7()), "u:😀"))
		if err != nil || !out.Changed || out.Count != 2 {
			t.Fatalf("existing key: %+v %v", out, err)
		}
		// History enrichment: grouped per message, first-seen key first, viewer flag.
		dtos, err := msgs.Enrich(ctx, u, []message.Message{m2})
		if err != nil {
			t.Fatal(err)
		}
		rs := dtos[0].Reactions
		if len(rs) != 20 || rs[0].Emoji != "u:😀" || rs[0].Count != 2 || !rs[0].Me || rs[19].Emoji != fmt.Sprintf("u:%c", rune(0x1F600+19)) {
			t.Fatalf("enriched reactions=%+v", rs)
		}
		// The shared page (no viewer) marks nothing as mine; the viewer's own
		// reactions come separately, and only theirs.
		shared, err := msgs.Enrich(ctx, uuid.Nil, []message.Message{m2})
		if err != nil || len(shared[0].Reactions) != 20 || shared[0].Reactions[0].Count != 2 || shared[0].Reactions[0].Me {
			t.Fatalf("shared page: %+v %v", shared, err)
		}
		if mine, err := msgs.MyReactions(ctx, u, []uuid.UUID{m2.ID}); err != nil || len(mine[m2.ID]) != 20 {
			t.Fatalf("my reactions: %v %v", mine, err)
		}
		if none, err := msgs.MyReactions(ctx, uuid.Must(uuid.NewV7()), []uuid.UUID{m2.ID}); err != nil || len(none) != 0 {
			t.Fatalf("a stranger's reactions: %v %v", none, err)
		}
		totals, err := postgres.NewInternalRepo(pool).ReactionTotals(ctx, []uuid.UUID{m2.ID})
		if err != nil || totals[m2.ID] != 21 {
			t.Fatalf("totals: %v %v", totals, err)
		}
		// Message addressed through another channel: not found, nothing written.
		out, err = reacts.AddReaction(ctx, reactionInput(uuid.Must(uuid.NewV7()), m2.ID, u, "u:😀"))
		if err != nil || out.MessageFound || out.Changed {
			t.Fatalf("cross-channel IDOR: %+v %v", out, err)
		}
	})
}

func TestReadCursorAdvanceAndQuery(t *testing.T) {
	pool, db := migrated(t)
	ctx := context.Background()
	msgs := postgres.NewMessageRepo(pool)
	reads := postgres.NewReadStateRepo(pool)
	community, channel, empty := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	user := uuid.Must(uuid.NewV7())
	adv := func(ch uuid.UUID, seq int64) (bool, int64) {
		t.Helper()
		ok, last, err := reads.AdvanceReadCursor(ctx, ports.AdvanceCursorInput{
			CursorID: uuid.Must(uuid.NewV7()), OutboxEventID: uuid.Must(uuid.NewV7()),
			UserID: user, ChannelID: ch, Seq: seq, Now: time.Now().UTC(),
		})
		if err != nil {
			t.Fatal(err)
		}
		return ok, last
	}

	if ok, _ := adv(empty, 5); ok {
		t.Fatal("channel without messages: clamp to 0, no cursor, no event")
	}
	sendN(t, msgs, community, channel, 5)

	if ok, last := adv(channel, 3); !ok || last != 3 {
		t.Fatalf("advance 3: %v %d", ok, last)
	}
	if ok, _ := adv(channel, 2); ok {
		t.Fatal("cursor must never move backwards")
	}
	if ok, _ := adv(channel, 3); ok {
		t.Fatal("same seq is a no-op")
	}
	if ok, last := adv(channel, 1000); !ok || last != 5 {
		t.Fatalf("seq beyond last_seq must clamp to 5, got %v %d", ok, last)
	}
	events := countRows(t, db, `SELECT count(*) FROM messaging.outbox_events WHERE event_type='read_cursor.advanced' AND aggregate_id=$1`, user)
	if events != 2 {
		t.Fatalf("read_cursor.advanced events=%d want 2", events)
	}
	var payloadChannel string
	if err := db.QueryRow(`SELECT payload->>'channel_id' FROM messaging.outbox_events WHERE event_type='read_cursor.advanced' LIMIT 1`).Scan(&payloadChannel); err != nil || payloadChannel != channel.String() {
		t.Fatalf("payload channel_id=%q err=%v (relay needs it)", payloadChannel, err)
	}

	sendN(t, msgs, community, channel, 2) // last_seq = 7
	states, err := reads.QueryReadStates(ctx, user, []uuid.UUID{empty, channel})
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 2 || states[0].ChannelID != empty || states[0].LastSeq != 0 ||
		states[1].LastSeq != 7 || states[1].LastReadSeq != 5 || states[1].LastActivityAt == nil {
		t.Fatalf("states=%+v", states)
	}
}

// TestExplainReadStateAndReactions: the hot statements must not need a Seq Scan
// (enable_seqscan=off; a surviving Seq Scan means no index serves the predicate).
func TestExplainReadStateAndReactions(t *testing.T) {
	pool, db := migrated(t)
	msgs := postgres.NewMessageRepo(pool)
	community, channel := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	msg := sendN(t, msgs, community, channel, 3)[0]
	user := uuid.Must(uuid.NewV7())
	for _, tbl := range []string{"messages", "channel_sequences", "read_cursors", "message_reactions", "message_reaction_counts"} {
		if _, err := db.Exec(`ANALYZE messaging.` + tbl); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	ids := "{" + channel.String() + "}"
	cases := []struct {
		name string
		sql  string
		args []any
	}{
		{"advance_read_cursor", postgres.AdvanceReadCursorSQL, []any{uuid.Must(uuid.NewV7()), user, channel, int64(2), uuid.Must(uuid.NewV7()), now, nil}},
		{"read_states_sequences", postgres.ReadStatesSequencesSQL, []any{ids}},
		{"read_states_cursors", postgres.ReadStatesCursorsSQL, []any{ids, user}},
		{"add_reaction", postgres.AddReactionSQL, []any{msg.ID, channel, user, "u:👍", uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), now, 20, uuid.Must(uuid.NewV7()), nil}},
		{"remove_reaction", postgres.RemoveReactionSQL, []any{msg.ID, channel, user, "u:👍", now, uuid.Must(uuid.NewV7()), nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }() // EXPLAIN ANALYZE executes writes: always roll back
			if _, err := tx.Exec(`SET LOCAL enable_seqscan = off`); err != nil {
				t.Fatal(err)
			}
			rows, err := tx.Query(`EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) `+tc.sql, tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			var plan strings.Builder
			for rows.Next() {
				var line string
				if err := rows.Scan(&line); err != nil {
					t.Fatal(err)
				}
				plan.WriteString(line + "\n")
			}
			rows.Close()
			if strings.Contains(plan.String(), "Seq Scan") {
				t.Fatalf("unexpected Seq Scan:\n%s", plan.String())
			}
			t.Logf("%s:\n%s", tc.name, plan.String())
		})
	}
}
