# Platform, AI and case ops API

GL-ADR-068 (**Proposed**). Status: **IMPLEMENTED** (2026-12-11). Identity owns flags and cases (migration `00018_ops_center.sql`); each service answers for its own queue and audit.

## Every service

| Route | Permission |
|---|---|
| `GET /ops/v1/audit?outcome=&actor=&target=&action=` | `audit.log.read_all`, or `audit.log.read_own` within the role's audit scope |
| `GET /ops/v1/queue` → `{items: [{name, pending, oldest_seconds, dead}]}` (services with an outbox) | `platform.queue.read` |

`POST /ops/v1/audit/export` `{service, from, to}` is Identity's: `audit.log.export` (T3), target `audit:{service}`.

## Flags (Identity)

`GET /ops/v1/config`, `GET /ops/v1/ai/state` → `{flags, overrides}`. Keys are fixed in `opsflag.go`. `value: null` removes an override.

| Route | Permission (tier) |
|---|---|
| `POST /ops/v1/config/{key}` `{value}` | `platform.config.edit` (T3), target `config:{key}` |
| `POST /ops/v1/ai/policies/{key}` `{value}` | `ai.policy.edit` (T3), target `ai_policy:{key}` |
| `POST /ops/v1/ai/stop-all`, `/ai/stop/{feature}` `{value}` | `ai.emergency.stop` (T2) |
| `POST /ops/v1/ai/providers/{name}` `{value}` | `ai.provider.toggle` (T2) |
| `POST /ops/v1/ai/budgets` `{value, scope_type?, scope_id?}` | `ai.budget.adjust` (T2) |
| `POST /ops/v1/ai/scopes/{lens\|interpreter\|voice_memory}` `{value, scope_type, scope_id}` | `ai.<feature>.disable` (T2) |

Services read `GET /internal/v1/ops/flags` with their own `OPS_SERVICE_KEY` and cache it for 10 seconds; when Identity is down they keep the last known values. AI services also answer `GET /ops/v1/usage` (`ai.usage.read`); Lens answers `GET /ops/v1/lens-audit?channel_id=` (`ai.lens_audit.read`).

## Cases (Identity)

`GET /ops/v1/cases?status=&assignee=&target=`, `GET /ops/v1/cases/{id}` (`case.case.read`); `POST /ops/v1/cases`, `POST /ops/v1/cases/{id}` (`case.case.manage`); `POST /ops/v1/cases/{id}/assign` `{assignee_id: "me"|<staff id>|null}` (`case.case.assign`).

## Me (Identity)

`GET /ops/v1/me` → roles, permissions with tiers, what the caller may approve, audit scope, reason codes and `mfa_at`. The console decides what to show from this; each service still authorizes every call.

## The console

`apps/ops` (port 3100) forwards only to the fixed service list and only to `/ops/v1/*`. Ops tokens stay in the BFF's memory.
