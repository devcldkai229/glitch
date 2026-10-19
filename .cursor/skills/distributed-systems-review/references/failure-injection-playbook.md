# Fault Injection & Invariant Test Playbook — GLITCH

Use isolated local or disposable test infrastructure. Never run chaos against production without explicit scope/approval and rollback/runbook. Prefer deterministic interleavings and state assertions over sleep-heavy flakes.

| Scenario | Injection | Must prove |
|---|---|---|
| F-001 duplicate sends | 100 parallel same client key | exactly one canonical message and one sequence; same reply identity |
| F-002 commit then lost response | cut HTTP after DB commit | retry returns committed message, no second insert |
| F-003 rollback before commit | DB kill/abort transaction | no success ACK and no authoritative event |
| F-004 relay crash | publish then crash before outbox ack | later redelivery, no duplicated business side effect |
| F-005 duplicate consumer delivery | replay same event many times | inbox/unique guard, consistent projection |
| F-006 poison event | invalid required payload/version | bounded failure, DLQ, healthy messages progress |
| F-007 delayed search | block ELK consumer | canonical chat works, lag visible, reconcile later |
| Reorder edit/delete | deliver revision n+1 then n | never revive deleted/stale contents |
| Permission revocation | revoke role while socket subscribed/search active | unauthorized data not returned or streamed after enforced bound |
| Retry storm | fail dependency with burst clients | bounded in-flight, backoff, no amplification collapse |
| WS slow consumer | pause reads on many sockets | bounded buffers, disconnect and cursor replay, no OOM |
| WS restart | kill gateway pod during burst | reconnect/backfill; duplicates reconciled; no false delivery guarantee |
| Hot channel | high concurrent sends same channel | unique ordering, latency/lock wait quantified, no ghost ACK |
| DB failover | restart PostgreSQL primary in test | clear API errors, retry-safe writes, no acknowledged loss |
| Quota race | 50 simultaneous requests for last slot | max limit never exceeded |
| RAG permission change | delete/privatize source after index | final source recheck prevents leakage |
| Media process failure | stop OvenMediaEngine | chat still works, media failure surfaced independently |

**Evidence checklist:** test seed, versions, topology, exact fault timing, expected vs actual rows, `event_id`/message ID/seq, relevant trace, metrics and query logs (redacted), mean/p95/p99 with sample count, CPU/DB locks/queue age, success/failure, repeatability.

**Tools by scope:** Go tests and `-race` (race bugs); Testcontainers (DB broker state); Toxiproxy/netem (network faults); k6/Vegeta (HTTP profiles); dedicated WS load generator (connection/fan-out); Kubernetes test cluster and OBSERVA traces (restart and correlation). These are candidates, not mandatory dependencies.

**No misleading guarantees:** passing one chaos test does not prove 99.99% availability or durability under all failure domains. Document what was actually exercised and what remains untested.
