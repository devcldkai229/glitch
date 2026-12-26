---
name: implement-go-api
description: Implement or change an HTTP endpoint, use case or repository in a GLITCH Go service (services/identity, community, messaging, notification, subscription, realtime, gateway-auth). Use when the task adds a route, changes request/response shape, adds a use case under internal/application, or needs a new table/query for an API.
---

# Implement a Go API in GLITCH

Conventions are in `.claude/rules/go-services.md`, `.claude/rules/database.md` and `.claude/rules/security-auth.md` (they load when you open the files). This skill is the order of work.

## 1. Locate the owner (stop if unclear)

- Which bounded context owns the fact being read or written? Check `docs/architecture/service-boundaries.md` §2–3 and `docs/architecture/current-repository-map.md`.
- If the endpoint needs another context's data, it calls that service's API or consumes its event. It never queries that schema. If no contract exists, write the contract first and ask the user.
- Trace to an FR ID in `docs/requirements/requirements-index.md` when behavior changes.
- Community/Messaging/Subscription/Notification have schema and domain code but **no** use cases or routes yet. The first endpoint there also creates the HTTP wiring: copy Identity's `mux.go` + `Deps` + `cmd/api/main.go` pattern, then add auth middleware equivalent to Identity's `RequireAccessToken`.

## 2. Read before writing

1. The contract, if one exists (`contracts/`, service `*.md` notes such as `services/identity/BLOCKS.md`).
2. `internal/adapters/inbound/http/mux.go` and a neighbouring handler of the same kind (authenticated `/me/*`, public `/auth/*`, internal `/internal/*`).
3. The nearest similar use case in `internal/application/` and its unit test in `tests/unit/`.
4. The domain package and the migrations for the tables you will touch.

## 3. Implement bottom-up

1. **Schema** (only if needed): new goose file `migrations/NNNNN_*.sql` → GORM model in `adapters/outbound/postgres/models/` → `mapper.go`. Run `/database-query-review` on it.
2. **Domain**: invariants and validation as plain Go in `internal/domain/<aggregate>/`.
3. **Port**: add only the methods the use case needs to `internal/ports/` (or the existing interface).
4. **Repository**: GORM for CRUD, parameterized SQL for locks/guarded updates/keyset/upserts. One transaction per atomic operation; outbox row inside it if the change is an integration fact.
5. **Use case**: `internal/application/<usecase>/` with `Handler`, `Input`, sentinel errors. Actor = principal `(Issuer, Subject)`.
6. **HTTP**: handler func + route in `mux.go`, `Deps` field, wiring in `cmd/api/main.go`. Bound the body, validate, map sentinel errors to status codes.
7. **Edge**: if it is a new path family, add or check the router in `deploy/gateway/dynamic/routes.yml` (public vs `*-protected`).
8. **Web** consumers, if any, are a separate step; hand off per `docs/development/agent-workflow.md` when Cursor owns the UI.

## 4. Tests

- Unit: happy path, invalid input, not found, forbidden/non-ACTIVE, version conflict, and the authz negatives from the security rule. Fakes implement the port.
- Integration (SQL changed): constraint behavior, concurrent writers where a race is possible, goose up on a fresh container.
- Run from the repo root:
  ```bash
  pnpm exec nx run <svc>:lint
  pnpm exec nx run <svc>:vet
  pnpm exec nx run <svc>:test-unit
  pnpm exec nx run <svc>:test-integration   # check output for SKIP (needs Docker)
  pnpm exec nx run <svc>:build
  ```

## 5. Report

List: route(s) and status codes, files changed, migration added (yes/no + number), tests added, commands run with result, anything skipped or unverified (Google sign-in E2E, real mail delivery, Traefik smoke), and whether `current-repository-map.md` was updated.
