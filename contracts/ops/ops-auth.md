# Ops authentication: staff login, ops sessions, ops tokens, introspection

GL-ADR-068 (**Proposed**). Status: **IMPLEMENTED** in Identity (2026-12-11); the ops BFF and UI are PLANNED (Phase 4). Design: [ops-center-master-design.md](../../docs/architecture/ops/ops-center-master-design.md) §6.

Staff are a separate realm inside Identity. They are not user accounts: their own tables, their own issuer, their own signing key, their own tokens. A user access token never opens an `/ops` route, and an ops token never opens a user route.

## Components

| Piece | Owner | Notes |
|---|---|---|
| Staff accounts, credentials, MFA factors, recovery codes, role assignments, ops sessions | Identity (`identity.staff_*`, `identity.ops_sessions`) | Migrations `00015_staff_realm` (accounts, factors, codes, roles, sessions, tickets), `00016_ops_audit`; approvals come in `00017` |
| Staff login routes `/ops/auth/*` | Identity | Callable only by the ops BFF, with `X-Glitch-Internal-Key: <OPS_BFF_KEY>`. Empty key → `503`. Never routed at the edge |
| Ops token signer | Identity | Issuer `AUTH_OPS_ISSUER` (`https://auth.glitch.local/ops` locally), key `AUTH_OPS_SIGNING_KEY_FILE` (outside the repo), separate from the user signer |
| Ops JWKS | Identity | `GET /internal/v1/ops/jwks` with the service's Identity internal key. Not public |
| Introspection | Identity | `POST /internal/v1/ops/introspect` |
| Token verification and permission checks | Each service, via `libs/go/platform/opsauth` / `glitch_ai.opsauth` | Issuer, audience and JWKS URL come from configuration, never from the token |
| Session cookie | Ops BFF (`apps/ops`, Phase 4; `tools/ops-cli` until then) | `__Host-ops_sid`, HttpOnly, Secure, SameSite=Strict, holds the opaque session handle only |

## Login

All bodies are JSON, at most 4 KiB. Every failure of the first two steps answers the same `401 invalid_credentials`, whether the email exists or not (password check uses `localauth.Hasher.VerifyDummy` for unknown emails). There is no lock status of its own: a distinct answer would tell a guesser that the email exists or that a password was right. Limits, as for user sign-in: five wrong passwords or codes within 15 minutes lock the staff account for 15 minutes; a source (the client IP the ops BFF forwards, stored as SHA-256) is refused after five failures in the window, or after one while the account is locked, so another network can still reach the operator's login. Refused tries answer `401` like a wrong password and are not counted. Every wrong password or code writes a `FAILED` audit row whose actor is the staff member targeted and whose `details.source` is a short prefix of the source hash. The ops realm has its own argon2 slots, so a flood of staff logins does not queue user logins.

| # | Route | Body | Answer |
|---|---|---|---|
| 1 | `POST /ops/auth/login` | `{email, password}` | `200 {mfa_ticket, factors: ["TOTP"], expires_in: 300}`. The ticket is opaque, single use, valid 5 minutes, and takes at most 5 code guesses: each guess is counted before the code is checked, so parallel requests get no more. A new ticket voids the previous one. Only `ACTIVE` staff reach this step |
| 2a | `POST /ops/auth/mfa/totp/verify` | `{mfa_ticket, code}` | `200 {session, session_expires_at, idle_timeout_s: 1800, staff: {id, display_name, roles}}` |
| 2b | `POST /ops/auth/mfa/recovery/verify` | `{mfa_ticket, recovery_code}` | Same as 2a. The code is spent. `amr` is `["pwd","rcv"]` and the staff is asked to re-enrol |
| 3 | `POST /ops/auth/token` | `{session}` | `200 {access_token, token_type: "Bearer", expires_in: 300}`. `401 session_inactive` when the session is revoked, idle-expired or past 10 hours |
| 4 | `POST /ops/auth/step-up` | `{session, code}` (TOTP or recovery code) | `200 {mfa_at}`. Refreshes `mfa_at` on the session. Each guess is counted on the session first; after 5 wrong codes the session is revoked (`MFA_FAILED`) and the operator signs in again |
| 5 | `POST /ops/auth/logout` | `{session}` | `204`. Revokes the session (`revoke_reason='LOGOUT'`). Idempotent |

Invitation and enrolment (a new staff member, created by `POST /ops/v1/staff/invite` or by `identity-cli staff bootstrap`):

| # | Route | Body | Answer |
|---|---|---|---|
| 6 | `POST /ops/auth/invite/accept` | `{invite_token, password}` | `200 {enrolment_ticket, totp_uri}`. The invite token is valid 72 hours, stored as SHA-256 only, and spent when enrolment is confirmed (step 7). Until then an invitee whose enrolment ticket lapsed may accept again, but only with the password set the first time (a leaked invitation alone cannot take the account); each accept counts against 5 guesses of the invitation and is audited as `identity.staff.invite_accept`. The password policy is the user policy. The same route redeems the ticket mailed by an MFA reset, always with the current password |
| 7 | `POST /ops/auth/mfa/totp/enrol` | `{enrolment_ticket, code}` | `200 {recovery_codes: [10 codes]}`, shown once. The ticket lives 30 minutes and takes at most 5 code guesses. The staff becomes `ACTIVE` only after this step |

Rules:

- The session handle, the MFA ticket, invite and enrolment tickets are 32 random bytes, base64url; Identity stores only their SHA-256.
- TOTP: RFC 6238, HMAC-SHA1, 30-second step, 6 digits, ±1 step of drift. A step that was already accepted for this factor is refused (no replay). The secret is stored encrypted (AES-256-GCM, key `AUTH_OPS_MFA_KEY_FILE`, outside the repo) and is never logged or returned after enrolment.
- Recovery codes: 10, single use, stored as HMAC-SHA256 under a key derived from `AUTH_OPS_MFA_KEY_FILE` and bound to the staff member (a table dump cannot be brute-forced without the key, and one guess never tests everyone's codes). A code is spent in the same transaction as the session or step-up it opens: a refused login does not burn it.
- Session lifetime: idle 30 minutes, absolute 10 hours. Token and introspection refuse a staff member who is not `ACTIVE`, and a session is only created for an `ACTIVE` one (checked in the same transaction). An MFA reset, a removed role and `SUSPENDED`/`DISABLED` revoke every session of the staff member. Password change has no route yet (PLANNED).
- Never logged: passwords, codes, tickets, session handles, tokens, emails (log `staff_id` and the outcome only).

## Ops token

RS256 JWT, header `kid`, `typ=at+jwt`. Lifetime 5 minutes. The BFF keeps it in server memory only.

| Claim | Value |
|---|---|
| `iss` | `AUTH_OPS_ISSUER` |
| `aud`, `client_id` | `glitch-ops` |
| `token_use` | `ops_access` |
| `sub` | staff id (UUIDv7) |
| `sid` | ops session id |
| `roles` | e.g. `["BILLING_OPS"]` |
| `perm_ver` | `policy_version` of [permissions.yaml](permissions.yaml) when signed |
| `auth_time`, `mfa_at` | Unix seconds of the login and of the last MFA |
| `amr` | `["pwd","otp"]`, `["pwd","rcv"]`, later `["pwd","hwk"]` |
| `jti`, `iat`, `exp` | — |

Verification in every service (`opsauth`): RS256 only; known `kid` from the ops JWKS (cached, refreshed on an unknown `kid` at most once a minute); `iss`, `aud`, `client_id` equal to configuration; `token_use=ops_access`; not expired (30 s leeway); `sub` and `sid` are UUIDs. JWKS unavailable → `503 authority_unavailable`; any token fault → `401`. A user token (`token_use=access`) on `/ops` → `401`; an ops token on a user route → `401` (the existing verifiers require `token_use=access` and the user issuer).

## Authorization on every `/ops/v1` route

1. Verify the token (above).
2. The route's permission (from `permissions.yaml`) must be granted by one of the token's roles at `perm_ver`. If the service's catalogue is older than `perm_ver`, it refuses with `503 policy_outdated` rather than guess.
3. **Reads (T0):** steps 1–2 are enough. Revocation reaches reads within the token lifetime (5 minutes).
4. **Writes (T1–T3):** introspect (below). The answer, not the token, decides. Cached per `(sid, permission)` for at most 10 seconds; approvals and break-glass checks are never cached. Identity unreachable or slow (timeout 2 s) → `503 authority_unavailable`.
5. T2 and T3: `mfa_at` within 5 minutes, else `403 step_up_required`.
6. T1–T3: `X-Glitch-Ops-Reason` present and in the reason catalogue, else `400 reason_required`. T2–T3 also need `Idempotency-Key`.
7. T3: `X-Glitch-Approval-Id`, claimed through [ops-approvals.md](ops-approvals.md) by the guard itself before the handler runs (Go `Guard.RequireApproved`; `Guard.Require` refuses such permissions at registration), else `403 approval_required` with an `approval_template`. An approval that does not match this action, target, `params_hash` and requester, or is used or expired, answers `409 approval_invalid`. The Python library has no approvals client yet and answers `503` for T3 actions with an approval id.
8. The use case then applies the domain's own rules on the target (for example a staff member cannot act on the user account linked to them).

Every refusal after the token verified is audited with `outcome=DENIED` ([ops-audit.md](ops-audit.md)), including a malformed ops header (`400 invalid_header`) and `policy_outdated`; headers are read first so the row carries reason, case and approval. An unavailable authority (`503 authority_unavailable`) is not a denial and is not audited.

## Introspection

`POST /internal/v1/ops/introspect`, `X-Glitch-Internal-Key` (the caller's Identity internal key), body at most 4 KiB.

Request:

```json
{ "sid": "…", "sub": "…", "permission": "payment.refund.retry" }
```

Answer `200`:

```json
{
  "active": true,
  "allowed": true,
  "denied_reason": null,
  "staff_id": "…",
  "roles": ["BILLING_OPS"],
  "policy_version": 1,
  "mfa_at": 1797000000,
  "linked_user_id": null
}
```

- `active=false` when the session is revoked, expired or idle, or the staff is not `ACTIVE`; `allowed` is then `false`.
- `denied_reason`: `session_inactive | staff_inactive | permission_denied | sub_mismatch`.
- `linked_user_id` is the user account linked to the staff member (D6), so the target service can refuse self-action.
- Introspection touches `last_seen_at` of the session at most once a minute.
- `503` only when Identity cannot answer; callers fail closed.

## Configuration

| Variable | Where | Notes |
|---|---|---|
| `AUTH_OPS_ISSUER` | Identity, every service with `/ops` routes | `https` URL; differs from `AUTH_ISSUER` (startup refuses equal values) |
| `AUTH_OPS_SIGNING_KEY_FILE` | Identity | RSA private key file, generated by the owner with `tools/auth-keygen`; never in the repo |
| `AUTH_OPS_MFA_KEY_FILE` | Identity | 32-byte AES key file; never in the repo |
| `OPS_BFF_KEY` | Identity, ops BFF | Internal key for `/ops/auth/*` only; differs from every other internal key |
| `OPS_JWKS_URL`, `OPS_INTROSPECT_URL` | Services with `/ops` routes | Identity internal URLs |

A service without `AUTH_OPS_ISSUER` mounts its `/ops` routes as `503 ops_disabled`.

## Edge

Traefik denies `/*/ops` and `/*/ops/*` on `api.localhost` with `glitch-deny-edge`. Only the ops BFF, on the internal network, reaches `/ops`.
