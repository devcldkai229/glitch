# Account deletion request + internal user lookups

## Implemented APIs

| Method | Path | Auth |
|---|---|---|
| `POST` | `/me/deletion-requests` | Cognito access JWT + `Idempotency-Key` UUID. `409 owns_communities` (with the list) while the user owns an ACTIVE community; `503` if Community (#61) cannot answer (fail closed) |
| `GET` | `/me/deletion-request` | Cognito access JWT: the open request (banner "deleted on …") or `200 null` when there is none |
| `DELETE` | `/me/deletion-request` | Cognito access JWT: cancel during the grace period → `CANCELLED`, profile back to `ACTIVE`; `409 deletion_in_progress` once erasure started |
| `POST` | `/internal/users/resolve-batch` | `X-Glitch-Internal-Key` |
| `GET` | `/internal/users/{id}/status` | `X-Glitch-Internal-Key` |

## State machine

`REQUESTED → SCHEDULED → PROCESSING → COMPLETED`, branches `PAUSED_LEGAL_HOLD`, `FAILED`, and `CANCELLED` (from `REQUESTED|SCHEDULED` only). Accept persists `SCHEDULED` with `scheduled_for = now + ACCOUNT_DELETION_GRACE_DAYS` (default 30) and flips the profile to `DELETION_PENDING` in the same TX. One open request per user (`uq_account_deletion_open_user`).

## Erasure saga (IMPLEMENTED, migration 00008)

```
deletion-worker ── claim due SCHEDULED (lease 5 min, legal_hold excluded) ──► PROCESSING
   │  same TX: account_deletion_steps(messaging, community, notification, subscription) = PENDING
   │           outbox identity.user.deletion_started {user_id, request_id, services}
   ▼
outbox-relay → SNS glitch-local-domain-events → per-service SQS queue (filter on event_type)
   messaging    : user_content_purge_jobs — keyset batches of 500 oldest→newest, 100 ms pause,
                  one message.author_purged per (batch, channel), sweep pass, then read cursors
                  and leftover uploads purged (no per-message event flood, no long TX)
   community    : memberships → LEFT in batches of 200 (counts, grants, audit, member.left),
                  owned communities archived, pending ownership transfers cancelled
   notification : inbox + preferences deleted, the user's previews in others' inboxes scrubbed
   subscription : USER subscription cancelled now (open invoice voided, entitlements → FREE)
   each answers <service>.user_erasure_completed → glitch-local-identity
   ▼
deletion-worker consumer: step DONE; the last one → COMPLETED, profile DELETED and anonymised
(display name, bio, avatar, locale cleared; deleted_at frees the handle; (issuer, subject) kept
so the account cannot sign back in), interests/blocks/sessions/preferences removed,
identity.user.deleted emitted, cache keys of the old profile evicted.
```

- Every consumer is idempotent; Identity accepts each service's answer once and only for its own step.
- Steps still pending after an hour are re-emitted (payload `services` lists only the pending ones); after 24 emissions the request becomes `FAILED (erasure_timeout)` for an operator.
- Not done here (separate approval): Cognito `AdminDeleteUser`, hard deletes, backups.

## Internal auth + status semantics

- Internal routes use shared secret `IDENTITY_INTERNAL_API_KEY` (same as provision). Traefik `/identity/internal` has no ForwardAuth; fail-closed if key empty.
- Cognito-authenticated ≠ `ACTIVE` GLITCH account ≠ Community channel RBAC. Status endpoint returns Identity `status` only (no `status_reason`).
- resolve-batch: max 100 IDs, dedupe query, preserve input order, `found=false` for missing; never email/OIDC/preferences.

## Reauth note

V1 requires a valid access token. Cognito access tokens do not currently expose `auth_time` in Identity claims; step-up/`auth_time` enforcement is future work.
