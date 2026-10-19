package integration_test

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/devcldkai229/glitch/services/notification/migrations"
)

func TestNotificationSchemaConstraints(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS notification`); err != nil {
		t.Fatal(err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("notification.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	userID := uuid.Must(uuid.NewV7())
	_, err = db.Exec(`
		INSERT INTO notification.notification_preferences (
			id, user_id, scope_type, community_id, channel_id
		) VALUES ($1,$2,'GLOBAL',NULL,NULL)`, uuid.Must(uuid.NewV7()), userID)
	if err != nil {
		t.Fatalf("pref global: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO notification.notification_preferences (
			id, user_id, scope_type, community_id, channel_id
		) VALUES ($1,$2,'GLOBAL',$3,NULL)`,
		uuid.Must(uuid.NewV7()), userID, uuid.Must(uuid.NewV7()))
	if err == nil {
		t.Fatal("expected scope consistency check violation")
	}
}
