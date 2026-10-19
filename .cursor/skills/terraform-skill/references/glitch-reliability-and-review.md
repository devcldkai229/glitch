# GLITCH — Operational Readiness and Review Standard for IaC

## Workload-aware reliability

- Core messaging target: 99.99% rolling 30-day availability and P99 send ACK <= 500ms / read history <= 300ms are **unverified targets**, scoped by load test environment and measured traffic. Terraform cannot prove them.
- Baseline HTTP exercise target is read-heavy 50K aggregate RPS (70% read history, 20% metadata, 6% send, 4% other writes); WebSocket connections, message fan-out, AI inference, OME media egress are **different workloads** and must have separate datasets, metrics, load generators, resource budgets and tests.
- Correctness invariants: message + outbox + channel sequence committed atomically before ACK; duplicate client message_id returns original message; async queue consumers idempotent; HTTP cursor backfill repairs WS gaps; search is eventual and authorization-aware; no Elasticsearch/Redis claims as system of record.

## Cloud/platform failure review

| Failure | IaC/platform mitigation | Verification |
|---|---|---|
| One Pod/node lost | replica/spread policies, PodDisruptionBudget only where sensible, safe image rollout | terminate approved local Pod/node, check user-visible degraded path |
| AZ failure | EKS nodes across AZ, safe RDS Multi-AZ only if approved, capacity headroom | architectural dependency diagram + isolated chaos drill |
| PostgreSQL outage | connection-pool limits/backpressure and owner-run backup/PITR policy | restore actual backup in **approved sandbox**, check RPO/RTO |
| Secret leak | tightly scoped OIDC IAM, redacted logs, rotation runbook | negative credential access checks; no production leak simulation |
| WS node draining | graceful shutdown, close/resume token or cursor, bounded queues, reconnection jitter | reconnect storm/cursor gap test, P99 and drop metrics |
| Queue delay or duplicate | DLQ, inbox/idempotent handlers, backlog-age alerts | inject duplicate/poison event with approved local emulator |
| Search/AI outage | fallback keyword/no-answer/degraded notice | fault toggle, ensure messaging still works |
| Terraform backend lock/state issue | S3 lockfile, versioning, IAM, recovery runbook | dry-run table-top exercise; no unapproved `force-unlock` |
| AWS budget anomaly | budget alerts, Cost Explorer review, resource ownership/TTL, teardown decision | compare measured bill to approved estimate daily in test |

## Evidence & observability

- AWS: CloudTrail for sensitive API actions, CloudWatch alarms for cluster/network/data, opt-in data events with log-cost estimate. OTel traces/metrics/logs routed in a controlled way so OBSERVA can correlate service, deployment, env, tenant-safe identifiers and incident faults.
- Watch cost-bearing observability: high-cardinality metrics, log ingestion, retention, traces, CloudWatch/AWS transfer. Never put private message bodies or secrets in logs. Resource owners must define sampling, budgets and retention.
- S3 state backup/restore procedure is independent from application DB backup. Storing state does not store database data. `terraform destroy` on RDS can cause unrecoverable data loss if backups not handled.

## Reviewer classification

- **P0 BLOCK:** unapproved AWS billable mutation/destroy; public exposure of terraform state/secrets/private DB; uncontrolled production replacement/data-loss path; permissions allowing arbitrary OIDC repo assumed privileged role.
- **P1 HIGH:** missing cost packet; unknown monthly spend; exposed RDS/Redis/EKS admin route; wildcard IAM; CI auto-apply from `main`; missing prod recovery plan; provider downgrade/upgrade causing destructive churn.
- **P2 MEDIUM:** poor cost tags/retention, no observability signal, missing policy scan, insecure but not directly exploitable overly broad egress, insufficient version pinning.
- **P3 LOW:** naming/readme consistency, missing examples, noncritical style.

## Report template (must follow in Cursor outputs)

```text
GLITCH TERRAFORM REVIEW
Task / actual repository files:
Current versions, provider, state root:
Account / region / environment: [if unknown: BLOCKED FOR APPLY]
Decision: PLAN_ONLY | BLOCKED_FOR_APPLY | APPROVED_FOR_EXACT_SCOPE
Scope: resource add/modify/replace/destroy; AWS accounts/AZs
Monthly base + variable + one-time cost: [source and date OR NOT ESTIMATED]
Security: IAM, state, network, secrets, EKS/Helm ownership
Reliability: backups, failure domains, rollout, restoration, SLO risks
Findings: P0/P1/P2/P3 with file:line and testable reproduction
Validation performed (tool output) / proposed (not run):
Cost/approval blockers and next safe step:
```

## Honest evidence

Do not claim Terraform lint, scans, priced forecast, test success, AWS availability, architecture compliance or production readiness without command outputs and access to the real account. Present proposed controls separately from implemented controls.
