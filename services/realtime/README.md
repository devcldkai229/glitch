# realtime

Realtime — WebSocket gateway / fan-out (scaffold only).

**Status:** buildable scaffold only — no business features yet (GL-ADR-018).

## Run locally

```bash
export PORT=8084   # optional; this is the default
go run ./cmd/api
curl -s http://localhost:8084/health/live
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
internal/
  domain/session/
  application/
    features/{subscribe,deliver}/
    ports/
  adapters/
    inbound/http/                 # package httpapi
    outbound/{community,eventbus}/
  config/
  bootstrap/
migrations/
tests/{unit,integration,contract,concurrency}/
```
