# GLITCH local Docker platform

Local-only stack: **Traefik**, **PostgreSQL 16**, **Redis 7**, **LocalStack** (SQS, SNS, S3, Cognito IdP emulator).

No AWS account charges. Do not point this compose at real AWS credentials.

> ADR-017 names `deploy/local/`; this folder is the Compose implementation. See [../local/README.md](../local/README.md).

## Quick start

```bash
cd deploy/docker
cp .env.example .env
docker compose up -d
docker compose ps
```

| Service | Host port (default) | Notes |
|---|---|---|
| Traefik HTTP | `80` | Entry for future API/WS labels |
| Traefik dashboard | `8080` | `http://localhost:8080` or `http://traefik.localhost` |
| PostgreSQL | `5432` | DB `glitch`; schemas + migrate/app roles |
| Redis | `6379` | Cache / presence only — not source of truth |
| LocalStack | `4566` | Edge endpoint for SQS/SNS/S3/cognito-idp |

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

Ephemeral cache and future Realtime presence. Core chat/ACL/quota correctness must not depend on Redis (GL-ADR / database skill).

```bash
redis-cli -h localhost ping
```

## LocalStack

Endpoint: `http://localhost:4566`

Enabled services: `sqs`, `sns`, `s3`, `cognito-idp`.

Bootstrap script creates local buckets/queues under [`localstack/init/`](localstack/init/).

```bash
# Example (requires awslocal or aws cli with --endpoint-url)
aws --endpoint-url=http://localhost:4566 s3 ls
aws --endpoint-url=http://localhost:4566 sqs list-queues
```

### Cognito note (GL-ADR-019)

- **Real** Cognito User Pools remain the production IdP; creating them needs explicit AWS approval.
- LocalStack `cognito-idp` is an **emulator** with incomplete Community-edition coverage. Prefer offline JWT/JWKS fixtures for unit/contract tests. Do not treat LocalStack Cognito as proof of Cognito integration.

## Traefik

Docker provider watches the `glitch` network. When Go/Next containers are added, attach labels, for example:

```yaml
labels:
  - traefik.enable=true
  - traefik.http.routers.identity.rule=Host(`api.localhost`) && PathPrefix(`/identity`)
  - traefik.http.services.identity.loadbalancer.server.port=8081
```

WebSocket routes use the same HTTP entrypoint; sticky sessions only if a future design requires them.

## Stop / reset

```bash
docker compose down       # keep volumes
docker compose down -v    # wipe Postgres / Redis / LocalStack data
```
