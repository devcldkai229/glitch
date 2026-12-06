# GLITCH — Engineering Instructions for Coding Agents

Shared by every coding agent (Claude Code, Cursor, Codex). Claude-specific setup is in [CLAUDE.md](CLAUDE.md); Cursor's in `.cursor/rules/`. Keep this file short; put detail in the linked docs.

GLITCH is an AI-native real-time community platform (Discord-inspired, not a clone). It is **local-first**: most of the documented architecture is still a target. **Code decides what exists.** Start from [docs/architecture/current-repository-map.md](docs/architecture/current-repository-map.md); known doc/code conflicts are in [architecture-drift.md](docs/architecture/architecture-drift.md).

## Where things are

| Path | What |
|---|---|
| `apps/web` | Next.js 16 App Router UI **and** BFF (GL-ADR-026). Read `apps/web/AGENTS.md` first: this Next.js differs from training data |
| `services/<svc>` | Independent Go 1.25 services, one `go.mod` each: `gateway-auth` (ForwardAuth), `identity` (implemented), `community`/`messaging`/`notification`/`subscription` (schema + domain only), `realtime` (health only) |
| `services/<svc>/migrations` | goose SQL, the only schema authority |
| `services/search`, `libs/py/glitch_ai` | Python 3.12 AI service (Search & Ask, AI-2) and its shared library: uv workspace (`pyproject.toml`, `uv.lock`), FastAPI, goose migrations, Elasticsearch, Ollama (GL-ADR-029/030) |
| `contracts/` | API contracts (`auth-login.md`, `search-api.md`, `events-search.md`) and `proto/` (gRPC) |
| `deploy/docker`, `deploy/gateway` | Compose (Postgres 17, Redis, LocalStack sns/sqs/s3, Traefik) and Traefik routes |
| `infra/terraform/live/dev` | **REAL AWS** (Cognito). `live/local` = LocalStack only |
| `docs/architecture/architecture-decisions.md` | ADR register; Accepted ADRs override older docs and the Word baselines |

## Commands

```bash
pnpm install
pnpm exec nx run <svc>:lint|vet|test-unit|test-integration|build   # Go; gateway-auth has no test-integration
pnpm exec nx run web:lint|typecheck|test-unit|build
uv sync; pnpm exec nx run glitch-ai|search:lint|typecheck|test-unit   # Python; search also test-integration
pnpm exec nx show projects --affected --base=main --head=HEAD
cd apps/web && node --test --experimental-strip-types src/lib/<file>.test.ts   # one web unit test file
cd deploy/docker && docker compose up -d                               # local infra
pnpm services:run | services:stop | services:logs                     # host Go APIs (PowerShell)
```

Integration tests use testcontainers and **skip** without Docker. Read the output for `SKIP` before reporting a pass.

## Architecture invariants

- One bounded context per service. A service never imports another service's `internal/`, never reads or writes another schema, never adds a cross-schema FK or JOIN. Cross-context references are stable IDs plus API/event contracts.
- Layering inside a service: `domain` (no GORM, HTTP, AWS imports) ← `application/<usecase>` (talks to ports) ← `adapters/{inbound,outbound}`. Wiring lives in `cmd/api/main.go`.
- **Community** is the authorization authority for communities, channels, roles and membership. Identity owns profiles and the `(issuer, subject)` mapping. Realtime is a delivery boundary, never a source of truth.
- Messaging: message + sequence + outbox commit in one transaction before ACK; idempotency on `(channel_id, author_id, client_message_id)`.
- The BFF aggregates, shapes and times out; it is never the authority for permissions or writes.
- No `glitch-core`, no `access-service`, no per-table services, no empty service skeletons. A new deployable needs an ADR.
- Ask before implementing Open ADRs (P01–P10) or irreversible product policy.

## Database

- goose migrations under the owning service; forward-only. Never edit a migration that has been applied; add a corrective one.
- GORM for CRUD and simple queries; parameterized SQL (GORM `Raw` or pgx) for locking, guarded updates, keyset paging and hot paths. GORM and pgx share one pool. One atomic operation = one transaction on one handle. **Never AutoMigrate.**
- Enums are `text + CHECK`; IDs are UUIDv7 generated in Go; mutable aggregates carry `version` for optimistic concurrency.
- No index without the query it serves; check existing UNIQUE/indexes first.

## Security

- Actor identity comes only from a verified Cognito **access** token (`token_use=access`, `client_id`, issuer, RS256, expiry). Never trust a client-supplied user ID, a NextAuth session JWT as an API token, or forwarded headers that do not match the verified claims.
- Authentication (Cognito) ≠ authorization (domain checks in the owning service). Fail closed when the authority is unavailable.
- Never log or persist bearer/refresh tokens, passwords, secrets or private message bodies. Refresh tokens never reach browser JS.
- Commit only `*.example` env files with placeholders. Never read or print `.env`, `*.tfstate`, `terraform.tfvars` or keys. See [docs/security/secrets-handling.md](docs/security/secrets-handling.md).

## Infrastructure safety (non-negotiable)

Agents never run: `terraform apply|destroy|import|state|refresh`, `tf-dev.ps1 apply`, AWS CLI mutations (LocalStack included), `kubectl`/`helm` mutations, `migrate down|reset`, `DROP`/`TRUNCATE`, `docker compose down -v` or `docker volume rm`, force-push, `reset --hard`, PR merges or deployments. Prepare the command and plan; the human runs it after approval for that exact operation. Allowed: `terraform fmt`, `init -backend=false`, `validate`, reading `.tf` files. A `terraform plan` against `live/dev` uses real AWS credentials; ask first. Full policy: `.cursor/rules/glitch-aws-change-control.mdc`.

## Working with other agents

Claude and Cursor (and Codex worktrees) work in parallel. One agent per branch/worktree; never edit a file another session is changing; never discard uncommitted work you did not create; never merge or force-push. Workflow and handoff checklist: [docs/development/agent-workflow.md](docs/development/agent-workflow.md).

## Definition of Done

1. Change sits inside one owner's boundary, or the cross-boundary contract is written down.
2. Migrations are forward-only and match GORM models; no AutoMigrate.
3. Authz has negative tests (wrong user, missing token, inactive account) where relevant.
4. `nx run` targets for every touched project pass. Report the commands run, skipped tests and anything unverified (for example "Cognito E2E not run").
5. `current-repository-map.md` / `architecture-drift.md` updated when status changed. No secrets in the diff.
