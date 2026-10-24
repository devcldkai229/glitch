# Account deletion request + internal user lookups

## Implemented APIs

| Method | Path | Auth |
|---|---|---|
| `POST` | `/me/deletion-requests` | Cognito access JWT (`RequireAccessToken`) + `Idempotency-Key` UUID |
| `POST` | `/internal/users/resolve-batch` | `X-Glitch-Internal-Key` |
| `GET` | `/internal/users/{id}/status` | `X-Glitch-Internal-Key` |

Accepting a deletion request is **not** permanent erasure. Response is `202` (new) or `200` (idempotent replay) with `state=SCHEDULED`.

## State machine (DB enum)

`REQUESTED → SCHEDULED → PROCESSING → COMPLETED`  
branches: `PAUSED_LEGAL_HOLD`, `FAILED`.

HTTP accept path persists **`SCHEDULED`** with `scheduled_for = now + ACCOUNT_DELETION_GRACE_DAYS` (default 30) and sets `user_profiles.status = DELETION_PENDING` in the same transaction. Domain helper `accountdeletion.CanTransition` encodes valid edges for future workers.

Open states (`REQUESTED|SCHEDULED|PROCESSING|PAUSED_LEGAL_HOLD`) are limited to **one per user** via partial unique index `uq_account_deletion_open_user`.

## Transactions / outbox

Accept TX (GORM):

1. Idempotent insert / fetch by `(user_id, idempotency_key)`
2. Reject other open requests (`409`)
3. Flip profile to `DELETION_PENDING` (optimistic: only from `ACTIVE`)
4. Outbox `identity.user.deletion_requested` `{ user_id, request_id, scheduled_for, occurred_at }`
5. Commit — no SNS/SQS inside the TX

Future (not shipped): `identity.user.deletion_started` when entering `PROCESSING`, `identity.user.deletion_completed` when `COMPLETED`.

## Indexes

Reused: `uq_account_deletion_idempotency`, `idx_account_deletion_due (state, scheduled_for)`, `user_profiles` PK.  
Added: partial unique `uq_account_deletion_open_user`. No redundant `id` index on profiles.

## Worker (disabled / not executed)

No `cmd/deletion-worker`. Due query sketch:

```sql
SELECT id, user_id FROM identity.account_deletion_requests
WHERE state = 'SCHEDULED' AND scheduled_for <= now()
ORDER BY scheduled_for ASC
LIMIT 100
FOR UPDATE SKIP LOCKED;
```

Do not treat SKIP LOCKED alone as a durable lease. Do not process `legal_hold=true` / `PAUSED_LEGAL_HOLD` without approved exception handling. **No Cognito AdminDeleteUser, hard PG delete, or S3 purge in this slice.**

## Cross-service obligations (deferred)

Identity announces; each BC consumes outbox/events eventually:

- Community / Messaging / Notification: purge or anonymize per policy
- Search / ES: remove projections
- S3 avatars/attachments: delete after quarantine policy
- Analytics: stop ingestion; backup retention may outlive app delete

Cognito user deletion is a **separately approved** step and is not equivalent to GLITCH data erasure.

## Internal auth + status semantics

- Internal routes use shared secret `IDENTITY_INTERNAL_API_KEY` (same as provision). Traefik `/identity/internal` has no ForwardAuth; fail-closed if key empty.
- Cognito-authenticated ≠ `ACTIVE` GLITCH account ≠ Community channel RBAC. Status endpoint returns Identity `status` only (no `status_reason`).
- resolve-batch: max 100 IDs, dedupe query, preserve input order, `found=false` for missing; never email/OIDC/preferences.

## Reauth note

V1 requires a valid access token. Cognito access tokens do not currently expose `auth_time` in Identity claims; step-up/`auth_time` enforcement is future work.
