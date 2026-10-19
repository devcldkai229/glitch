# deploy/local

Per [GL-ADR-017](../../docs/architecture/architecture-decisions.md), local Compose + Traefik live under the deploy tree.

**Current implementation:** [../docker/](../docker/) (`docker compose` with Traefik, PostgreSQL, Redis, LocalStack).

```bash
cd ../docker
cp .env.example .env
docker compose up -d
```
