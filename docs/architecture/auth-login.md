# GLITCH — Login / Session contract (custom UI + Cognito)

> Status: Living · 2026-10-23 · GL-ADR-019/023/025/026  
> Audience: Login UI + Identity/BFF maintainers.  
> BFF rộng hơn auth (aggregate Community/Messaging, Suspense, TanStack Query): [`docs/architecture/nextjs-bff.md`](../docs/architecture/nextjs-bff.md).

## Audit summary

| Item | Finding |
|------|---------|
| IdP | AWS Cognito User Pool only (no Keycloak) |
| App Client | Public (`generate_secret=false`) |
| Password login | `ALLOW_USER_PASSWORD_AUTH` via Identity `POST /auth/login` |
| Browser login (email/password) | **Custom Login UI** → NextAuth **Credentials** / `POST /api/auth/password-login` BFF → Identity → Cognito |
| Federation / Hosted UI | Still available via `signIn("cognito")` (Google etc.) — not the default email path |
| Session | NextAuth JWT strategy (HttpOnly encrypted cookie) |
| API tokens | Cognito **access** token (`token_use=access`); Traefik ForwardAuth + Identity JWKS re-verify |

### Cognito `USER_PASSWORD_AUTH` — `live/dev`

**Applied** on Cognito App Client in `infra/terraform/live/dev` (account `822981067630`, region `ap-southeast-1`, pool `ap-southeast-1_wR7vEe0n8`). Password login against this env is unblocked for manual UI smoke.

Other accounts/regions remain **PLAN_ONLY** until separately approved apply. Keep `enable_user_password_auth` documented in [`terraform.tfvars.example`](../infra/terraform/live/dev/terraform.tfvars.example); never commit real `terraform.tfvars`.

**Local web:** browser `NEXT_PUBLIC_API_URL=http://api.localhost` (Traefik). Server BFF must set `IDENTITY_INTERNAL_URL=http://127.0.0.1:8081` — Node on Windows often cannot resolve `api.localhost`, which surfaced as “Sign in is temporarily unavailable.”

## Login (frontend — custom UI)

```ts
import { loginWithPassword } from "@/lib/api/login";

const result = await loginWithPassword({ email, password });
if (result.ok) {
  // redirect: result.onboardingCompleted ? "/" : "/onboarding"
}
```

Under the hood: browser `POST /api/auth/password-login` (Next.js BFF) → Identity `POST /identity/auth/login` → sets NextAuth HttpOnly JWT cookie.  
NextAuth **Credentials** provider remains as an alternate `signIn("credentials")` path (same Identity call).  
**Do not** call Identity `/auth/login` from browser axios (refresh token must not land in JS).

### Optional Hosted UI (federation)

```ts
await signIn("cognito", { callbackUrl: "/onboarding" });
```

## Identity login (BFF only)

| Method | Path | Body | Success |
|--------|------|------|---------|
| `POST` | `/identity/auth/login` | `{ "email", "password" }` | `200` `{ access_token, id_token, refresh_token, expires_in, token_type }` |

Error codes: `invalid_input` (400), `invalid_credentials` (401), `unconfirmed` (403), `rate_limited` (429), `unavailable` (503).

## Session shape (`GET /api/auth/session`)

| Field | Type | Notes |
|-------|------|--------|
| `accessToken` | string? | Cognito access token for `Authorization: Bearer`. **Never** log. |
| `onboardingCompleted` | boolean? | From Identity `GET /me` → `onboarding_completed_at != null` |
| `userId` | string? | GLITCH internal UUID |
| `handle` | string? | Profile handle |
| `error` | string? | `RefreshAccessTokenError` / `AccessTokenExpired` → treat as logged out |

Refresh tokens stay **only** in the encrypted NextAuth JWT cookie — never in `session` or localStorage.

## Post-login redirects

| State | Destination |
|-------|-------------|
| Unauthenticated | `/login` |
| Authenticated, onboarding incomplete | `/onboarding` |
| Authenticated, onboarding complete | `/` (`/app` not implemented yet) |

## Logout

```http
POST /api/auth/logout
```

1. Best-effort Cognito `RevokeToken` for the refresh token (public client).
2. Clears NextAuth session cookie.
3. Optional Cognito Hosted UI logout URL (see response `cognitoLogoutUrl`).

Client may also call `signOut({ callbackUrl: "/" })` from `next-auth/react`.

## Forgot password (Identity public)

UI: `/forgot-password` — email + **Send code**, then code + **Submit**.

| Method | Path | Body | Success |
|--------|------|------|---------|
| `POST` | `/identity/auth/forgot-password` | `{ "email" }` | `202` `{ "email" }` (Cognito emails verification code) |
| `POST` | `/identity/auth/confirm-password-reset` | `{ "email", "code" }` | `200` `{ "email" }` |

After a valid code: Identity generates a temporary password (Cognito policy: ≥12 chars, upper+lower+digit — same rules as register, so **`POST /auth/login` / password-login BFF accepts it**), calls Cognito `ConfirmForgotPassword`, then emails the password via **Resend**. The HTTP response **never** includes the password. Order: Cognito confirm **then** email — if mail fails, response is `503 unavailable` (password may already be changed; user can retry with a new code or contact support).

Requires Identity env: `RESEND_API_KEY`, `RESEND_FROM_EMAIL`. Without them, confirm returns `unavailable`.

Error codes: `invalid_input`, `invalid_code`, `rate_limited`, `unavailable`.  
User-not-found is not distinguished on forgot (anti-enumeration).

**Out of scope:** in-app change-password after login (separate ticket). User signs in with the temporary password via existing login.

## Manual smoke (not CI) — `live/dev`

Prereqs: Traefik up; Identity on `:8081` with Cognito env; `apps/web` `NEXT_PUBLIC_API_URL=http://api.localhost`; restart `next dev` after env change.

1. `curl -i http://api.localhost/identity/health/live` → 200.
2. `curl -i -X POST http://api.localhost/identity/auth/login -H "Content-Type: application/json" -d "{}"` → 400 JSON (not ForwardAuth 401).
3. Register + **verify email** via Identity (unverified → UI “Confirm your email…”).
4. `http://localhost:3000/login` → email/password → redirect `/onboarding` or `/`.
5. Session cookie set; wrong password → “Invalid email or password.”
6. Optional: `GET http://api.localhost/identity/me` with Bearer access → 200.
7. `POST /api/auth/logout`; protected `/identity/me` without Bearer fails.
