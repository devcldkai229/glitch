# messaging

Messaging — durable messages, sequences, outbox.

**Status:** schema + domain entities per GL-ADR-020; no SendMessage handler yet.

## Run locally

```bash
export PORT=8083
go run ./cmd/api
curl -s http://localhost:8083/health/live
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
  domain/{message,sequence,thread,asset,readcursor,retention}/
  adapters/outbound/postgres/{models}/
migrations/
tests/{unit,integration,contract,concurrency}/
```
