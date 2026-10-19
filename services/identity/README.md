# identity

Identity — app-owned user profile projection; Cognito is the IdP.

**Status:** schema + domain entities per GL-ADR-020; no Cognito integration yet.

## Run locally

```bash
export PORT=8081
go run ./cmd/api
curl -s http://localhost:8081/health/live
```

## Migrate

```bash
export MIGRATION_DATABASE_URL='postgres://...@localhost:5432/glitch'
go run ./cmd/migrate up
```

Goose SQL under `migrations/` is the schema source of truth (no GORM AutoMigrate). Indexes added later on non-empty tables should use `CREATE INDEX CONCURRENTLY` with `-- +goose NO TRANSACTION`.

## Test

```bash
go test ./tests/unit/...
go test ./tests/integration/...   # schema tests skip if Docker unavailable
go build -o bin/api ./cmd/api
```

## Layout

```text
cmd/{api,migrate}/
internal/
  domain/{userprofile,session,accountdeletion}/
  adapters/
    inbound/http/
    outbound/postgres/{models}/
  config/
migrations/   # goose embedded SQL
tests/{unit,integration,contract,concurrency}/
```
