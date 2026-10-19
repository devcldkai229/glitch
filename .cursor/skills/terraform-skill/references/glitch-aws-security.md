# GLITCH — AWS Identity, EKS, Terraform State & Security Baseline

## Threat model anchors

Assets: private community messages/search/citations; user profiles and identity; admin/moderation privileges; OIDC signing/JWKS; data-at-rest backups; Terraform state; cloud IAM; CI release artifacts; EKS control plane/secrets; media publish grants and AI inputs. Attackers: unauthorized tenant/member, compromised GitHub PR/contributor, stolen action token, compromised container/pod, leaked state/plan, malicious dependency or misconfigured public endpoint.

## Identity/security non-negotiables

- GitHub Actions AWS assumption via **short-lived OIDC**, separate `plan-readonly` and `apply-limited` roles. Exact `aud=sts.amazonaws.com`; exact subject mapping to the intended repo/ref or GitHub protected environment. Claim format differs for branch vs environment subject; validate actual token and policy. Avoid org-wide `repo:*` wildcards, static access keys and PR fork/cloud trust mixing. Restrict `GITHUB_TOKEN` permissions. Privileged actions need pinned action SHAs, fork isolation and input sanitization.
- IAM least privilege: scope role actions/resources, restrict `iam:PassRole`, set permission boundaries/SCP where available, avoid wildcard `AdministratorAccess`, and log infrastructure-sensitive API actions. EKS cluster access entries/API auth must not default every engineer to cluster-admin.
- Secrets Manager or SSM used by runtime via minimal workload roles. Do not inject DB passwords from Terraform to git, plan artifacts, outputs or logs. `sensitive=true` DOES NOT remove secret from Terraform state; ephemeral/write-only only where supported by actual runtime + provider/attribute combination. Database `manage_master_user_password` is worth considering with exact provider behavior verified.
- State S3 bucket: encryption at rest (SSE-KMS when approved/risk requires), TLS-only bucket policy, block all public access, versioning, scoped IAM including `.tflock` prefix permissions for native locking, access logs/CloudTrail where required, retention and documented state recovery; use `use_lockfile=true` on Terraform >= 1.10. Bootstrap separately from its consumers. Never upload `tfstate`, `*.tfplan`, plan JSON or secret-containing `.tfvars` to public actions artifact storage or chatbot text.
- Security groups: explicitly allow only needed source/destination ports; no DB/Redis/Elasticsearch exposed to public internet; private subnets for stateful stores; evaluate EKS endpoint public/private setup, egress, VPC endpoints, NAT price and network resiliency.

## EKS/Kubernetes hardening (only after user approves paid EKS)

- Private nodes/data plane whenever operationally viable; scoped EKS access entries and cluster admins; audit/control-plane logging configured by explicit log ingestion budget.
- Pod Identity or IRSA bound to specific ServiceAccounts/namespace (not general node role); validate identity path and token audience, minimize egress-to-metadata risk, avoid wildcard pod permissions.
- Kubernetes namespaces and workload-specific ServiceAccounts, automount only as needed; Pod Security Standards (restricted where compatible), non-root/read-only fs/capability drop/seccomp, resource requests/limits, readiness/startup/liveness probes and PodDisruptionBudget when suitable.
- NetworkPolicy default deny after DNS and essential service flows planned; **prove enforcement by the CNI**. Namespace RBAC and admission controls; signed/pinned image digests, private ECR and hardened base images.
- Traefik Gateway API: route namespaces explicitly, dashboard/admin never public, forwarded proxy/trusted headers configured, TLS/cert lifecycle, request-body/timeouts and per-client rate limiting where useful. For WebSocket, add handshake/origin/auth and per-channel ACL checks in Realtime Service; proxy does not replace business authorization.
- Data security: encrypted RDS/backups, per-context DB credentials, migrations only by owning service, no cross-service table access; Elasticsearch projections filtered and current ACL rechecked by Community before private search/RAG returns.

## Supply-chain and plan security

- `terraform fmt -check -recursive`, `init -backend=false`, `validate`, TFLint, Trivy/Checkov, Conftest/OPA (if policy exists), module tests. Scanners can have false +/-; findings require review and policy owner.
- Review dependency provenance: Terraform/provider versions and `.terraform.lock.hcl` committed; GitHub Actions external actions preferably pinned SHAs for privileged workflows; no broad self-hosted runner access for untrusted PRs.
- Treat `terraform show -json` as sensitive. Sharing resource descriptions and **redacted** plan summary is safer than attaching raw binary/JSON plans. Artifact encryption, strict access and short retention are mandatory for an approved plan/apply workflow.
- Do not report SOC2/ISO/FedRAMP certification because scanners pass; retained evidence and external audits are separate.

## Negative tests (must describe, do not run against unauthorized prod)

1. Untrusted PR tries to request OIDC session -> denied.
2. Plan role tries to create/delete resource -> denied.
3. Pod in `messaging` namespace tries to read identity or prod secret -> denied.
4. WebSocket with expired/forged token and private channel subscribe -> denied.
5. Elasticsearch RAG retrieves deleted/role-revoked source -> not disclosed.
6. S3 state/`.tflock` path accessed by wrong environment role -> denied.
7. Security group proposal exposes RDS or EKS admin endpoint publicly -> P0/P1 block.
8. Raw `tfplan.json` upload contains sensitive values -> block upload and redesign artifact flow.
