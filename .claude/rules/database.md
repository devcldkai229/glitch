---
paths:
  - "services/**/migrations/**"
  - "services/**/adapters/outbound/postgres/**"
  - "services/**/tests/integration/**"
  - "deploy/docker/postgres/**"
---

# PostgreSQL — ownership, migrations, GORM vs SQL

Authority: GL-ADR-007 (ownership) and GL-ADR-020 (goose + GORM + pgx). Full review method: `/database-query-review` and `.cursor/skills/glitch-database-design/SKILL.md`.

## Ownership

- Each service owns exactly one schema (`identity`, `community`, `messaging`, `subscription`, `notification`) and its `<svc>_migrate` / `<svc>_app` roles. Table names are always schema-qualified (`identity.user_profiles`); GORM models set `TableName()` the same way.
- Never JOIN, read, write or FK across schemas, even though they share one local cluster. Cross-context data arrives through an API call, an event, or a projection the consumer owns.
- FKs inside one schema are fine and expected; tenant-scoped composite FKs `(community_id, id)` already exist in Community (DR-11).

## Migrations (goose)

- File: `services/<svc>/migrations/NNNNN_description.sql`, next free 5-digit number, with `-- +goose Up` and `-- +goose Down`. Files are embedded by `migrations/embed.go`; the version table is `<schema>.goose_db_version`.
- Forward-only in practice. Never edit a migration that may have been applied (anything on `main` or pushed); write a corrective migration. `Down` sections exist for local resets only; agents never run `migrate down/reset` (the hook blocks it).
- Naming already in use: `chk_<table>_<column>`, `uq_<table>_<cols>`, `fk_<table>_<ref>`, `idx_<table>_<cols>`. Enums are `text` + `CHECK (col IN (...))`, never `CREATE TYPE … AS ENUM`.
- Mutable aggregates: `created_at`, `updated_at timestamptz NOT NULL DEFAULT now()`, `version bigint NOT NULL DEFAULT 1`. Append-only tables carry neither `updated_at` nor `version` (DR-09).
- `CREATE INDEX CONCURRENTLY` needs `-- +goose NO TRANSACTION` in its own file. Large backfills are batched and resumable, never inside a schema migration.
- **No `AutoMigrate`**, anywhere, including tests that claim schema parity.
- A migration changes columns → update `models/`, `mapper.go` and the integration schema test in the same PR.

## GORM or SQL

| Use GORM (`db.Gorm.WithContext(ctx)`) | Use parameterized SQL (`tx.Raw/Exec`, or `db.Pool` pgx) |
|---|---|
| CRUD by PK or unique key; `Select(projectedColumns)` for narrow reads | `SELECT … FOR UPDATE` / `SKIP LOCKED` (see `interest_repo.go`) |
| Simple filtered lists inside one schema | Guarded updates where `RowsAffected` decides the outcome (`UpdateIfVersion`) |
| Ordinary `Transaction(func(tx *gorm.DB) error {…})` | `INSERT … ON CONFLICT`, keyset pagination, CTEs, batch upserts |
| | Measured hot paths (sequence allocation, outbox relay) |

- Raw SQL is not faster by default; justify pgx with a plan or a feature GORM cannot express.
- One business operation = one transaction on **one handle**. Never run a GORM transaction and a separate pgx transaction for the same atomic change; inside `Transaction(func(tx…))` use `tx` for everything.
- Optimistic concurrency: `WHERE id = ? AND version = ?`, `RowsAffected == 0` → domain `ErrConflict`.
- Outbox rows are inserted in the same transaction as the state change (see `preference_repo.go`, `block_repo.go`). No relay exists yet (DRIFT-12).
- No N+1: batch with `WHERE id IN ?` (`FindByIDsProjected`). Never build SQL from user input; sort columns come from a server allowlist.
- Never hold a transaction open across an HTTP, mail, Google or S3 call.

## Indexes

Before adding one: read the migrations for existing UNIQUE constraints and indexes (a UNIQUE already serves lookups on its leading columns), write the exact query (filters, ORDER BY, LIMIT), check selectivity, consider a partial index matching a constant predicate (`WHERE deleted_at IS NULL`, `WHERE published_at IS NULL`), and record the reason in a SQL comment above the index. Performance claims need `EXPLAIN (ANALYZE, BUFFERS)` on non-production data; otherwise call them hypotheses.
