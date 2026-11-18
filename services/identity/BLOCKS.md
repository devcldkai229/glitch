# User blocks (Identity-owned)

`identity.user_blocks` is the source of truth for directional user-to-user
blocks. Caller identity always comes from the verified access token (OIDC →
profile); never from a client-supplied blocker id.

## Local API (Traefik `/identity` strip → service paths)

| Method | Path | Notes |
|---|---|---|
| `POST` | `/me/blocks` | Upsert permanent block (`reason_code=USER_CHOICE`). Body: `{ "blocked_user_id": "<uuid>" }`. Client `expires_at` is rejected (V1 permanent-only). Idempotent **200**. |
| `GET` | `/me/blocks` | Active blocks for the caller only. Keyset cursor `(created_at, id)` DESC. `limit` default 20, max 50. Hydrates public `handle` / `display_name` when the target profile still exists. |
| `DELETE` | `/me/blocks/{userId}` | Hard delete. Missing pair → **204** (idempotent). Never reveals reverse blocks. |

### Internal check (service-to-service, `X-Glitch-Internal-Key`)

`POST /internal/users/blocks/check` `{ "actor_id": "<uuid>", "user_ids": ["<uuid>", …≤500] }` →
`{ "blocked_by": [...], "blocking": [...] }`. `blocked_by` = users in the list with an active
block **on the actor**; `blocking` = users the actor has actively blocked. Expired blocks are
ignored; the actor and duplicates are skipped. Notification drops `blocked_by` recipients of a
mention/reply (directional rule below). Both lookups use `uq_user_blocks`; no new index.

### Domain rules

- Self-block → **400**.
- Target must parse as UUID; new blocks require an **ACTIVE**, non-deleted profile → otherwise **404** (no status leak).
- Upsert: `ON CONFLICT (blocker_user_id, blocked_user_id)` updates `updated_at`, bumps `version`, clears `expires_at` (reactivates expired).
- List filters `expires_at IS NULL OR expires_at > now()`.
- Outbox (same TX): `identity.user.blocked` / `identity.user.unblocked` with payload `{ blocker_user_id, blocked_user_id, occurred_at }`.

## Directional semantics

A block from A→B means A blocked B. It does **not** imply B blocked A.
Downstream ACL must check the relevant direction for the action:

- Messaging / DM: suppress delivery and thread visibility when either party has
  an active block (product policy; Identity only stores the edge).
- Mentions / notifications: do not notify a blocker about the blocked user
  (and typically not the reverse for privacy).
- Discovery / search / realtime presence: exclude blocked users from
  suggestions and presence fan-out according to product rules.
- Community RBAC remains authoritative for channel membership; blocks are an
  additional personal mute/ignore layer, not a substitute for bans.

## Downstream (deferred)

Messaging, Notification, Discovery, Realtime, and Search must re-read blocks
(or consume the outbox) before acting. Identity does not ship consumers in this
slice. Prefer fail-closed when authoritative block state is unavailable for a
sensitive action.
