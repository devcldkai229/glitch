# Ops audit: what every operator action records, and the request headers

GL-ADR-068 (**Proposed**). Status: **PLANNED** (Phase 1 Identity, Phase 2 Payment and Commerce). Design: [ops-center-master-design.md](../../docs/architecture/ops/ops-center-master-design.md) §7.1.

Each service records the operator actions on its own data in its own schema (`<svc>.ops_audit`, or an existing audit table extended by a new migration). There is no central audit database. A later read-only projection may index `audit.ops.*` events; the domain tables stay the source of truth.

## Request headers on `/ops/v1` writes

| Header | Needed for | Rules |
|---|---|---|
| `Authorization: Bearer <ops token>` | All | [ops-auth.md](ops-auth.md) |
| `X-Glitch-Ops-Reason` | T1–T3 | A code from the reason catalogue below |
| `X-Glitch-Ops-Note` | Optional | At most 500 characters, plain text, no personal data. UTF-8, percent-encoded |
| `X-Glitch-Case-Id` | When the action belongs to a case | UUID |
| `X-Glitch-Approval-Id` | T3 | [ops-approvals.md](ops-approvals.md) |
| `X-Glitch-Breakglass-Id` | Break-glass reads (Phase 5) | UUID |
| `Idempotency-Key` | T2–T3 | 8–128 visible ASCII characters. Same key and same parameters → same answer; same key, other parameters → `409 idempotency_conflict` |
| `If-Match` | Where the resource has a version | `412 version_mismatch` |

Any `operator_id`, `actor_id` or `requested_by` field in a body is ignored. The operator is always the verified `sub`.

## Reason catalogue (v1)

`USER_REQUEST`, `FRAUD`, `POLICY_VIOLATION`, `LEGAL_REQUEST`, `INCIDENT`, `PROVIDER_FAILURE`, `DATA_CORRECTION`, `ACCESS_CHANGE`, `SECURITY_REVIEW`, `TEST` (refused outside local and dev). The list lives next to `permissions.yaml` in `opsauth`; adding a code bumps `policy_version`.

## Audit row

| Column | Type | Rules |
|---|---|---|
| `id` | uuid | UUIDv7 from Go |
| `at` | timestamptz | Set by a `BEFORE INSERT` trigger to the database clock; a writer cannot backdate a row past the retention |
| `actor_type` | text | `CHECK (actor_type IN ('OPERATOR','SYSTEM'))` |
| `actor_id` | uuid | Staff id from the verified token; NULL only for `SYSTEM`. On a `FAILED` sign-in row it is the staff member targeted, not an authenticated caller |
| `ops_session_id` | uuid | `sid` from the token. NULL for `SYSTEM` rows and for sign-in rows written before a session exists (failed password or code, invite accept, enrolment) |
| `action` | text | Permission id |
| `target_type`, `target_id` | text | e.g. `refund`, the refund id |
| `reason_code` | text | Required for T1–T3 |
| `reason_note` | text | `CHECK (char_length(reason_note) <= 500)` |
| `case_id`, `approval_id`, `breakglass_id` | uuid | Nullable |
| `idempotency_key` | text | Nullable |
| `request_id`, `correlation_id` | text | From the telemetry context |
| `policy_version` | integer | From introspection |
| `outcome` | text | `CHECK (outcome IN ('SUCCEEDED','DENIED','FAILED'))` |
| `denied_reason` | text | For `DENIED` |
| `details` | jsonb | Only the keys allow-listed for that action (for example `{"bank_reference_suffix": "…1234"}`); never message bodies, tokens, full emails or card data |

Rules:

- `SUCCEEDED` rows are written in the same transaction as the change. `DENIED` and `FAILED` rows are written in their own transaction, because no change happened.
- Append-only: a trigger refuses `UPDATE`, `TRUNCATE`, and `DELETE` of rows newer than 365 days (pattern of `services/lens/migrations/00006`–`00008`). A retention job deletes older rows in batches.
- Index `(at)` for retention; `(actor_id, at DESC)` and `(target_type, target_id, at DESC)` for the audit views; `(approval_id)` partial `WHERE approval_id IS NOT NULL` for the approval reconciler.
- Sensitive reads are audited too: `identity.user.pii_reveal`, `messaging.report.read` of evidence, every break-glass read, `audit.log.export`.
- Each service exposes `GET /internal/v1/ops/audit/by-approval/{id}` (for the approval reconciler) and, from Phase 4, `GET /ops/v1/audit?actor=&target=&action=&from=&to=&cursor=` gated by `audit.log.read_own` / `audit.log.read_all`.

## Metrics

`ops_actions_total{service, action, tier, outcome}` from `opsauth` (bounded: `action` comes from the catalogue, never from the request).
