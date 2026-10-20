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
| Local Docker Compose | `deploy/docker` + `deploy/gateway` — Traefik file provider, ForwardAuth JWT, six APIs, PostgreSQL 16, Redis, LocalStack (GL-ADR-021) |
| Terraform AWS `live/dev` | Cognito Lite (+ optional Google Hosted UI) on by default; SNS/SQS/S3 modules present but `enable_*=false` (GL-ADR-022/023) |
| AWS Cognito User Pools | Chosen IdP; gateway-auth supports `AUTH_MODE=jwks`; Compose default remains fixture JWT |
| Helm / Kubernetes Gateway API | Not started |
| Real AWS apply | Gated — **no apply without explicit per-operation approval** |

## Target layout (GL-ADR-017)

```text
glitch/
  apps/web/                 # Next.js frontend (Nx project: web)
  services/<name>/          # Independent Go deployables (Nx projects; no cross-service deps)
  tools/                    # CI helpers (affected, gofmt-check)
  deploy/docker/            # Compose: Traefik, Postgres, Redis, LocalStack, Go APIs
  deploy/gateway/           # Traefik static + dynamic file provider
  infra/terraform/          # live/dev (real AWS Cognito + optional SNS/SQS/S3 flags)
  platform/kubernetes/      # Helm / Gateway API (created with first chart)
  contracts/                # OpenAPI / AsyncAPI when contracts exist
  docs/                     # Architecture, requirements, database design
  nx.json / package.json    # Nx workspace root
  .github/                  # Affected CI (web + Go matrix)
```

Do **not** pre-create empty service folders or per-folder README noise. Do **not** recreate `glitch-core`. Community owns channels and RBAC initially. Operational detail lives in this root README + `docs/`.

## Guardrails

- **Local-first:** develop app/data paths on Compose / kind-k3d; verify offline before approved cloud integration. Real Cognito login needs AWS even when the app runs locally (GL-ADR-019).
- **No AWS mutation without approval:** see `.cursor/rules/glitch-aws-change-control.mdc`. Budgets are alerts, not hard caps.
- **PostgreSQL ownership:** one schema/credentials per bounded context; no cross-service SQL joins/writes/FKs.
- **Edge:** Traefik file provider under `deploy/gateway/` + ForwardAuth via `gateway-auth` locally (GL-ADR-021); Traefik + Gateway API + Helm in Kubernetes lab.
- **Auth:** AWS Cognito User Pools only, OIDC Authorization Code + PKCE; no Keycloak (GL-ADR-019). App does not own IdP passwords; Community owns RBAC.
- **Local auth testing:** isolated JWT/JWKS fixtures for offline tests; these are not a login provider or evidence of Cognito integration. Real login needs an explicitly approved Cognito environment and network access. No automatic User Pool provisioning or cloud integration tests.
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
docker compose up -d --build

curl -i http://api.localhost/identity/health/live          # 200, no auth
curl -i http://api.localhost/identity/anything             # 401
# Fixture Bearer (AUTH_MODE=fixture default):
# docker compose exec -T gateway-auth wget -qO- http://127.0.0.1:8080/fixture/token
```

Traefik routes: Host `api.localhost`, PathPrefix `/identity|community|messaging|realtime|notification|subscription`. ForwardAuth → `gateway-auth:8080/forward-auth`. Dashboard: `http://traefik.localhost`.

## Terraform (`live/dev`)

Single AWS root: Cognito email/password (SRP) + Google Hosted UI when enabled; SNS/SQS/S3 modules gated by flags (default off).

| Flag | Default | Notes |
|---|---|---|
| `enable_cognito` | `true` | User Pool Lite, App Client, Hosted UI + Google IdP |
| `enable_messaging` | `false` | SNS/SQS — separate plan + approval |
| `enable_storage` | `false` | S3 — separate plan + approval |

```powershell
cd infra/terraform/live/dev
# Static (no AWS call):
..\..\scripts\tf-dev.ps1 -Profile glitch-dev -ExpectedAccountId 123456789012 init -backend=false
..\..\scripts\tf-dev.ps1 -Profile glitch-dev -ExpectedAccountId 123456789012 validate

# After explicit apply approval + terraform.tfvars (Google secrets, domain_prefix, account):
# ..\..\scripts\tf-dev.ps1 ... plan -out tfplan
# ..\..\scripts\tf-dev.ps1 ... apply tfplan   # type account ID to confirm
```

Compose stays on `AUTH_MODE=fixture` until Cognito JWKS is wired (`deploy/docker/.env.cognito-dev.example`). LocalStack Compose may still run as an emulator container; Terraform no longer owns a LocalStack root.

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
