# Commerce ops API

GL-ADR-068 (**Proposed**). Status: **IMPLEMENTED** (2026-12-11). Service `services/commerce`. Closes DRIFT-33 for Commerce.

Common rules: [ops-auth.md](ops-auth.md), [ops-approvals.md](ops-approvals.md), [ops-audit.md](ops-audit.md). The operator is always the verified `sub` of the ops token; it is the `operator` passed to the existing refund use case and the `actor_id` of the `commerce.ops_audit` row written in the same transaction.

## Routes

| # | Route | Permission (tier) | Body / query | Answer |
|---|---|---|---|---|
| 1 | `GET /ops/v1/wallets/{user_id}` | `commerce.wallet.read` (T0) | — | `200 {account, balance, recent_entries: [...]}` (last 50) |
| 2 | `POST /ops/v1/gift-sends/{id}/refund` | `commerce.gift.refund` (T3) | `{}`; `Idempotency-Key`; `X-Glitch-Approval-Id` | `200 receipt`. Compensating entries sink → sender, once; the send becomes `REFUNDED`. Approval params: `{"gift_send_id": "<id>"}`. A second refund of the same send answers the first receipt |
| 3 | `GET /ops/v1/reconciliation` | `commerce.reconciliation.read` (T0) | — | `200 {accounts, mismatches: [{account_id, cached, entries}], imbalance}` |
| 4 | `GET /ops/v1/dead-letters?limit=` | `commerce.deadletter.read` (T0) | `limit` 1–100 | `200 {items: [...]}` |
| 5 | `POST /ops/v1/dead-letters/replay` | `commerce.deadletter.replay` (T2) | `{event_ids: [1..500 ids]}`; `Idempotency-Key` | `200 {replayed}` |
| 6 | `GET /ops/v1/gift-sends/{id}` | `commerce.wallet.read` (T0) | — | One gift send |

Errors as in [ops-auth.md](ops-auth.md).

## Cosmetics (`services/cosmetics`)

| Route | Permission (tier) |
|---|---|
| `GET /ops/v1/items?q=&status=`, `GET /ops/v1/designers` | `cosmetics.catalog.read` (T0) |
| `POST /ops/v1/items/{id}/retire` (owners keep it) | `cosmetics.item.retire` (T2) |
| `POST /ops/v1/designers/{user_id}/grant`, `/revoke` | `cosmetics.designer.grant` (T2) |

## Internal routes after Phase 2

| Route | After Phase 2 |
|---|---|
| `POST /internal/v1/gift-sends/{id}/refund` | `410 use_ops_api`. The body is not read |
| `GET /internal/v1/reconciliation` | `410 use_ops_api` |
| `GET`/`POST /internal/v1/outbox/dead-letters[/replay]` | `410 use_ops_api` |

`contracts/flares-api.md` is updated in the same change.

## Audit

`commerce.ops_audit`, rules of [ops-audit.md](ops-audit.md). Actions: `commerce.gift.refund`, `commerce.deadletter.replay`; `DENIED` rows for refusals. `GET /internal/v1/ops/audit/by-approval/{id}` answers the approval reconciler.
