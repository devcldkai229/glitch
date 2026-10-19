package integration_test

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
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
}
