---
name: architecture-review
description: Check a GLITCH diff, branch or design proposal for bounded-context ownership, cross-service coupling, DDD layering inside a Go service, API/event contract changes, BFF misuse and conflicts with Accepted ADRs. Use before merging cross-cutting changes, when adding a service or contract, or when a design doc proposes new boundaries.
---

# Architecture review

Sources of truth, in order: Accepted ADRs (`docs/architecture/architecture-decisions.md`) → requirements → curated docs → Word baselines. Code decides what is implemented (`docs/architecture/current-repository-map.md`). Known conflicts: `docs/architecture/architecture-drift.md`. For distributed-workflow depth (retries, ordering, partial failure), use `.cursor/skills/distributed-systems-review/SKILL.md`.

## 1. Scope the change

```bash
git diff --stat main...HEAD
git diff main...HEAD -- <paths>
pnpm exec nx show projects --affected --base=main --head=HEAD
```

Classify each touched path by owner (web, gateway-auth, identity, community, messaging, notification, subscription, realtime, infra, docs).

## 2. Checks

| # | Check | How |
|---|---|---|
| A1 | No cross-service imports | `grep -rn 'glitch/services/<other>' services/<svc>` must be empty; nothing imports another service's `internal/` |
| A2 | No cross-schema SQL | grep repository SQL and models for other schema names (`community.` inside identity, etc.) |
| A3 | Layering | `internal/domain` imports no `gorm`, `net/http`, `aws-sdk`, `pgx`; application uses ports. New application → adapter imports beyond the known DRIFT-11 pattern are findings |
| A4 | Authority | Permission decisions for community/channel resources live in Community; BFF and Realtime do not decide access; caches are not authority (GL-ADR-010/026) |
| A5 | Contracts | Changed request/response or event payload? Documented in `contracts/` or the service notes, backward compatible (additive), versioned events with `event_id`, `schema_version`, `occurred_at` |
| A6 | Async facts | State change + outbox row in one transaction; consumers idempotent via `consumer_inbox`; no claim of exactly-once |
| A7 | Deployable boundaries | No new service, `glitch-core`, `access-service` or shared business package without an ADR. New service registered in CI (`tools/ci-affected.mjs`) |
| A8 | ADR conflicts | Does the change contradict an Accepted ADR or decide an Open one (P01–P10)? Then it needs an ADR, not a silent change |
| A9 | Docs truth | Status changes reflected in `current-repository-map.md`; resolved drift rows removed |

## 3. Output

```
Verdict: OK | OK with findings | Needs ADR | Blocked
Findings (P0 → P3): severity | path:line | rule (A1..A9 / ADR id) | what breaks | minimal fix
Contracts touched: …
ADR needed: yes/no — why
Not checked: …
```

Report only; do not restructure code during a review.
