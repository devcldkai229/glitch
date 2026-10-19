# Patterns, Guarantees & Tradeoffs — GLITCH

## Claim only what the design can prove

| Claim | Scope | Proof required |
|---|---|---|
| Atomic | a single owning PostgreSQL transaction | transaction test with rollback, constraints and outbox |
| Idempotent request | stable client key within documented dedup horizon | same key same payload returns same response; mismatched hash 409 |
| Monotonic message order | committed messages in one channel | lock/UPDATE allocation same txn; unique `(channel_id,channel_seq)`; concurrent writers |
| At-least-once | broker to consumer | repeated sends and inbox/side effects dedup |
| Eventually consistent | asynchronous search/count/notification projections | lag metric, watermark, backfill/reconcile |
| Authorization consistent | current authoritative policy at decision point | revocation race + unavailable-policy tests |
| 99.99% or 50K | explicit user journey/workload, horizon, budget | measured evidence, not test plan or best guess |

**Beware:** DB commit order, publication order and WebSocket receive order are different. A DB transaction holding a row lock may serialize a channel sequence; do not extrapolate global order. Wall clocks cannot be used as distributed source-of-truth ordering. A message may be durably stored but undelivered during network partition; clients recover by cursor.

## Sample send-message timeline

1. Client generates stable `client_message_id` and sends request with OIDC token.
2. Messaging asks Community for permission or consults a valid, revocation-safe authorization mechanism.
3. Begin owning DB transaction. Resolve existing idempotency record or reserve key with guarded unique constraint.
4. Update `channel_sequences` in the same transaction; write `messages`; write versioned `outbox_events`.
5. Commit. Return canonical message ID and committed sequence. If response is dropped, client retries with the same key.
6. Outbox relay publishes one or more times until marked delivered. Consumer inbox guards side effects; realtime may fan out later.
7. Client receives event first, HTTP reply later or no event: dedup/reconcile on canonical ID and stable client key; fetch missed sequences.

**Review questions:** where exactly is ACK? Can a failed txn emit an event? What happens if duplicate request arrives while original is in-flight? Can someone without channel read rights backfill? What if the sender is banned between subscription and send? Is the dedup TTL longer than potential replay?

## Retry design

Define `attempts`, deadline, idempotency class, backoff, jitter, retryable status code, poison handling, DLQ and operator procedure. Backoff jitter avoids synchronized retry storms. Cap total end-to-end budget; eliminate nested retries across layers. No retries by default on arbitrary third-party mutation without durable idempotency key or reconciliation.

## Sagas and compensation

Use sagas for multiple independently committed owners, not for an operation already atomic inside one owner. Each step has stable execution ID, reversible/irreversible status, compensating action, deadline, retry policy, audit and reconciliation. Compensation is a *new business transition*, not time travel. Avoid coupling Chat critical path to billing/AI availability.

## Caches and staleness

Specify keys with tenant boundaries, TTL, invalidation event, version watermark, memory budget, hot-key strategy, and fallback. A cache miss is not permission to expose private data. Redis eviction/restart must not violate business truth. Snapshot authorization requires a clearly bounded staleness policy and recheck for revocation-sensitive operations.

## Time and counters

Use UTC timestamps for recording, not authoritative cross-node ordering. Use unique IDs and aggregate sequence/version for ordering and concurrency. `count` projections may lag; safety-critical quotas/invite uses require guarded writes in authoritative store. Model expiration with tolerated clock skew and a trustworthy owner clock.

## Measuring scale honestly

Capture workload split, test data size/distribution, connection count vs RPS vs msgs/s vs fan-out, warm/cold cache, SLO denominator, region/RTT, CPU/memory/network/DB wait, queue age, error budgets and cost. A 50K RPS target does not imply 50K writes, sockets or LLM calls. Any performance optimization must carry a hypothesis, baseline and before/after evidence.
