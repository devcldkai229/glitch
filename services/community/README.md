# community

Community & Access — channels, memberships, RBAC (scaffold only).

**Status:** buildable scaffold only — no business features yet (GL-ADR-018).

## Run locally

```bash
export PORT=8082   # optional; this is the default
go run ./cmd/api
curl -s http://localhost:8082/health/live
```

## Test

```bash
go test ./tests/unit/...
go test ./tests/integration/...
go build -o bin/api ./cmd/api
```

## Layout

- `cmd/api` — process entrypoint
- `internal/bootstrap` — env config
- `internal/httpserver` — HTTP mux (`GET /health/live`)
- `tests/unit` — fast unit tests
- `tests/integration` — HTTP smoke via `httptest`
