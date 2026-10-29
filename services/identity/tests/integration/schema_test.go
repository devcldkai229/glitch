package integration_test

import (
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres/models"
	"github.com/devcldkai229/glitch/services/identity/internal/domain/userprofile"
	"github.com/devcldkai229/glitch/services/identity/migrations"
)

func TestSchemaMigrationsAndConstraints(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("identity.goose_db_version")

	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS identity`); err != nil {
		t.Fatalf("precreate schema: %v", err)
	}
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	if err := goose.DownTo(db, ".", 0); err != nil {
		t.Fatalf("goose down: %v", err)
	}
	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS identity`); err != nil {
		t.Fatalf("precreate schema again: %v", err)
	}
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose up again: %v", err)
	}

	gdb, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("gorm: %v", err)
	}

	now := time.Now().UTC()
	p1 := userprofile.Profile{
		ID: uuid.Must(uuid.NewV7()), OIDCIssuer: "https://issuer.example/pool", OIDCSubject: "sub-a",
		Handle: "Alice", HandleNormalized: "alice", DisplayName: "Alice",
		Status: userprofile.UserStatusActive, ProfileVisibility: userprofile.VisibilityPublic,
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	if err := gdb.Create(pgadapter.ProfileToModel(p1)).Error; err != nil {
		t.Fatalf("create profile: %v", err)
	}

	pDup := p1
	pDup.ID = uuid.Must(uuid.NewV7())
	pDup.Handle = "Bob"
	pDup.HandleNormalized = "bob"
	if err := gdb.Create(pgadapter.ProfileToModel(pDup)).Error; err == nil {
		t.Fatal("expected unique oidc violation")
	}

	pHandle := p1
	pHandle.ID = uuid.Must(uuid.NewV7())
	pHandle.OIDCSubject = "sub-b"
	pHandle.Handle = "alice2"
	pHandle.HandleNormalized = "alice"
	if err := gdb.Create(pgadapter.ProfileToModel(pHandle)).Error; err == nil {
		t.Fatal("expected unique handle_normalized violation")
	}

	var loaded models.UserProfile
	if err := gdb.First(&loaded, "id = ?", p1.ID).Error; err != nil {
		t.Fatalf("load: %v", err)
	}
	got := pgadapter.ProfileFromModel(loaded)
	if got.HandleNormalized != "alice" || got.OIDCSubject != "sub-a" {
		t.Fatalf("unexpected loaded profile: %+v", got)
	}
}
