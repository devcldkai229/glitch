---
paths:
  - "services/**/*.go"
  - "services/**/go.mod"
  - "services/**/project.json"
---

# Go services — conventions taken from `services/identity`

Identity is the reference implementation; copy its shapes, not the empty templates in older docs. Deeper guidance: `.cursor/skills/glitch-go-microservices/SKILL.md`.

## Shape of a use case

- One package per use case: `internal/application/<verbnoun>/` (e.g. `updateprofile`, `createblock`).
- A `Handler` struct whose fields are ports (`Repo ports.ProfileRepository`, `Accounts ports.CredentialProvider`) plus an optional `Now func() time.Time` for tests.
- `func (h *Handler) Handle(ctx context.Context, in Input) (Out, error)`; `Input` carries `Issuer`/`Subject` from the principal, never a client user ID for "me" operations.
- Package-level sentinel errors named `ErrInvalidInput`, `ErrNotFound`, `ErrForbidden`, `ErrConflict`, … with the message prefix `"<package>: …"`. Wrap lower errors with `fmt.Errorf("<pkg>: <op>: %w", err)`.
- Check account status (`userprofile.UserStatusActive`) before mutations, as existing handlers do.
- Existing use cases import `adapters/outbound/postgres` for `ErrNotFound` (DRIFT-11). Keep doing that when calling those repos, but new repositories should return a sentinel declared in `internal/ports`. Do not refactor the old ones in passing.

## HTTP adapter

- stdlib `http.ServeMux` with method patterns in `internal/adapters/inbound/http/mux.go`: `mux.Handle("PATCH /me", authMW(http.HandlerFunc(handlePatchMe(deps.UpdateProfile))))`.
- New handler dependency → field on `httpapi.Deps` → constructed in `cmd/api/main.go`.
- Errors go through `writeError(w, status, code, message)` → `{"error": code, "message": msg}`. Map sentinel errors to status in the adapter; never echo `err.Error()` from SQL, mail, Google or S3.
- Bound bodies (`http.MaxBytesReader`), validate input, cap `limit` (existing lists default 20, max 50) and use keyset cursors, not OFFSET.
- Routes behind `RequireAccessToken` read the actor with `auth.PrincipalFrom(r.Context())`. Internal routes use `RequireInternalKey`. Public routes are `/auth/*`, `/.well-known/*` (JWKS, discovery) and `/health/live` only.

## Go hygiene

- `context.Context` first on every I/O call; never store it in a struct. Outbound clients have explicit timeouts (the JWKS client uses 10s; Next.js BFF calls use 15s).
- No goroutines in the request path without a bound and a cancellation path. Shared caches use a mutex (see `internal/auth/verify.go`).
- Logging is stdlib `log`. Never log tokens, passwords, emails, internal keys or request bodies.
- Config comes from env in `internal/config`; fail fast at startup on invalid values.
- Add an interface only at a real boundary (repo, credentials/tokens, S3, email, Google) or test seam. No factories, generic repositories or CQRS layers.
- `gofmt` is enforced (CI `lint` target and a post-edit hook). `go vet ./...` must be clean.

## Tests

- `tests/unit` (package `unit_test`): in-memory fakes of ports (see `memProfileRepo` in `tests/unit/onboarding_test.go`), `httptest` for handlers, `t.Parallel()`. S3, mail and Google are always faked; tests never call AWS or Google.
- `tests/integration` (package `integration_test`): testcontainers Postgres, goose up, real SQL. It **skips** without Docker; say so if it skipped.
- For every authz-relevant change, add negative tests: missing token, other user's resource, non-ACTIVE account, stale `version`.
- Run: `pnpm exec nx run <svc>:vet` and `:test-unit` (plus `:test-integration` when SQL changed).

## Adding a new service (needs an ADR first)

Copy an existing `project.json`; add the name to `tools/ci-affected.mjs` (`GO_PROJECTS`) and `tools/services.ps1` (port); add routes in `deploy/gateway/dynamic/routes.yml`, a schema and roles in `deploy/docker/postgres/init/01_schemas_and_roles.sql`, a Compose `apps` profile entry, and update `docs/architecture/current-repository-map.md`.
