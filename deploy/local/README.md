# deploy/local

Per [GL-ADR-017](../../docs/architecture/architecture-decisions.md), local Compose + Traefik live under the deploy tree.

**Current implementation:**

- Compose stack: [../docker/](../docker/)
- Traefik gateway + ForwardAuth routes: [../gateway/](../gateway/) (GL-ADR-021)

```bash
cd ../docker
cp .env.example .env
docker compose up -d --build

curl -i http://api.localhost/identity/health/live
```
