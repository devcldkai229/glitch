# Identity ops API: staff governance and user account status

GL-ADR-068 (**Proposed**). Status: **PARTIAL** (staff routes 1–8 IMPLEMENTED 2026-12-11; users PLANNED, Phase 3). Service `services/identity`. Closes DRIFT-35 (SUSPENDED cannot be set or enforced).

Common rules: [ops-auth.md](ops-auth.md), [ops-approvals.md](ops-approvals.md), [ops-audit.md](ops-audit.md). Login, token and introspection routes are in [ops-auth.md](ops-auth.md). Every write below writes an `identity.ops_audit` row in the same transaction.

## Staff (Phase 1)

Approval targets: `staff:new` for route 3, `staff:{id}` for routes 4–6. Roles in approval params are sorted and unique; `expires_at` is RFC 3339 UTC or `null`. Further refusals: `409 staff_exists` (3), `409 invalid_transition` (5, 6), `503 mail_unavailable` (3, 6), `400` for an expiring `PLATFORM_ADMIN` (4), `409 last_admin` (4, 5: at least one `ACTIVE` `PLATFORM_ADMIN` remains), `403 self_action` (6). A claimed approval is spent even when the change is refused (`EXECUTION_FAILED`). `Idempotency-Key` is required and audited, not replayed: the single-use approval stops a second run.

| # | Route | Permission (tier) | Body | Answer |
|---|---|---|---|---|
| 1 | `GET /ops/v1/staff?status=&role=&cursor=` | `identity.staff.read` (T0) | — | `200 {items: [{id, email_masked, display_name, status, roles: [{role, granted_at, expires_at}], mfa: ["TOTP"], last_login_at}], next_cursor}` |
| 2 | `GET /ops/v1/staff/{id}` | `identity.staff.read` (T0) | — | One staff member, with role history |
| 3 | `POST /ops/v1/staff/invite` | `identity.staff.manage` (T3) | `{email, display_name, roles: [..]}`; approval params `{"email": "<normalized>", "display_name", "roles": [sorted]}` | `201 {id, status: "INVITED", mail_sent, invite_expires_at}`. The ticket is mailed to the invitee and never shown to an operator: a requester holding it could enrol a second identity and approve their own requests. Roles become `ACTIVE` when the invitee finishes enrolment |
| 4 | `POST /ops/v1/staff/{id}/roles` | `identity.role.assign` (T3) | `{grant: [..], revoke: [..], expires_at?}`; approval params `{"staff_id", "grant": [sorted], "revoke": [sorted], "expires_at"}` | `200` staff. `403 self_assignment` when `{id}` is the caller. Removing a role revokes every ops session of that staff member; an added one is in the next token (5 minutes at most), because roles are read live |
| 5 | `POST /ops/v1/staff/{id}/status` | `identity.staff.manage` (T3) | `{status: "SUSPENDED"\|"ACTIVE"\|"DISABLED"}`; approval params `{"staff_id", "status"}` | `200`. Suspending or disabling revokes every session. `INVITED → DISABLED` withdraws an invitation. `DISABLED` is final. `403 self_action` on oneself |
| 6 | `POST /ops/v1/staff/{id}/mfa/reset` | `identity.staff.mfa_reset` (T3) | `{}`; approval params `{"staff_id"}` | `200 {mail_sent, ticket_expires_at}`. Factors, recovery codes and open tickets are removed, every session is revoked, and a 24-hour ticket is mailed to the staff member, who redeems it at `POST /ops/auth/invite/accept` with their current password. On an `INVITED` account it re-issues the invitation |
| 7 | `GET /ops/v1/staff/{id}/sessions` | `identity.staff.read` (T0) | — | `200 {items: [{sid, created_at, last_seen_at, mfa_at, amr, revoked_at, revoke_reason}]}` (no IP or user agent, only their hashes are stored) |
| 8 | `DELETE /ops/v1/staff/{id}/sessions[/{sid}]` | `identity.staff.sessions_revoke` (T2) | — | `204`. A staff member without this permission ends their own session with `POST /ops/auth/logout` |

Approvals: [ops-approvals.md](ops-approvals.md), served by Identity under `/ops/v1/approvals`.

Command line (owner, on the database host only; never an HTTP route):

- `identity-cli staff bootstrap --email <e> --display-name <n>`: creates an `INVITED` staff member with `PLATFORM_ADMIN`, only while fewer than 2 live `PLATFORM_ADMIN` assignments exist (an `ACTIVE` account, or an `INVITED` one whose invitation is still open: two pending invites close it, lapsed ones do not); serialized by an advisory lock; prints the invite token once. Audited with `actor_type=SYSTEM`, `action=identity.role.assign`, `reason_code=ACCESS_CHANGE`.
- `identity-cli staff suspend --email <e> --note <why> [--allow-last-admin]`: emergency stop for a compromised account, with no approval (four eyes cannot work with two admins when one is the attacker). `ACTIVE → SUSPENDED`, `INVITED → DISABLED`; every session is revoked, open tickets are voided and the account's `PENDING` approval requests are cancelled, in one transaction. Refuses to leave no active `PLATFORM_ADMIN` unless `--allow-last-admin` (bootstrap then opens again). Reactivation goes through the normal T3 status change. Audited with `actor_type=SYSTEM`, `action=identity.staff.status`, `reason_code=INCIDENT`.
- `identity-cli staff enroll-totp --invite-token -`: reads the token and password from the terminal, prints the `otpauth://` URI once for the owner to scan, then asks for the first code and prints the recovery codes once. Nothing is written to logs or files.

## Users (Phase 3)

Status values already in `identity.user_profiles` (`chk_user_profiles_status`): `ACTIVE`, `SUSPENDED`, `DEACTIVATED`, `DELETION_PENDING`, `DELETED`. Operators move only `ACTIVE ⇄ SUSPENDED` and `ACTIVE|SUSPENDED → DEACTIVATED`. Deletion stays the user's own flow.

| # | Route | Permission (tier) | Body | Answer |
|---|---|---|---|---|
| 9 | `GET /ops/v1/users?q=` | `identity.user.read` (T0) | `q` is an exact user id, handle or full email (no prefix search on email) | `200 {items: [user summary]}` at most 20 |
| 10 | `GET /ops/v1/users/{id}` | `identity.user.read` (T0) | — | `200 {id, handle, display_name, email_masked, status, created_at, auth: {provider, email_verified, locked_until}, sessions: {active}, version}` |
| 11 | `POST /ops/v1/users/{id}/pii/reveal` | `identity.user.pii_reveal` (T2) | `{fields: ["email"]}` | `200 {email}`. Audited as a read |
| 12 | `POST /ops/v1/users/{id}/sessions/revoke` | `identity.user.sessions_revoke` (T2) | `{}` | `200 {revoked}`. Every refresh family of the account is revoked (`revoke_reason='OPERATOR'`) |
| 13 | `POST /ops/v1/users/{id}/suspend` | `identity.user.suspend` (T2) | `{until?}`; `If-Match` | `200` user. `409 invalid_transition` unless `ACTIVE` |
| 14 | `POST /ops/v1/users/{id}/unsuspend` | `identity.user.unsuspend` (T2) | `{}`; `If-Match` | `200` user. `409 invalid_transition` unless `SUSPENDED` |
| 15 | `POST /ops/v1/users/{id}/disable` | `identity.user.disable` (T3) | `{}`; `If-Match`; approval params `{"user_id"}` | `200` user (`DEACTIVATED`; `auth_accounts.status='DISABLED'`) |

Rules for 12–15:

- `403 self_action` when `{id}` is the `linked_user_id` of the caller.
- One transaction: guarded status update on `version`, revoke every refresh family of the account (`revoke_reason='SUSPENDED'`, `'DISABLED'` or `'OPERATOR'`), the `identity.ops_audit` row, and an outbox row `identity.user.status_changed` (13–15).
- Event `identity.user.status_changed` (payload `{user_id, status, previous_status, changed_at, version}`): the existing outbox relay publishes it to Redis `rt:user:{id}`; Realtime closes every socket of that user when `status != ACTIVE` and refuses new tickets.
- Every service that resolves users through `GET /internal/users/by-oidc` refuses non-`ACTIVE` users, with a cache TTL of at most 60 seconds. The refresh-token path already refuses `SUSPENDED`, `DEACTIVATED` and `DELETED` (`localauth/store.go`), so a suspended user loses access within one access-token lifetime at most, and at once for sockets.
