package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/devcldkai229/glitch/services/identity/migrations"
)

func main() {
	flag.Parse()
	args := flag.Args()
	if len(args) < 1 {
		log.Fatalf("usage: migrate <up|down|status|version>")
	}
	command := args[0]

	dsn := os.Getenv("MIGRATION_DATABASE_URL")
	if dsn == "" {
		log.Fatal("MIGRATION_DATABASE_URL is required")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("open: %v", err)
	}
	defer db.Close()

	if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS identity`); err != nil {
		log.Fatalf("create schema: %v", err)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatalf("dialect: %v", err)
	}
	goose.SetBaseFS(migrations.Files)
	// Version table lives in the owning schema (created above).
	goose.SetTableName("identity.goose_db_version")

	if err := goose.Run(command, db, "."); err != nil {
		log.Fatalf("goose %s: %v", command, err)
	}
	fmt.Printf("goose %s ok\n", command)
}
