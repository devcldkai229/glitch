# Distributed Systems Review Checklist

### Ownership & consistency
- [ ] Business fact has one authoritative writer; cross-context ID is logical, not a foreign owner join.
- [ ] Source-of-truth and read-projection clearly distinguished; staleness and reconciliation documented.
- [ ] Multi-step workflow enumerates commit points, partial side effects and compensation.

### Concurrency & retries
- [ ] Retry safety and idempotency scope/hash/TTL defined.
- [ ] Concurrent updates use unique constraints/CAS/locks with deadlock/retry handling.
- [ ] Bounded timeouts, concurrency, buffers, queue retention, retry budgets; no infinite loop.
- [ ] Correlation/causation/event versions prevent obsolete writes and enable audit.

### Security across boundaries
- [ ] AuthN and per-resource AuthZ checked on commands, subscriptions, retrieval and AI citations.
- [ ] Revocation races, permission-unavailable decisions and tenant leaks tested.
- [ ] Logs/events exclude unnecessary PII, bearer tokens and raw private content.

### Operations
- [ ] Status codes/UX show pending, stale, unavailable vs confirmed success.
- [ ] Golden signals + user-journey SLIs, DLQ age and replay runbook have owners.
- [ ] Failures degrade noncritical features independently (Search/AI/Media vs Chat).
- [ ] Load/fault tests map to invariants; report actual measured results and limitations.

### PR review output template

```text
Scope: files/services and relevant FR/ADR
Critical journey + invariant:
Finding [P0/P1/P2/P3] @ path:line
  Counterexample timeline:
  Impact / blast radius:
  Proposed minimal change & tradeoff:
  Exact regression test:
Validation: commands run/results; commands not run/reason
Rollout/rollback & irreversible side effects:
Remaining decisions:
```
