package integration_test

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/testenv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/devcldkai229/glitch/services/publishing/migrations"
)

// migrated starts Postgres 17, applies every goose migration and returns a
// pool. It skips (does not fail) when Docker is unavailable.
func migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	var c *tcpostgres.PostgresContainer
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("docker panic: %v", r)
			}
		}()
		c, err = tcpostgres.Run(ctx, "postgres:17-alpine@sha256:266d3c257594e195b309ae9d1805e54c788f1d7b375f56bf6c367aac6c917e7b",
			tcpostgres.WithDatabase("glitch"), tcpostgres.WithUsername("glitch"), tcpostgres.WithPassword("glitch"),
			testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second)))
	}()
	if err != nil {
		testenv.Unavailable(t, "postgres container", err)
	}
	t.Cleanup(func() { _ = c.Terminate(ctx) })
	dsn, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS publishing`); err != nil {
		t.Fatal(err)
	}
	_ = goose.SetDialect("postgres")
	goose.SetBaseFS(migrations.Files)
	goose.SetTableName("publishing.goose_db_version")
	if err := goose.Up(db, "."); err != nil {
		t.Fatalf("goose: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
