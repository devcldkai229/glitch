# gateway-auth

Traefik **ForwardAuth** sidecar: verifies Bearer JWT (Cognito JWKS or local fixture) and emits actor headers for upstream APIs.

## Contract

| Request | Behavior |
|---|---|
| `GET /forward-auth` | Requires `Authorization: Bearer …`. `200` + `X-Glitch-Subject` / `X-Glitch-Issuer` / `X-Glitch-Token-Use`, or `401`. |
| `GET /health/live` | Liveness (no auth). |
| `GET\|POST /fixture/token` | **Only when `AUTH_MODE=fixture`** — mint offline access token. |
| `GET /.well-known/jwks.json` | Fixture JWKS (fixture mode only). |

Upstream services must trust these headers only when they arrive from the gateway network, never a client-supplied `user_id` alone. Community still owns RBAC.

## Modes

- **`AUTH_MODE=fixture`** — offline RSA JWKS/JWT for Compose and unit tests. Not Cognito E2E (GL-ADR-019).
- **`AUTH_MODE=jwks`** — fetch `JWKS_URL`, validate `iss`, `client_id` / `token_use`, `exp`, RS256 only. Real Cognito remains an explicitly approved cloud integration.

## Local

```bash
export AUTH_MODE=fixture
go run ./cmd/api
curl -s http://127.0.0.1:8080/fixture/token
curl -i -H "Authorization: Bearer <token>" http://127.0.0.1:8080/forward-auth
go test ./tests/unit/...
```

See [`deploy/gateway/`](../../deploy/gateway/) for Traefik wiring.
