# Application session audit (Identity-owned)

`identity.user_sessions_audit` is the intended store for **GLITCH application
session revocation hints**. It is **not** a Cognito token store and must never
hold raw access/refresh tokens or plaintext session secrets.

## Architecture found (today)

- API auth is **stateless Cognito JWT**: Traefik ForwardAuth → gateway-auth JWKS
  verify → Identity `RequireAccessToken` re-verify.
- NextAuth (BFF) stores Cognito tokens in encrypted JWT cookies; logout clears
  cookies and best-effort revokes Cognito refresh.
- **No write path** currently inserts/updates/revokes `user_sessions_audit` on
  login, refresh, or logout.

## Local API

| Method | Path | Notes |
|---|---|---|
| `GET` | `/me/sessions` | Authenticated. Lists **only** audit rows for the caller. Keyset `(started_at, id)` DESC. `limit` default 20, max 50. |

Safe response fields: `id`, `device_label`, `started_at`, `last_active_at`,
`revoked_at`, `revocation_reason`, `session_status`, `current_session`.

Never returned: `session_hash`, `ip_prefix`, `user_agent_hash`, tokens.

### Status semantics (truthful)

- `session_status=active` when `revoked_at IS NULL`.
- `session_status=revoked` when `revoked_at` is set.
- No `expired` status: the table has no session expiry column; do not invent one
  from Cognito JWT `exp`.
- `current_session` is always `false` until a trusted app session identifier is
  established end-to-end (see below). Prefer false over incorrectly marking a
  JWT as “current”.

Until login/logout writes exist, this endpoint truthfully returns **`items: []`**.

## Target hash / identifier strategy (not wired)

When a write lifecycle lands:

1. Mint an opaque **application session id** at login/session establish
   (independent of Cognito access token bytes).
2. Persist `session_hash = SHA-256(session_id)` (32 bytes; matches
   `chk_user_sessions_audit_hash_len`).
3. Never store the raw Cognito access/refresh token as `session_hash`.
4. For `current_session`, the trusted edge (BFF or gateway) must present a
   server-derived hash of the active app session (e.g. future
   `X-Glitch-Session-Hash`) that Identity can compare without echoing secrets.

## Missing Auth Gateway / BFF integration

Required before history is non-empty:

1. **INSERT** on successful login / session establish (device_label minimized).
2. **UPDATE** `last_active_at` on meaningful activity (bounded rate).
3. **SET** `revoked_at` (+ reason) on logout / admin revoke / account ban.
4. Retention/purge job once product/legal retention is defined (currently open).

Do not claim Cognito Hosted UI device lists or JWT cookie presence as
application session audit rows.

## Index

Existing: `idx_user_sessions_audit_user_started (user_id, started_at DESC)`.
List uses that predicate + `id` tie-break. A replacement
`(user_id, started_at DESC, id DESC)` is deferred until EXPLAIN evidence shows
need; do not stack both indexes.
