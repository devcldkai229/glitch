# GLITCH — IaC Boundaries: Terraform vs Kubernetes/Helm/Argo CD/Traefik

## Decisions to preserve

- Monorepo; independent Go services `services/identity`, `community`, `messaging`, `realtime`, `subscription` and progressively other contexts. No new `services/core` or `glitch-core` without a new ADR. Community is sole owner of membership/channel/RBAC decisions; Messaging is source of truth for committed messages.
- `platform/local/` = Compose + Traefik; `platform/kubernetes/` = kind/k3d/EKS-related Kubernetes manifests, Helm chart/values, controllers and Gateway API route definitions; `infra/terraform/` = AWS infrastructure code. Optional Argo CD manages deployed Kubernetes desired state ONLY after formal adoption.
- Local/on-prem datastore = PostgreSQL + Redis + Elasticsearch/Logstash/Kibana (ELK). No forced Amazon OpenSearch swap. EKS/RDS and managed AWS services are optional and require an approval package.

## Repository conventions (suggestion; inspect actual repository before editing)

```text
infra/terraform/
  bootstrap/state-backend/        # independent, high protection lifecycle
  modules/{networking,iam,eks,ecr,rds,s3,observability,budgets}/
  live/{dev,staging,prod}/
    network/                      # separate root state
    cluster/                      # EKS root state (only when approved)
    data/                         # managed persistent data root (only when approved)
    security/                     # IAM/ECR/guardrails roots as needed
platform/
  local/{compose.yaml,traefik/}
  kubernetes/
    bootstrap/{kind,k3d}/
    controllers/{traefik,cert-manager,external-secrets,metrics-server}/
    gateway/{gatewayclass.yaml,gateway.yaml,routes/,policies/}
    charts/{glitch-service,glitch-web}/
    releases/{local,dev,staging,prod}/
    gitops/{argocd,applications/}  # only if adopted
.github/workflows/                 # PR checks, reviewed image/IaC promotion
```

Do not create every planned folder or AWS module now. Build only what an actual feature and test can exercise.

## Resource ownership matrix — one writer per resource

| Resource / concern | Owner | Not owned by |
|---|---|---|
| Account-level guardrails, IAM roles, OIDC trust, VPC, subnets, SGs, ECR | Terraform AWS roots | Helm app chart |
| EKS cluster, node groups, control-plane auth, base infrastructure | Terraform AWS `cluster/` root | Traefik chart |
| RDS/Secrets Manager resources, S3/state backend | Terraform + designated data owner | Helm apps (create database/schema migrations in service delivery) |
| Kubernetes `Deployment`, `Service`, `ConfigMap`, `NetworkPolicy`, `HTTPRoute`, `Gateway` | Helm or declared GitOps application | Terraform provider simultaneously |
| Traefik Helm release, controller policies and CRDs | Helm, then Argo CD if GitOps adopted | Terraform `helm_release` simultaneously |
| Application/image rollout | Helm (direct dev) OR Argo CD (GitOps after opt-in) | Terraform apply |
| Postgres schema migrations | Owning Go service's versioned migrations | Terraform provisioner/local-exec |
| WebSocket reconnect/draining, realtime app protocol | Go Realtime Gateway + runtime policies | Terraform alone |
| Business ACL/rules, message idempotency | Community/Messaging Go + PostgreSQL | WAF, Traefik, IAM, Redis |

**No double controller ownership.** If Terraform bootstraps Argo CD or Traefik once, document source of truth transfer, stop Terraform from managing the release, migrate state intentionally with review and preserve an ADR. Avoid Terraform/Kubernetes dependency cycle: create EKS first, then bootstrap controllers/Helm out-of-band as a separate step.

## Correct Kubernetes/Gateway design

- Traefik is the selected edge controller for Docker Compose and K8s; prefer Gateway API (`GatewayClass`/`Gateway`/`HTTPRoute`) with controller/version compatibility confirmed. Never propose deprecated `kubernetes/ingress-nginx` as the new default.
- `Service` routes to Go Pods; private services have ClusterIP and do not each receive public ALBs. Private network isolation and proper DB access policies mandatory. Keep media high-bandwidth paths outside the ordinary request router when necessary.
- EKS external traffic may require AWS LB Controller or a Service of type LoadBalancer; evaluate exact ALB/NLB implementation, subnet/security group permissions, TLS ownership, WebSocket behavior, number of hops and cost. Do not assume Traefik alone creates an internet-facing AWS entry without load-balancer/cloud resources.
- Helm can package and deploy workloads. Helm upgrades cannot roll back data migrations or async side effects. Use service-specific health/readiness and graceful WS drain, slow-consumer caps and cursor backfill.
- Resource Helm ownership: `platform/kubernetes/gateway` as standalone release or app chart resources, **never both**. CRD and cluster-scoped resource lifecycle must be documented.
- On EKS, verify Gateway API and cluster add-on version compatibility against current official docs, not static templates. Networking policy enforcement depends on CNI/provider configuration.

## State partition rules

- Start with a few meaningful roots: backend bootstrap, network, cluster, data. Separate dev/staging/prod backend keys, ideally IAM access roles/accounts at maturity. No blanket rule that each cloud resource needs its own state.
- Use explicit stable outputs rather than importing whole cross-root state everywhere. Prefer AWS data-source reads where appropriate and guard access to secrets in remote state.
- Persistent production data must have lifecycle (`prevent_destroy` where appropriate), encryption, backup/restore plan, incident runbook and reviewed destructive change policy. `prevent_destroy` is only one barrier, not an absolute protection if config removed or state manipulated.

## Design acceptance scenarios

- A PR editing `platform/kubernetes/charts/glitch-service` **must not trigger Terraform apply**.
- A PR editing `infra/terraform/modules/eks` runs static IaC checks but does not create EKS.
- A WebSocket routing change tests WSS, idle timeout, draining, reconnect/backfill. 50K RPS API test is separate from 100K WebSocket connection goal or media QoE.
- A new `community-service` DB change is handled by service migrations, not Terraform `null_resource`/`local-exec`.
