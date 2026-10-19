# notification

Notification — preferences, inbox items, delivery attempts.

**Status:** schema + domain entities per GL-ADR-020 (preferences/notifications/deliveries only; automation/webhooks deferred).

## Run locally

```bash
export PORT=8085
go run ./cmd/api
curl -s http://localhost:8085/health/live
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
