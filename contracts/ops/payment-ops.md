# Payment ops API

GL-ADR-068 (**Proposed**). Status: **IMPLEMENTED** (2026-12-11). Service `services/payment`. Closes DRIFT-33 for Payment.

Common rules: [ops-auth.md](ops-auth.md) (token, introspection, step-up), [ops-approvals.md](ops-approvals.md) (T3), [ops-audit.md](ops-audit.md) (headers, audit row). Errors use `{"error": "<code>", "message": "..."}`.

The operator is always the verified `sub` of the ops token. Payment records it as `operator:<staff_id>` in `refunds.requested_by` and in `intent_transitions` (`source='operator'`), and writes a `payment.ops_audit` row in the same transaction.

## Routes

| # | Route | Permission (tier) | Body / query | Answer |
|---|---|---|---|---|
| 1 | `GET /ops/v1/intents?owner=&status=&provider=&from=&to=&cursor=&limit=` | `payment.intent.read` (T0) | Filters are optional; `limit` 1–100 | `200 {items: [intent], next_cursor}` (keyset on `(created_at, id)`) |
| 2 | `GET /ops/v1/intents/{id}` | `payment.intent.read` (T0) | — | `200 {intent, transitions: [...], refunds: [...]}` |
| 2b | `GET /ops/v1/refunds?status=&cursor=` | `payment.intent.read` (T0) | — | `200 {items: [refund], next_cursor}` |
| 3 | `POST /ops/v1/intents/{id}/refunds` | `payment.refund.create` (T3) | `{reason: "OPERATOR"\|"DUPLICATE_PAYMENT"\|"LATE_PAYMENT"}`; `Idempotency-Key`; `X-Glitch-Approval-Id` | `200 intent`. Approval params: `{"intent_id": "<id>", "reason": "<reason>"}`. `409 conflict` when a refund of this payment is live |
| 4 | `POST /ops/v1/refunds/{id}/retry` | `payment.refund.retry` (T2) | `{}`; `Idempotency-Key` | `200 refund`. `409 conflict` when the refund is not `FAILED` or another refund is live |
| 5 | `POST /ops/v1/refunds/{id}/manual-settle` | `payment.refund.manual_settle` (T3) | `{bank_reference}` (4–64 of `A–Z a–z 0–9 - _ .`); `Idempotency-Key`; `X-Glitch-Approval-Id` | `200 intent` (refund `SUCCEEDED`, intent `REFUNDED`, one event). Approval params: `{"refund_id": "<id>", "bank_reference": "<ref>"}`. Audit `details` keeps only the last 4 characters of the reference |
| 6 | `GET /ops/v1/dead-letters?limit=` | `payment.deadletter.read` (T0) | `limit` 1–100 | `200 {items: [...]}` |
| 7 | `POST /ops/v1/dead-letters/replay` | `payment.deadletter.replay` (T2) | `{event_ids: [1..500 ids]}`; `Idempotency-Key` | `200 {replayed}` |

Every write answers `401`, `403 permission_denied`, `403 step_up_required`, `403 approval_required`, `409 approval_invalid`, `400 reason_required` and `503 authority_unavailable` as in [ops-auth.md](ops-auth.md).

## Internal routes after Phase 2

| Route | After Phase 2 |
|---|---|
| `POST /internal/v1/refunds/{id}/retry` | `410 use_ops_api`. The body is not read |
| `POST /internal/v1/refunds/{id}/manual-settle` | `410 use_ops_api`. The body is not read |
| `GET`/`POST /internal/v1/outbox/dead-letters[/replay]` | `410 use_ops_api` |
| `POST /internal/v1/intents/{id}/refunds` | Kept for owning services (Commerce, Subscription: saga compensation). `requested_by` must start with `owner:`; `operator:` → `410 use_ops_api`; reason `OPERATOR` → `400 invalid_input` |
| Intent create, read, cancel | Unchanged |

## Audit

`payment.ops_audit` (migration `00004_ops_audit.sql`), columns and rules of [ops-audit.md](ops-audit.md). Actions: `payment.refund.create`, `payment.refund.retry`, `payment.refund.manual_settle`, `payment.deadletter.replay`; `DENIED` rows for every refusal after token verification. `GET /internal/v1/ops/audit/by-approval/{id}` answers the approval reconciler.
