# Ops approvals: four-eyes control for T3 actions

GL-ADR-068 (**Proposed**). Status: **PLANNED** (Phase 1 backend, used by Phase 2). Design: [ops-center-master-design.md](../../docs/architecture/ops/ops-center-master-design.md) §7.3.

Identity holds the approval record (governance data). The owning service still executes the action and records it in its own audit. Identity never executes domain actions.

## States

```
PENDING → APPROVED | REJECTED | EXPIRED | CANCELLED
APPROVED → EXECUTING → EXECUTED | EXECUTION_FAILED
APPROVED → EXPIRED
```

`REJECTED`, `EXPIRED`, `CANCELLED`, `EXECUTED` and `EXECUTION_FAILED` are final. An approval is used at most once.

## Binding

An approval binds one exact action:

| Field | Meaning |
|---|---|
| `domain` | First segment of the permission (`payment`, `identity`, …) |
| `action` | The permission id, e.g. `payment.refund.manual_settle` |
| `target_ref` | `<type>:<id>`, e.g. `refund:01938…` |
| `params_hash` | Lowercase hex SHA-256 of the canonical JSON of the action parameters (keys sorted, no insignificant whitespace, UTF-8, numbers as integers in minor units). Each action documents its parameter object in its `*-ops.md` |
| `requester_id` | Staff who asked; only this staff member can execute it |
| `reason_code`, `reason_note`, `case_id` | Copied into the domain audit |
| `expires_at` | Default 24 hours after creation (approved or not) |

## Routes (Identity)

All need an ops token. Writes need `X-Glitch-Ops-Reason` and step-up.

| # | Route | Permission | Body / answer |
|---|---|---|---|
| 1 | `POST /ops/v1/approvals` | The requester must hold `action` itself | `{action, target_ref, params, reason_code, reason_note?, case_id?}`. Identity computes `params_hash` from `params` and does not keep `params` beyond a display summary of allow-listed keys. `201 {id, status: "PENDING", params_hash, expires_at}`. `400 not_approvable` when `action` is not a T3 permission |
| 2 | `GET /ops/v1/approvals?status=&domain=&mine=&cursor=` | `identity.staff.read`, or any `approved_by` permission (sees its domains), or own requests | Keyset page of approvals |
| 3 | `GET /ops/v1/approvals/{id}` | Same as 2 | One approval with its history |
| 4 | `POST /ops/v1/approvals/{id}/decision` | The action's `approved_by` permission | `{decision: "APPROVE"\|"REJECT", note?}`. Guarded update on `version`. `403 self_approval` when the approver is the requester; `409 not_pending`; `410 expired` |
| 5 | `POST /ops/v1/approvals/{id}/cancel` | Requester only | `200`, `409 not_pending` |

Internal (service → Identity, `X-Glitch-Internal-Key`):

| # | Route | Body | Answer |
|---|---|---|---|
| 6 | `POST /internal/v1/ops/approvals/{id}/claim` | `{service, action, target_ref, params_hash, requester_id}` | `200 {id, reason_code, reason_note, case_id, approver_id}` and the state moves `APPROVED → EXECUTING` in one guarded update. Any mismatch, other state or expiry → `409 approval_invalid` with `detail: mismatch\|not_approved\|used\|expired`. Mismatch details are never more specific than this |
| 7 | `POST /internal/v1/ops/approvals/{id}/complete` | `{outcome: "EXECUTED"\|"EXECUTION_FAILED", audit_id}` | `200`. Idempotent for the same `audit_id` |

## Execution in the owning service

1. The `/ops/v1` route verifies the token and introspects ([ops-auth.md](ops-auth.md)).
2. It computes `params_hash` from the request itself, never from a client-sent hash.
3. It claims the approval (#6). A `409` becomes `403 approval_required` or `409 approval_invalid` to the caller.
4. In one transaction: the domain change and the audit row with `approval_id`.
5. It completes the approval (#7) after the commit. If the domain transaction fails, it completes with `EXECUTION_FAILED`.
6. If step 5 cannot reach Identity, a reconciler in Identity resolves approvals stuck in `EXECUTING` for more than 10 minutes by asking the owning service `GET /internal/v1/ops/audit/by-approval/{id}`: found → `EXECUTED`, not found → `EXECUTION_FAILED`.

## Governance rules

- Approver ≠ requester, always, including PLATFORM_ADMIN.
- Granting `PLATFORM_ADMIN` or `SECURITY_AUDITOR` needs `governance.access.approve` from another PLATFORM_ADMIN. The bootstrap exception (`identity-cli staff bootstrap`, fewer than 2 live admins, counting `INVITED` and `ACTIVE`) is the only path without an approval, and it is audited with `actor_type=SYSTEM`.
- A decision needs step-up within 5 minutes.
- Every create, decision, claim, completion and expiry is a row in `identity.ops_audit`.
- Metric `ops_approvals_pending{domain}`; approvals older than 12 hours raise a P3 alert (Phase 1 observability).
