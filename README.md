# GLITCH

AI-native real-time community and collaboration platform (Discord-inspired experience, not a Discord clone).

This repository is **local-first**. Docs and Cursor guidance describe the target architecture; code that does not exist yet is not implemented.

## What exists today

| Area | Status |
|---|---|
| Curated architecture / requirements / database docs | Present under `docs/` |
| Cursor rules and skills | Present under `.cursor/` |
| Next.js web scaffold | `apps/web` (demo UI; Credentials auth stub, not production OIDC) |
| Go microservices | `identity`, `community`, `messaging`, `realtime`, `notification`, `subscription`, `gateway-auth` — health APIs; core five have goose schemas + domain entities (GL-ADR-020); feature handlers not yet |
| Nx monorepo | Root Nx graph + affected CI — only changed projects run; Go services matrix in parallel |
| Local Docker Compose | `deploy/docker` — PostgreSQL 17, Redis, Traefik and LocalStack with SNS/SQS/S3; Go APIs via `--profile apps` (GL-ADR-021/022) |
| Terraform roots | `live/dev` owns real AWS (every module gated off by default; Cognito retired, GL-ADR-065); `live/local` owns disposable LocalStack SNS/SQS/S3 (GL-ADR-022/023) |
| Authentication | Identity issues the tokens (GL-ADR-065): argon2id passwords, email codes, Google code + PKCE, RS256 access tokens (JWKS at `/.well-known/jwks.json`), rotating refresh tokens. gateway-auth and every service verify with that JWKS. Cognito was retired (pool deleted 2026-12-05) |
| Helm / Kubernetes Gateway API | Not started |
| Real AWS apply | Gated — **no apply without explicit per-operation approval** |

## Target layout (GL-ADR-017)

```text
glitch/
  apps/web/                 # Next.js frontend (Nx project: web)
  services/<name>/          # Independent Go deployables (Nx projects; no cross-service deps)
  tools/                    # CI helpers (affected, gofmt-check)
  deploy/docker/            # Compose: Postgres/Redis/LocalStack (default); Traefik + Go APIs optional profile
  deploy/gateway/           # Traefik static + dynamic file provider
  infra/terraform/          # live/dev (real AWS) + live/local (LocalStack SNS/SQS/S3)
  platform/kubernetes/      # Helm / Gateway API (created with first chart)
  contracts/                # OpenAPI / AsyncAPI when contracts exist
  docs/                     # Architecture, requirements, database design
  nx.json / package.json    # Nx workspace root
  .github/                  # Affected CI (web + Go matrix)
```

Do **not** pre-create empty service folders or per-folder README noise. Do **not** recreate `glitch-core`. Community owns channels and RBAC initially. Operational detail lives in this root README + `docs/`.

## Guardrails

- **Local-first:** develop app/data paths on Compose / kind-k3d; verify offline before approved cloud integration. Sign-in runs fully locally: Identity is the token issuer (GL-ADR-065), no cloud IdP.
- **No AWS mutation without approval:** see `.cursor/rules/glitch-aws-change-control.mdc`. Budgets are alerts, not hard caps.
- **PostgreSQL ownership:** one schema/credentials per bounded context; no cross-service SQL joins/writes/FKs.
- **Edge:** Traefik file provider under `deploy/gateway/` + ForwardAuth via `gateway-auth` locally (GL-ADR-021); Traefik + Gateway API + Helm in Kubernetes lab.
- **Auth:** Identity authenticates and signs the tokens (GL-ADR-065, replaces the provider part of GL-ADR-019); no Keycloak, no paid IdP without an ADR and a cost estimate. Community owns RBAC. Contract: [docs/architecture/auth-login.md](docs/architecture/auth-login.md).
- **Auth testing:** test keys and JWKS fixtures live in `tests/` only; runtime never trusts them. The signing key lives outside the repo (`AUTH_SIGNING_KEY_FILE`).
- **Secrets:** never commit `.env`, keys, or cloud credentials. Commit only `.env.example` placeholders. See [docs/security/secrets-handling.md](docs/security/secrets-handling.md).

## Documentation map

| Doc | Role |
|---|---|
| [docs/architecture/architecture-decisions.md](docs/architecture/architecture-decisions.md) | Living ADR register (overrides superseded Word sections) |
| [docs/architecture/system-overview.md](docs/architecture/system-overview.md) | High-level system map |
| [docs/architecture/service-boundaries.md](docs/architecture/service-boundaries.md) | Ownership and deployable order |
| [docs/database/database-overview.md](docs/database/database-overview.md) | Candidate data ownership (not physical DDL) |
| [docs/security/secrets-handling.md](docs/security/secrets-handling.md) | Env/keys hygiene: what to commit, local workflow, incident rotate-first |
| [docs/requirements/requirements-index.md](docs/requirements/requirements-index.md) | FR / NFR / failure catalogue index |
| [docs/architecture/current-repository-map.md](docs/architecture/current-repository-map.md) | What is implemented today, per component (code-verified) |
| [docs/architecture/architecture-drift.md](docs/architecture/architecture-drift.md) | Known conflicts between docs and code |
| [docs/development/agent-workflow.md](docs/development/agent-workflow.md) | Parallel Claude/Cursor/Codex work: worktrees, file lanes, handoff |
| [AGENTS.md](AGENTS.md) · [CLAUDE.md](CLAUDE.md) · [.claude/README.md](.claude/README.md) | Coding-agent instructions and the Claude Code harness |
| `docs/GLITCH_01..04_*/` | Machine-readable conversions of source Word baselines |

When Word baselines conflict with Accepted ADRs, **ADRs win**.

## Nx (local)

```bash
pnpm install
pnpm exec nx graph                          # dependency graph UI
pnpm exec nx show projects --affected --base=main --head=HEAD
pnpm exec nx run identity:test-unit
pnpm exec nx run-many -t="lint,vet,test-unit,test-integration,build" --projects=identity,community --parallel=3
pnpm run ci:all                            # full suite (rare)
```

Go services are **independent** in the graph (no implicit deps). Changing only `services/messaging` runs CI for `messaging` only — not identity/community/web — unless you also touch shared globals (`nx.json`, root `package.json`, CI workflow).

## Web app (local)

```bash
cd apps/web
pnpm install
pnpm dev
```

Copy `apps/web/.env.example` to `.env.local` and set secrets locally (`openssl rand -hex 32`). Never commit `.env.local`.

## Local Compose + gateway

```bash
cd deploy/docker
cp .env.example .env
# Postgres / Redis / LocalStack / Traefik (Go APIs stay on the host):
docker compose up -d

pnpm services:run           # gateway-auth :8080 + APIs :8081–8086 (hidden; logs in tools/run-logs)
pnpm services:run:visible   # same, but one PowerShell window per service (live logs)
pnpm services:migrate       # goose up for each service that has .env + cmd/migrate
pnpm services:restart       # stop → migrate → run
pnpm services:logs          # tail all run-logs (or: pnpm services:logs -- identity)
pnpm services:stop          # stop host listeners on 8080–8086
curl -i http://api.localhost/identity/health/live
# Register (Identity mails a code; Mailpit UI at http://localhost:8025 in dev):
# curl -i http://api.localhost/identity/auth/register -H "Content-Type: application/json" \
#   -d "{\"email\":\"you@example.com\",\"password\":\"StrongPass12\"}"
# curl -i http://api.localhost/identity/auth/verify-email -H "Content-Type: application/json" \
#   -d "{\"email\":\"you@example.com\",\"code\":\"123456\",\"ticket\":\"<verification_ticket>\"}"
# Sign-in goes through the web BFF (/api/auth/password-login); /identity/auth/login is blocked at the edge.
# Access token (Bearer) — lazy-provisions profile:
# curl -i http://api.localhost/identity/me -H "Authorization: Bearer <access_token>"
# Dashboard: http://traefik.localhost  (host port 8088)
```

Flow: register/verify (public) → Identity; sign-in through the BFF → Identity issues access + refresh tokens → Traefik ForwardAuth → each service re-verifies the JWT → `user_profiles` via `/me`.
CI (`nx run identity:test-unit|test-integration|build`) fakes mail, Google and S3; no AWS cost.
Web: `NEXT_PUBLIC_API_URL=http://api.localhost`; sign up, verify with the mailed code, sign in, then `/onboarding`.
Optional all-in-Docker APIs: `docker compose --profile apps up -d --build` (stop `pnpm services` first — same ports).

### LocalStack SNS/SQS/S3

Create the local event and storage resources with the isolated local Terraform root:

```powershell
cd infra/terraform/live/local
terraform init
terraform apply
terraform output
```

Commander connection:

| Setting | Value |
|---|---|
| Endpoint | `http://localhost:4566` |
| Region | `ap-southeast-1` |
| Access key / secret | `test` / `test` |
| S3 addressing | Path-style |

The root creates one SNS topic, four main SQS queues with four DLQs and SNS subscriptions, plus two private S3 buckets. The exact names and queue URLs are available through `terraform output`.

LocalStack resources are disposable. After recreating/resetting its container or volume, run `terraform apply` in `live/local` again; Terraform will restore the declared resources without touching `live/dev` or real AWS.

## Terraform (`live/dev`, real AWS)

The real AWS root no longer has Cognito (GL-ADR-065: Identity issues the tokens; pool deleted 2026-12-05). Its SNS/SQS/S3 modules remain gated off; local resources belong to `live/local` and must not be enabled here.

| Flag | Default | Notes |
|---|---|---|
| `enable_messaging` | `false` | SNS/SQS — separate plan + approval |
| `enable_storage` | `false` | S3 — separate plan + approval |

```powershell
cd infra/terraform/live/dev
# Static (no AWS call):
..\..\scripts\tf-dev.ps1 -Profile glitch-dev -ExpectedAccountId 123456789012 init -backend=false
..\..\scripts\tf-dev.ps1 -Profile glitch-dev -ExpectedAccountId 123456789012 validate

# After explicit apply approval + terraform.tfvars (profile, account):
# ..\..\scripts\tf-dev.ps1 ... plan -out tfplan
# ..\..\scripts\tf-dev.ps1 ... apply tfplan   # type account ID to confirm
```

For real authentication, use `AUTH_MODE=jwks` with Identity's JWKS (`pnpm services:env` writes `AUTH_ISSUER`, `AUTH_CLIENT_ID`, `JWKS_URL`; GL-ADR-065). LocalStack deliberately exposes only SNS, SQS and S3; it is never the GLITCH identity provider.

## Secrets (quick)

```bash
# OK to commit          Forbidden
apps/web/.env.example   apps/web/.env.local
services/*/.env.example  .env, *.pem, secrets/, *.tfstate
```

Before push: confirm `git status` does not list secret files; see [secrets-handling](docs/security/secrets-handling.md).

## Contributing

1. Open a small PR against `main`.
2. Trace work to FR/NFR IDs when changing behavior (see PR template).
3. Prefer vertical slices: Identity → Community → Messaging → Realtime.
4. Ask before implementing Open ADRs (P01–P10) or irreversible product policy.
5. Do not force-add ignored secret files; rotate immediately if a secret is leaked.
