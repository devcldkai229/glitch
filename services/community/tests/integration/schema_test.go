package integration_test

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/devcldkai229/glitch/services/community/migrations"
)

func TestCommunitySchemaConstraints(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS community`); err != nil {
		t.Fatal(err)
	}
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("community.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	id := uuid.Must(uuid.NewV7())
	_, err = db.Exec(`
		INSERT INTO community.communities (
			id, owner_user_id, slug, slug_normalized, name, visibility, join_policy, state, member_count, member_limit
		) VALUES ($1,$2,'demo','demo','Demo','PUBLIC','OPEN','ACTIVE',0,10)`,
		id, uuid.Must(uuid.NewV7()))
	if err != nil {
		t.Fatalf("insert community: %v", err)
	}

	_, err = db.Exec(`UPDATE community.communities SET member_count = 11 WHERE id = $1`, id)
	if err == nil {
		t.Fatal("expected member_count check violation")
	}

	roleID := uuid.Must(uuid.NewV7())
	b := make([]byte, 128)
	for i := range b {
		b[i] = '0'
	}
	b[127] = '1'
	ones := string(b)
	_, err = db.Exec(`
		INSERT INTO community.community_roles (
			id, community_id, name, priority, allow_bits, deny_bits, is_default, is_managed
		) VALUES ($1,$2,'mod',1,$3::bit(128),$3::bit(128),false,false)`,
		roleID, id, ones)
	if err == nil {
		t.Fatal("expected overlapping allow/deny check violation")
	}
}
