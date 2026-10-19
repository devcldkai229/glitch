# subscription

Subscription — plans, entitlements, quota, simulated billing (scaffold + schema).

**Status:** schema + domain entities per GL-ADR-020; no billing features yet.

## Run locally

```bash
export PORT=8086   # optional; this is the default
go run ./cmd/api
curl -s http://localhost:8086/health/live
```

## Migrate

```bash
export MIGRATION_DATABASE_URL='postgres://...@localhost:5432/glitch?search_path=subscription'
go run ./cmd/migrate up
```

## Test

```bash
go test ./tests/unit/...
go test ./tests/integration/...
go build -o bin/api ./cmd/api
```

## Layout

```text
cmd/api/
cmd/migrate/
internal/
  domain/{plan,subscription,entitlement,usage,billing}/
  application/features/  ports/
  adapters/
    inbound/http/                 # package httpapi
    outbound/postgres/{models}/
  config/
  bootstrap/
migrations/
tests/{unit,integration,contract,concurrency}/
```
