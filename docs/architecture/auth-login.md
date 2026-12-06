# GLITCH — Login / Session contract (custom UI, Identity-issued tokens)

> Status: Living · 2026-12-06 (security review fixes) · GL-ADR-065 (supersedes the Cognito parts of GL-ADR-019/021/023), GL-ADR-025/026
> Audience: Login UI + Identity/BFF maintainers.
> BFF beyond auth: [`nextjs-bff.md`](nextjs-bff.md). Owner cutover steps: [`docs/security/auth-cutover-runbook.md`](../security/auth-cutover-runbook.md).

## Summary

| Item | State |
|------|-------|
| Identity provider | **Identity service itself** (Go). AWS Cognito is retired (GL-ADR-065). No Keycloak, no Kratos |
| Accounts | `identity.auth_accounts` (argon2id m=19 MiB, t=2, p=1); wrong passwords counted per client IP (`auth_login_failures`, see below); Google links in `auth_external_identities` |
| Access token | RS256 JWT, 15 min: `iss`, `sub` (= account id = `user_profiles.oidc_subject`), `token_use=access`, `client_id`, `auth_time`, `iat`, `nbf`, `exp`, `jti`, `sid` (refresh-token family; Identity ties device sessions to it, other services ignore it); header `kid`, `typ=at+jwt` |
| Verification | Every service: `AUTH_ISSUER` + `AUTH_CLIENT_ID` + `JWKS_URL` (`http://localhost:8081/.well-known/jwks.json`); issuer is an identifier, never fetched |
| Refresh token | Opaque `glr_…`, 30 days sliding, at most 90 days after sign-in; only its SHA-256 is stored; rotated on every use; inside a 30 s race grace one sibling is issued, a second is refused; reuse after the grace revokes the family. Signing a device out revokes its family; "sign out other devices" revokes every other family of the account. A suspended, deactivated or deleted profile gets no token (login, Google, refresh) |
| Browser login | Custom UI → `POST /api/auth/password-login` (BFF) → Identity `POST /auth/login` → NextAuth HttpOnly JWT cookie |
| Google | Identity runs authorization code + PKCE S256 + nonce; the BFF binds the flow to the browser (see below) |
| Session | NextAuth JWT strategy (HttpOnly encrypted cookie, chunked when large). Refresh token never reaches browser JS |

## Identity routes

Browser routes are public behind Traefik `/identity`. **BFF-only** routes are denied at the edge (`identity-auth-bff-only-block`) and called on Identity's port (`IDENTITY_INTERNAL_URL`); the BFF must run in direct mode. Every `POST /auth/*` requires `Content-Type: application/json` (`415` otherwise), so another website cannot submit them from a visitor's browser without a CORS preflight.

| Method | Path | Body | Success | Caller |
|--------|------|------|---------|--------|
| `POST` | `/auth/register` | `{email, password}` | `201 {email, user_confirmed, verification_ticket}` — also for an email that already has an account (a decoy ticket; the owner gets an `account_exists` notice instead of a code); at most one notice per hour per address; re-registering an unverified email inside 60 s → `429` | browser |
| `POST` | `/auth/verify-email` | `{email, code, ticket}` | `200`; `ticket` is the `verification_ticket` from register (resent codes keep it). Unknown, already-verified or inactive accounts answer `invalid_code` like a wrong code | browser |
| `POST` | `/auth/resend-verification` | `{email}` | `202` always: unknown, verified, inactive or throttled (≥ 60 s between sends, ≤ 5 codes per 24 h) accounts get the same answer and no mail | browser |
| `POST` | `/auth/login` | `{email, password}` | `200 {access_token, refresh_token, expires_in, token_type}`. The BFF sends `X-Glitch-Client-IP` with `X-Glitch-Internal-Key`; Identity trusts the IP only with the key | **BFF only** |
| `POST` | `/auth/token/refresh` | `{refresh_token}` | `200` rotated pair; `401 invalid_grant` when revoked/expired/reused | **BFF only** |
| `POST` | `/auth/logout` | `{refresh_token}` | `204` always (revokes the family; cannot probe tokens) | **BFF only** |
| `POST` | `/auth/forgot-password` | `{email}` | `202` (same answer for unknown emails) | browser |
| `POST` | `/auth/confirm-password-reset` | `{email, code, new_password}` | `200`; the user's chosen password (register policy) is set, every refresh token of the account is revoked and the owner gets a `password_changed` notice. No password is ever emailed | browser |
| `GET` | `/auth/oauth/google/start?binding=` | — | `302` to Google | browser (via BFF redirect) |
| `GET` | `/auth/oauth/google/callback` | — | `302` to `WEB_BASE_URL/api/auth/oauth/complete?code=` or `/login?error=oauth_failed` | Google |
| `POST` | `/auth/oauth/exchange` | `{code, proof}` | `200` token pair; `401 invalid_grant` | **BFF only** |
| `GET` | `/.well-known/jwks.json`, `/.well-known/openid-configuration` | — | public keys (current + previous for rotation) | services |

Error codes: `invalid_input` (400), `invalid_credentials` (401), `invalid_grant` (401), `unconfirmed` (403), `rate_limited` (429), `unavailable` (503). Codes are 6 digits, 15 min, at most 5 attempts, at most 5 codes per account and purpose in 24 h (25 guesses a day).

- A verification code only works with the ticket of the registration that issued it (SHA-256 in `auth_email_codes.binding_hash`). Someone who re-registers an unverified email with their own password therefore cannot get the inbox owner to verify that password; a wrong ticket counts as a wrong code. The browser keeps the ticket in memory (`auth-preview-store`), like the email.
- **Lockout per source:** a client IP that gets the password wrong 10 times in 15 min is locked for 15 min for that account. 50 failures lock the account, but only for sources that already failed in the window: each fresh source keeps one try, so someone who knows an email cannot lock its owner out. A refused try answers like a wrong password (`401 invalid_credentials`, dummy hash first). Without the internal key Identity uses the connection address (one shared bucket for the BFF).
- Traefik rate-limits the browser `/identity/auth/*` routes per client IP (`identity-auth-rate-limit`: 30/min, burst 10); the BFF rate-limits password login per IP and globally (`rateLimitAnonymous`).
- **Login CSRF:** `/api/auth/password-login` accepts same-origin JSON only. NextAuth has no provider, so `/api/auth/callback/credentials` does not exist.
- **Account erasure** deletes the auth account (email, hash), its Google links, refresh tokens, codes and login counters.
- **No email enumeration:** register, verify, resend and forgot-password answer the same way whether or not an account exists; a failed notice mail is logged, not returned. Confirm-reset hashes the new password only after the code matched. Residual signal: mail latency only (mail is sent synchronously).
- **Purge:** `localauth.Purger` in the Identity API deletes refresh tokens and email codes 24 h after expiry, and login-failure rows a day after their window, in batches of 5,000 every 10 min (migration 00013 indexes `expires_at`; metric `identity_auth_purged_rows_total{table}`).
- **Google ID token:** besides signature, `iss`, `aud`, `exp`, nonce and `email_verified`, `azp` must equal the client ID; with `GOOGLE_HOSTED_DOMAIN` set, the signed `hd` claim must match.
- **Mail:** the SMTP adapter refuses to send without STARTTLS to any non-loopback relay.
- **Edge:** gateway-auth verifies with Identity's JWKS only; the old fixture mode (a token-minting route) is gone and `AUTH_MODE=fixture` fails at startup. `/identity/internal/*` is denied at Traefik (DRIFT-15).

## Login (custom UI)

```ts
import { loginWithPassword } from "@/lib/api/login";
const result = await loginWithPassword({ email, password });
// ok → full navigation to callbackUrl (same-origin path only) or /app; onboarding first when incomplete
```

**Do not** call Identity `/auth/login` from browser code: the refresh token must stay server-side.

## Google sign-in

1. Browser → `GET /api/auth/oauth/google`. The BFF sets `glitch-oauth-binding` (random 32 bytes, HttpOnly, SameSite=Lax, path `/api/auth/oauth`, 10 min) and redirects to `IDENTITY_PUBLIC_URL/auth/oauth/google/start?binding=base64url(SHA-256(cookie))`.
2. Identity stores `{PKCE verifier, nonce, binding}` under a random state in Redis (10 min, taken once) and redirects to Google.
3. Google → Identity callback. Identity checks state, exchanges the code, verifies the ID token (signature, `iss`, `aud`, `exp`, nonce, `email_verified`), links or creates the account, and issues a one-time login code (60 s) carrying the binding.
4. Browser → `GET /api/auth/oauth/complete?code=`. The BFF posts `{code, proof: cookie}` to `/auth/oauth/exchange`; Identity checks `SHA-256(proof) == binding`, so a code stolen or planted in another browser (login CSRF) is useless. A failed exchange burns the code.

Linking: same Google subject → same account; otherwise the account with the same (Google-verified) email. Claiming an account whose email was never verified clears its password and revokes its sessions (pre-hijack defence).

Owner setup: `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` in `services/identity/.env`, redirect URI `http://localhost:8081/auth/oauth/google/callback` in Google Console. Without them (or without Redis) the Google routes answer 503.

## Session shape (`GET /api/auth/session`)

| Field | Type | Notes |
|-------|------|--------|
| `onboardingCompleted` | boolean? | From Identity `GET /me` |
| `userId` | string? | GLITCH internal UUID |
| `handle` | string? | Profile handle |
| `sessionHash` | string? | SHA-256 of the app session id (devices list) |
| `error` | string? | `RefreshAccessTokenError` / `AccessTokenExpired` / `SessionRevoked` → logged out; `RefreshRetry` → transient |

The access token is read server-side only (`getServerSession`); refresh tokens live only inside the encrypted cookie.

## Refresh and logout

- The NextAuth `jwt` callback refreshes 60 s before expiry through `lib/auth-token.ts` (single-flight, 15 s timeout). 400/401 ends the session; network or 5xx keeps it and retries on the next request.
- `POST /api/auth/logout`: marks this device signed out (`DELETE /me/sessions/current`), revokes the refresh family at Identity, clears the cookies. The client then loads `/login`.
- Step-up for sensitive Community actions (fresh `auth_time`): `/login?error=reauth&callbackUrl=<same-origin path>`.

## Manual smoke (local)

1. `cd deploy/docker && docker compose up -d`, `pnpm services:env`, `pnpm services:run`, web dev.
2. `curl -s http://localhost:8081/.well-known/jwks.json` lists one RSA key.
3. Register, read the code in Mailpit (http://localhost:8025), verify, sign in.
4. Wrong password → "Invalid email or password."; 10 wrong from one IP → that IP is locked for 15 min (still the same message); another IP with the right password still signs in.
5. Wait > 15 min: requests keep working (refresh).
6. Logout; `/app` asks to sign in again.
