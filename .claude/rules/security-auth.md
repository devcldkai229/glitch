---
paths:
  - "services/gateway-auth/**"
  - "services/identity/internal/auth/**"
  - "services/identity/internal/adapters/outbound/localauth/**"
  - "services/identity/internal/adapters/outbound/googleoidc/**"
  - "services/identity/internal/application/oauthgoogle/**"
  - "services/identity/cmd/auth-keygen/**"
  - "libs/go/platform/authcfg/**"
  - "services/**/adapters/inbound/http/**"
  - "apps/web/src/lib/auth.ts"
  - "apps/web/src/lib/auth-token.ts"
  - "apps/web/src/lib/bff/**"
  - "apps/web/src/lib/nextauth-cookie.ts"
  - "apps/web/src/lib/identity-url.ts"
  - "apps/web/src/lib/api/**"
  - "apps/web/src/app/api/**"
  - "apps/web/src/middleware.ts"
  - "deploy/gateway/**"
  - "contracts/**"
---

# Authentication, authorization and secrets

Contract: [docs/architecture/auth-login.md](../../docs/architecture/auth-login.md); token rules: `docs/database/design-review.md` §4; ADRs GL-ADR-065 (Identity issues the tokens; Cognito retired), 021/025. Deeper threat model: `.cursor/skills/devsecops-review/SKILL.md`.

## Who decides what

| Layer | Responsibility | Code |
|---|---|---|
| Identity as token issuer (GL-ADR-065) | Authenticates users (argon2id hashes, email codes, lockout, Google code + PKCE), signs RS256 access tokens, rotates refresh tokens, publishes JWKS | `identity/internal/adapters/outbound/localauth`, `application/oauthgoogle` |
| gateway-auth (Traefik ForwardAuth) | Verifies the Bearer **access** token at the edge; sets `X-Glitch-Subject/Issuer/Token-Use` | `gateway-auth/internal/application/verify` |
| Each service | Re-verifies the token itself and rejects forward-auth headers that disagree with the claims | `identity/internal/adapters/inbound/http/auth.go` |
| Identity | Maps `(issuer, subject)` → `user_profiles.id`; profile lifecycle/status | `UNIQUE (oidc_issuer, oidc_subject)` |
| Community (planned) | Membership, roles, channel permissions. Authority for every community/channel decision | schema only today |
| Next.js BFF | Holds the session; attaches the access token server-side. **Not** a permission authority | `apps/web/src/lib/auth.ts` |

## Rules

- Accept only `token_use=access` with matching `client_id`, the configured `AUTH_ISSUER` (https), RS256, unexpired, a known `kid`. Never take issuer or JWKS URL from the token. Never accept ID tokens or the NextAuth JWT as API credentials.
- gateway-auth only verifies with JWKS; the old `AUTH_MODE=fixture` (a route that minted tokens without a login) was removed and now fails at startup. Test keys live in `tests/` only. Never add a runtime "skip verification" switch, a token-minting route, a default user, or a trust-the-header path.
- JWKS/authority unavailable → 503 (fail closed); bad token → 401. Keep that split.
- The actor always comes from the verified principal. Path or body IDs identify a *target* resource, and the use case checks the actor may act on it (IDOR/BOLA). Private resources answer 404 rather than 403 where existence must stay hidden (blocks already do this).
- Frontend visibility is never authorization. Hiding a button does not replace the server check.
- Internal routes (`/internal/*`) require `X-Glitch-Internal-Key` compared in constant time; empty key → 503. Do not widen them to the public router (see DRIFT-15).
- Refresh tokens stay in the NextAuth HttpOnly cookie; the session exposes `accessToken` and onboarding flags only. The browser never calls Identity `/auth/login` directly.
- Never store raw bearer/refresh tokens in PostgreSQL (`user_sessions_audit` stores a 32-byte `session_hash`, never the token). Never log tokens, passwords, codes, internal keys or emails.
- Consent fields (`allow_ai_features`, `allow_model_training`, …) are server-stamped with `PRIVACY_POLICY_VERSION`; clients cannot set the version.
- Uploads: server-generated keys, presigned URLs with TTL, size/MIME limits. S3 is real AWS (`S3_MODE=aws`, credentials only from the AWS profile, never from env keys); `s3conn` refuses any endpoint other than `https://s3.<region>.amazonaws.com` in that mode.
- Password hashes: argon2id through `localauth.Hasher` only (bounded concurrency, dummy verify for unknown emails). Never a fast hash, never a new hashing path.
- Refresh tokens and email codes are stored as SHA-256 only. The signing key lives outside the repo (`AUTH_SIGNING_KEY_FILE`); never read, print or commit it.
- Cognito is gone (pool deleted 2026-12-05). Never reintroduce a paid IdP or create accounts on one without an ADR and an explicit cost estimate.

## Tests expected for auth changes

Valid token; expired; wrong issuer; wrong `client_id`; `token_use=id`; `alg=none` / HS256; forward-auth header mismatch; JWKS down → 503; actor acting on another user's resource; non-ACTIVE account.
