# GLITCH — Login / Session contract (Cognito PKCE)

> Status: Living · 2026-10-22 · GL-ADR-019/023/024  
> Audience: Login UI agent + Identity/BFF maintainers.

## Audit summary

| Item | Finding |
|------|---------|
| IdP | AWS Cognito User Pool only (no Keycloak) |
| App Client | Public (`generate_secret=false`) |
| Auth flows | `ALLOW_USER_SRP_AUTH` + refresh; **`USER_PASSWORD_AUTH` disabled** |
| Browser login | Cognito Hosted UI — OAuth 2.0 **Authorization Code + PKCE** |
| Session | NextAuth JWT strategy (HttpOnly encrypted cookie) |
| API tokens | Cognito **access** token (`token_use=access`); Traefik ForwardAuth + Identity JWKS re-verify |
| Register/verify | Identity `POST /identity/auth/register\|verify-email\|resend-verification` |

### Blocker — in-app email/password form

A first-party email/password login API (`POST /auth/login`) **cannot** call Cognito with the current App Client because `ALLOW_USER_PASSWORD_AUTH` is off. Enabling it requires an approved Terraform change to the App Client (out of scope). Until then, login is **Hosted UI only**.

## Login (frontend)

```ts
import { signIn } from "next-auth/react";

await signIn("cognito", { callbackUrl: "/onboarding" }); // or "/" after onboarding
```

- Callback: `http://localhost:3000/api/auth/callback/cognito` (must match Cognito App Client).
- Env (server): `COGNITO_CLIENT_ID`, `COGNITO_ISSUER`, `NEXTAUTH_SECRET`, `NEXTAUTH_URL`.
- Env (public): `NEXT_PUBLIC_API_URL=http://api.localhost`.

## Session shape (`GET /api/auth/session`)

| Field | Type | Notes |
|-------|------|--------|
| `accessToken` | string? | Cognito access token for `Authorization: Bearer` to Traefik/Identity. **Never** log. |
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
3. Optional Cognito Hosted UI logout URL (see response `cognitoLogoutUrl`) for federated cookie clear.

Client may also call `signOut({ callbackUrl: "/" })` from `next-auth/react`.

**Note:** Revoking refresh does not instantly invalidate every outstanding access JWT everywhere; without a Bearer in the app session, Traefik/Identity reject protected calls.

## Forgot password (Identity public)

| Method | Path | Body | Success |
|--------|------|------|---------|
| `POST` | `/identity/auth/forgot-password` | `{ "email" }` | `202` `{ "email" }` |
| `POST` | `/identity/auth/confirm-password-reset` | `{ "email", "code", "new_password" }` | `200` `{ "email" }` |

Error codes (JSON `{ error, message }`): `invalid_input`, `invalid_code`, `rate_limited`, `unavailable`.  
User-not-found is **not** distinguished (pool `prevent_user_existence_errors=ENABLED`) — forgot always returns 202 when input is valid.

Password rules for confirm: min 12, upper + lower + digit (same as register).

## Manual smoke (not CI)

1. Register + verify via Identity.
2. `signIn("cognito")` → Hosted UI → callback.
3. `GET /api/auth/session` shows `accessToken` + onboarding flags.
4. `GET http://api.localhost/identity/me` with Bearer succeeds.
5. Wait / force refresh; session renews without Hosted UI.
6. `POST /api/auth/logout`; protected `/identity/me` fails without token.
