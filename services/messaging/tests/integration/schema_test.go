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
}
