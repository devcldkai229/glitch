package integration_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/devcldkai229/glitch/services/messaging/migrations"
)

func TestMessagingSchemaConstraints(t *testing.T) {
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

	ch := uuid.Must(uuid.NewV7())
	comm := uuid.Must(uuid.NewV7())
	author := uuid.Must(uuid.NewV7())
	client := uuid.Must(uuid.NewV7())
	msg1 := uuid.Must(uuid.NewV7())

	_, err = db.Exec(`
		INSERT INTO messaging.messages (
			id, community_id, channel_id, channel_seq, author_user_id, client_message_id, body_text
		) VALUES ($1,$2,$3,1,$4,$5,'hi')`, msg1, comm, ch, author, client)
	if err != nil {
		t.Fatalf("insert message: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO messaging.messages (
			id, community_id, channel_id, channel_seq, author_user_id, client_message_id, body_text
		) VALUES ($1,$2,$3,1,$4,$5,'dup seq')`,
		uuid.Must(uuid.NewV7()), comm, ch, author, uuid.Must(uuid.NewV7()))
	if err == nil {
		t.Fatal("expected unique channel_seq violation")
	}

	_, err = db.Exec(`
		INSERT INTO messaging.messages (
			id, community_id, channel_id, channel_seq, author_user_id, client_message_id, body_text
		) VALUES ($1,$2,$3,2,$4,$5,'dup client')`,
		uuid.Must(uuid.NewV7()), comm, ch, author, client)
	if err == nil {
		t.Fatal("expected unique client_message_id violation")
	}

	// 00007: outbox next_attempt_at NOT NULL + MX-6 thread replies index
	var nextNotNull bool
	err = db.QueryRow(`
		SELECT is_nullable = 'NO'
		FROM information_schema.columns
		WHERE table_schema='messaging' AND table_name='outbox_events' AND column_name='next_attempt_at'`).Scan(&nextNotNull)
	if err != nil {
		t.Fatal(err)
	}
	if !nextNotNull {
		t.Fatal("outbox next_attempt_at should be NOT NULL after 00007")
	}

	var idxExists bool
	err = db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname='messaging' AND indexname='idx_messages_thread_replies'
		)`).Scan(&idxExists)
	if err != nil {
		t.Fatal(err)
	}
	if !idxExists {
		t.Fatal("expected idx_messages_thread_replies from 00007")
	}

	// 00008: scanner lease columns (match models.UploadedAsset)
	var leaseCols int
	if err := db.QueryRow(`
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema='messaging' AND table_name='uploaded_assets'
		  AND ((column_name='scan_attempts' AND is_nullable='NO') OR (column_name='scan_lease_until' AND is_nullable='YES'))`).Scan(&leaseCols); err != nil {
		t.Fatal(err)
	}
	if leaseCols != 2 {
		t.Fatalf("expected scan_attempts NOT NULL + scan_lease_until NULL from 00008, got %d", leaseCols)
	}

	// 00009: assert_true raises GL001 with the code as message (send pipeline).
	if _, err := db.Exec(`SELECT messaging.assert_true(true, 'OK')`); err != nil {
		t.Fatalf("assert_true(true) must pass: %v", err)
	}
	for _, v := range []string{"false", "NULL"} {
		_, err := db.Exec(`SELECT messaging.assert_true(` + v + `, 'THREAD_CLOSED')`)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "GL001" || pgErr.Message != "THREAD_CLOSED" {
			t.Fatalf("assert_true(%s) err=%v", v, err)
		}
	}

	// 00014/00015: direct messages. community_id is nullable on the stream
	// tables (match models.Message / ChannelSequence / UploadedAsset), and the
	// scope CHECK is validated.
	var nullable int
	if err := db.QueryRow(`
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema='messaging' AND column_name='community_id' AND is_nullable='YES'
		  AND table_name IN ('messages', 'channel_sequences', 'uploaded_assets')`).Scan(&nullable); err != nil {
		t.Fatal(err)
	}
	if nullable != 3 {
		t.Fatalf("expected community_id nullable on 3 stream tables after 00014, got %d", nullable)
	}
	var validated int
	if err := db.QueryRow(`
		SELECT count(*) FROM pg_constraint
		WHERE convalidated AND conname IN ('chk_messages_scope', 'fk_messages_direct_conversation',
		  'chk_uploaded_assets_scope', 'fk_uploaded_assets_direct_conversation')`).Scan(&validated); err != nil {
		t.Fatal(err)
	}
	if validated != 4 {
		t.Fatalf("expected 4 validated DM constraints after 00015, got %d", validated)
	}
	lo, hi := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()) // v7: lo < hi
	if _, err := db.Exec(`INSERT INTO messaging.direct_conversations (id, user_low_id, user_high_id, created_by_user_id)
		VALUES ($1, $2, $3, $2)`, uuid.Must(uuid.NewV7()), hi, lo); err == nil {
		t.Fatal("expected chk_direct_conversations_pair_order to reject low > high")
	}
	dm := uuid.Must(uuid.NewV7())
	if _, err := db.Exec(`INSERT INTO messaging.direct_conversations (id, user_low_id, user_high_id, created_by_user_id)
		VALUES ($1, $2, $3, $2)`, dm, lo, hi); err != nil {
		t.Fatal(err)
	}
	insertDM := func(withConversation bool) error {
		id := uuid.Must(uuid.NewV7())
		var conv any
		if withConversation {
			conv = dm
		}
		_, err := db.Exec(`INSERT INTO messaging.messages (id, community_id, channel_id, channel_seq, author_user_id,
			client_message_id, body_text, body_format, kind, status, attachments_count, created_at, updated_at, direct_conversation_id)
			VALUES ($1, NULL, $2, 1, $3, $1, 'hi', 'PLAIN', 'USER', 'ACTIVE', 0, now(), now(), $4)`, id, dm, lo, conv)
		return err
	}
	if err := insertDM(false); err == nil {
		t.Fatal("expected chk_messages_scope to reject a community-less message without a conversation")
	}
	if err := insertDM(true); err != nil {
		t.Fatalf("DM message rejected: %v", err)
	}
	// 00016/00017: DM threads allowed; the replaced constraints are validated.
	var v2 int
	if err := db.QueryRow(`SELECT count(*) FROM pg_constraint WHERE convalidated
		AND conname IN ('chk_messages_scope', 'chk_threads_scope', 'fk_threads_direct_conversation')`).Scan(&v2); err != nil || v2 != 3 {
		t.Fatalf("validated 00016 constraints=%d err=%v", v2, err)
	}
}
