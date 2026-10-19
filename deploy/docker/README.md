# GLITCH local Docker platform

Local-only stack: **Traefik** (file provider from [`../gateway/`](../gateway/)), **gateway-auth**, six Go APIs, **PostgreSQL 16**, **Redis 7**, **LocalStack** (SQS, SNS, S3, Cognito IdP emulator).

No AWS account charges. Do not point this compose at real AWS credentials.

> ADR-017 names `deploy/local/`; this folder is the Compose implementation. Gateway ownership: [GL-ADR-021](../../docs/architecture/architecture-decisions.md). See [../local/README.md](../local/README.md).

## Quick start

```bash
cd deploy/docker
cp .env.example .env
docker compose up -d --build
docker compose ps
```

| Service | Host port (default) | Notes |
|---|---|---|
| Traefik HTTP | `80` | `http://api.localhost/...` |
| Traefik dashboard | `8080` | `http://localhost:8080` or `http://traefik.localhost` |
| gateway-auth | (internal `8080`) | ForwardAuth only — not published |
| identity…subscription | (internal) | Reached only via Traefik |
| PostgreSQL | `5432` | DB `glitch`; schemas + migrate/app roles |
| Redis | `6379` | Cache / presence only — not source of truth |
| LocalStack | `4566` | Edge endpoint for SQS/SNS/S3/cognito-idp |

## API gateway smoke

```bash
# Public health (no Bearer)
curl -i http://api.localhost/identity/health/live

# Protected path without token → 401
curl -i http://api.localhost/identity/anything

# Fixture Bearer (AUTH_MODE=fixture)
TOKEN=$(docker compose exec -T gateway-auth wget -qO- http://127.0.0.1:8080/fixture/token | sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p')
curl -i -H "Authorization: Bearer $TOKEN" http://api.localhost/identity/health/live
```

Full route table: [`../gateway/README.md`](../gateway/README.md).

## PostgreSQL (GORM + pgx)

Init script [`postgres/init/01_schemas_and_roles.sql`](postgres/init/01_schemas_and_roles.sql) creates schemas and roles:

| Schema | Migrate role | App role |
|---|---|---|
| `identity` | `identity_migrate` | `identity_app` |
| `community` | `community_migrate` | `community_app` |
| `messaging` | `messaging_migrate` | `messaging_app` |
| `subscription` | `subscription_migrate` | `subscription_app` |
| `notification` | `notification_migrate` | `notification_app` |
| `realtime` | `realtime_migrate` | `realtime_app` |

Local password default: `glitch_local_dev` (override via `.env`).

Example Identity migrate / runtime URLs (host machine):

```bash
export MIGRATION_DATABASE_URL='postgres://identity_migrate:glitch_local_dev@localhost:5432/glitch?sslmode=disable&search_path=identity'
export DATABASE_URL='postgres://identity_app:glitch_local_dev@localhost:5432/glitch?sslmode=disable&search_path=identity'
cd ../../services/identity
go run ./cmd/migrate up
```

Goose owns DDL (GL-ADR-020). GORM must not AutoMigrate.

Init runs **only on empty volume**. To re-init: `docker compose down -v` (destroys data).

## Redis

Ephemeral cache and future Realtime presence. Core chat/ACL/quota correctness must not depend on Redis.

```bash
redis-cli -h localhost ping
```

## LocalStack

Endpoint: `http://localhost:4566` (host) / `http://localstack:4566` (Compose network).

Enabled services: `sqs`, `sns`, `s3`, `cognito-idp`.

**Resource ownership (GL-ADR-022):** Terraform [`infra/terraform/live/local`](../../infra/terraform/live/local/) creates Cognito / SNS / SQS / S3. The Compose init hook under [`localstack/init/`](localstack/init/) does **not** create those resources (avoids drift).

```powershell
# After LocalStack is healthy:
cd ../../infra/terraform/live/local
..\..\scripts\preflight.ps1
terraform init
terraform plan
# apply only with separate explicit approval
```

Commander Desktop connects to `http://localhost:4566` from the host — it is **not** a Compose service.

```bash
aws --endpoint-url=http://localhost:4566 s3 ls
aws --endpoint-url=http://localhost:4566 sqs list-queues
```

### Cognito note (GL-ADR-019)

- **Real** Cognito User Pools remain the production IdP; creating them needs explicit AWS approval.
- LocalStack `cognito-idp` is an **emulator** with incomplete Community-edition coverage. Prefer offline JWT/JWKS fixtures (`AUTH_MODE=fixture`) for unit/contract tests. Do not treat LocalStack Cognito as proof of Cognito integration.
- Cognito User Pool / App Client and S3 buckets have Terraform `prevent_destroy` — `terraform destroy` will refuse to delete them until lifecycle is intentionally changed.

## Traefik (GL-ADR-021)

Static + dynamic config is owned by [`../gateway/`](../gateway/) (file provider). Services do **not** rely on Docker labels for API path rules. ForwardAuth → `gateway-auth:8080/forward-auth`.

## Stop / reset

```bash
docker compose down       # keep volumes
docker compose down -v    # wipe Postgres / Redis / LocalStack data
```
