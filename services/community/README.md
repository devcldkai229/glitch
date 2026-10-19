# community

Community — channels, memberships, roles, invites, RBAC.

**Status:** schema + domain entities per GL-ADR-020; no feature handlers yet.

## Run locally

```bash
export PORT=8082
go run ./cmd/api
curl -s http://localhost:8082/health/live
```

## Migrate

```bash
export MIGRATION_DATABASE_URL='postgres://...@localhost:5432/glitch'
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
cmd/{api,migrate,outbox-relay}/
internal/
  domain/{community,membership,role,channel,invite}/
  adapters/outbound/postgres/{models}/
migrations/
tests/{unit,integration,contract,concurrency}/
```
