# Application session audit (Identity-owned)

`identity.user_sessions_audit` is the intended store for **GLITCH application
session revocation hints**. It is **not** the refresh-token store (`auth_refresh_tokens`, GL-ADR-065) and must never
hold raw access/refresh tokens or plaintext session secrets.

## How it works (IMPLEMENTED)

- API auth stays **stateless Identity JWT** (Traefik ForwardAuth → gateway-auth
  JWKS → Identity `RequireAccessToken`). Session rows never replace that check.
- At sign-in the BFF (`apps/web/src/lib/auth.ts`) mints an opaque random `sid`,
  keeps it inside the encrypted NextAuth JWT cookie and calls
  `POST /me/sessions` with header `X-Glitch-Session-Hash: SHA-256(sid)` plus a
  minimised device label. Identity stores only the 32-byte hash.
- Every 60s (`SESSION_CHECK_MS`) the BFF calls `POST /me/sessions/touch`.
  Identity writes `last_active_at` at most every 5 min (`TouchEvery`) and
  answers `{revoked}`: true when the row is revoked or the account can no
  longer sign in. The BFF then ends the NextAuth session (`SessionRevoked`)
  and the client `SessionGuard` signs the user out.
- Errors on touch fail **open** on purpose: Identity still verifies the access
  token on every call, so the check only shortens a revoked session's life
  (at most one access-token lifetime). Revoking the refresh family
  (`AdminUserGlobalSignOut`) is not wired: it needs real IAM (PLANNED).

## Local API

| Method | Path | Notes |
|---|---|---|
| `GET` | `/me/sessions` | Caller's rows only. Keyset `(started_at, id)` DESC, `limit` default 20, max 50. `current_session` = row whose hash matches `X-Glitch-Session-Hash` |
| `POST` | `/me/sessions` | Register this sign-in; idempotent on the hash |
| `POST` | `/me/sessions/touch` | Activity + `{revoked}` |
| `DELETE` | `/me/sessions/{id}` | Revoke one of the caller's devices (404 for another user's id) |
| `POST` | `/me/sessions/revoke-others` | Sign out every other device; returns the count |
| `DELETE` | `/me/sessions/current` | Logout of this session |

Safe response fields: `id`, `device_label`, `started_at`, `last_active_at`,
`revoked_at`, `revocation_reason`, `session_status`, `current_session`.

Never returned: `session_hash`, `ip_prefix`, `user_agent_hash`, tokens.

### Status semantics

- `session_status=active` when `revoked_at IS NULL`, `revoked` otherwise.
- No `expired` status: the table has no expiry column; do not derive one from
  the access JWT `exp`.
- The header is trusted only because the BFF sets it server-side from its own
  cookie; it identifies *which* of the verified user's rows is current and
  never grants access by itself.

Open: retention/purge of old rows (product/legal policy not decided).

Do not claim device lists or JWT cookie presence as
application session audit rows.

## Index

Existing: `idx_user_sessions_audit_user_started (user_id, started_at DESC)`.
List uses that predicate + `id` tie-break. A replacement
`(user_id, started_at DESC, id DESC)` is deferred until EXPLAIN evidence shows
need; do not stack both indexes.
