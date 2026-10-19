# GLITCH — AWS Cost Review, Authorization & No-Surprise-Provisioning

This is a **mandatory policy** for `terraform-skill` on GLITCH. Applies to dev, staging, prod, personal AWS accounts, ephemeral environments and cloud integration tests. Treat all unapproved AWS state-changing work as **PLAN_ONLY**. Never assume the user has an AWS Free Tier or that budgets impose a hard cap.

## Stage decision: local first

| Stage | Default runtime | Billable AWS provisioning | Exit criteria |
|---|---|---|---|
| G0: repo/IaC skeleton | Terraform HCL source, GitHub CI | **NONE** | `fmt`, `validate` (offline init), lint, mock tests, policy scan passing |
| G1: local functional | Compose + Traefik, local PostgreSQL/Redis/ELK | **NONE** | Go auth/community/message vertical slice works and is observable |
| G2: local orchestration | kind/k3d + Helm + Traefik Gateway API | **NONE** | probes, rollout, network policy, test reruns, rollback rehearsal |
| G3: AWS sandbox, explicit opt-in | minimal AWS pieces only (e.g. backend/ECR or scoped compute) | Only approved resources | cost plan, OIDC, cleanup/TTL, monthly ceiling, approvals documented |
| G4: AWS EKS dev, explicit opt-in | EKS + nodes/network (optional) | **Substantial, ongoing** | verified cluster admission/security, rollout, cost/usage measurement |
| G5: staging/prod, explicit opt-in | HA services + managed data plane only when requirements justify | Higher recurring cost | data restore drills, SLO/error-budget evidence, incident runbooks, approved budget |

**EKS is NOT required to learn Helm or Kubernetes.** ECS is not the chosen target unless the owner opens an ADR. Do not create two parallel AWS deployment tracks by default.

## Mandatory approval packet — before ANY apply, destroy, managed test or paid resource creation

1. **WHO/WHERE**: AWS account ID or designated alias; region; environment; requester/owner; intended IAM role; current state key/backend and lock status.
2. **WHAT**: root path, desired change, Terraform/provider locked versions, plan timestamp/commit hash, all added/modified/replaced/destroyed resources including implicit dependencies. State whether anything public/internet-facing or data-bearing is changing.
3. **WHY**: user story or acceptance criterion; why local/kind cannot satisfy it; lower-cost alternatives considered; proposed timeout/TTL or kill/teardown policy.
4. **COST (USD, region-specific, non-invented)**: on-demand recurring baseline, usage-driven variables, one-off costs, tax/egress/data transfer; existing bill impact; Infracost or Pricing Calculator source + assumptions + date; show what is **unpriced**. Report estimate RANGE if usage uncertain, not false precision.
5. **BUDGET**: user-approved monthly spend threshold, alerts at progressively earlier levels, explicit notice that Budgets are **not hard caps**, owner for daily verification and stop/teardown plan. Prefer resource quotas and shorter-lived resources where practical.
6. **SECURITY**: state S3 bucket/IAM/KMS/encryption/lock; OIDC trust and environment mapping; network exposure, workload roles, secret handling; scan output and exceptions.
7. **RELIABILITY**: impact to messages/tenants and persistent data, backups/restore check, RTO/RPO expectation, maintenance window, canary and rollback path. Note that changing DB schema and destroying cloud resources are NOT reverted by redeploying an image.
8. **APPROVAL**: specific explicit user authorization for the named operation and scope; record link/decision, operator, time, plan digest and cost assumptions. If ANY essential element missing => **BLOCKED_FOR_APPLY**.

### Service-level AWS recurring cost checklist (do NOT invent dollar prices)

| Component | Important drivers | Safer GLITCH default |
|---|---|---|
| EKS cluster | Cluster control-plane hours, Kubernetes version support tier | kind/k3d first; no EKS until explicitly justified |
| Compute/nodes | EC2/Fargate hours, storage and unused capacity; autoscaling floor | local K8s, then smallest approved cluster + scale to zero where viable |
| NAT Gateways | Hourly charge per NAT + processed GB, AZ count | evaluate VPC endpoints/controlled egress and architecture; do not silently add multiple NATs |
| ALB/NLB | Load balancer hours/LCU/NLCU, logs and traffic | only one approved entry design; no duplicate Traefik+ALB layers without reason |
| RDS PostgreSQL | Instance + storage + IOPS + backups, Multi-AZ costs | local PostgreSQL early; RDS only after security and recovery design |
| Redis/ElastiCache | Node/serverless usage, replicas, cross-AZ | local Redis/Valkey early; auth source always PostgreSQL/Community |
| ECR/S3/Backups | Stored GB, requests, replication, backup retention | immutable artifacts, lifecycle, controlled retention; state is protected |
| CloudWatch/OTel | Ingestion, indexed logs, metrics cardinality, traces and retention | sampling and cardinality budgets; OBSERVA compatibility |
| Queues/events | EventBridge/SQS requests, DLQ/retention, cross-region transfer | local broker/emulator first; only when chosen workload requires |
| ELK/search | Self-host node/disk/heap, snapshots, network; managed search is different | **Elasticsearch**, not automatically OpenSearch |
| OME/media | EC2 CPU/GPU as needed, outbound video GB, concurrent viewers | off by default and benchmark QoE/bandwidth separately |
| AI/ML | Inference tokens/GPU uptime, embeddings, jobs, datasets/egress | CPU/local first, batch controls, quotas/cost per task |
| Traffic | Inter-AZ/inter-region transfer, internet egress, CDN | explicitly estimate; often dominant for WebSocket/media |

### Required cost estimate presentation

```text
AWS COST / APPROVAL GATE (GLITCH)
Account / Region / Env: UNKNOWN until confirmed
Operation: PLAN ONLY (no apply authorized)
Resources: [table of add/change/delete/replace]
Base cost / month: NOT YET ESTIMATED (do not fill with invented USD)
Variable cost drivers: [requests, EKS nodes, NAT GB, egress, RDS storage, logs]
One-time & cleanup cost: [pending]
Approved monthly ceiling: NOT PROVIDED -> BLOCKED_FOR_APPLY
Source, assumptions, pricing timestamp: [cite or pending]
Security/IAM/state checks: [pass/fail/unverified]
Backup/recovery / rollback and TTL: [defined/pending]
Decision: PLAN_ONLY / BLOCKED_FOR_APPLY
```

## Resource lifecycle and rollback caveats

- **Never create test infrastructure** merely to verify CI or Terraform tests without approval. Terraform `test` runs with `command=apply` or Terratest can create and charge for AWS resources. Mock tests do not prove cloud behavior.
- No scheduled delete of unknown production/test resources. Auto-cleanup rules must be bounded by explicit project tags, dedicated account/scope and separately reviewed policy. **TTL is a plan; not a guarantee of auto-removal.**
- `terraform destroy`, `state rm`, `import`, `force-unlock`, `moved` workflows, `helm uninstall`, `kubectl delete` require separate owner authorization; recovery may involve actual data backups, not just state restoration.
- Never assert 'free tier' or 'budget configured' without current user-account evidence.
