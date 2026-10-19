# GLITCH API gateway (Traefik)

File-provider Traefik config + ForwardAuth JWT ([GL-ADR-021](../../docs/architecture/architecture-decisions.md)). Owned here; Compose mounts this directory.

## Layout

```text
traefik.yml           # static
dynamic/
  middlewares.yml     # ForwardAuth, stripPrefix, headers, rate limit
  routes.yml          # Host api.localhost PathPrefix → services
.env.example
```

## Routes

| URL | Auth | Upstream |
|---|---|---|
| `http://api.localhost/identity/health/live` | public | identity:8081 `/health/live` |
| `http://api.localhost/identity/...` | Bearer JWT | identity |
| Same pattern for community, messaging, realtime, notification, subscription | | |
| `http://api.localhost/realtime/ws` | Bearer on handshake | realtime |
| `http://traefik.localhost` | — | dashboard |

## Auth

Traefik middleware `glitch-auth` → `http://gateway-auth:8080/forward-auth`.

On success, upstream receives:

- `X-Glitch-Subject`
- `X-Glitch-Issuer`
- `X-Glitch-Token-Use`

Never trust client-supplied `user_id` alone. Community still owns RBAC.

**Local `AUTH_MODE=fixture`:** offline JWKS/JWT for Compose smoke tests — not Cognito E2E (GL-ADR-019).

```bash
cd ../docker
docker compose up -d --build

curl -i http://api.localhost/identity/health/live          # 200, no auth
curl -i http://api.localhost/identity/anything             # 401

TOKEN=$(docker compose exec -T gateway-auth wget -qO- http://127.0.0.1:8080/fixture/token | sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p')
curl -i -H "Authorization: Bearer $TOKEN" http://api.localhost/identity/health/live
```

## Related

- Compose: [`../docker/`](../docker/)
- Auth service: [`../../services/gateway-auth/`](../../services/gateway-auth/)
