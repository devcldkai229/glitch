# CI/CD & Platform Security Gates — GLITCH

## Suggested progressive gates

| Phase | Minimum security gate | Defer until needed |
|---|---|---|
| PR from first commit | go test/lint, web/python checks, secrets scan, dependency/SAST triage, contract tests, Terraform fmt/validate, helm lint/template, review | paid cloud integration |
| Release candidate | build once from approved commit, pin digest, SBOM, image+IaC scanning, policy check, deploy ephemeral/local staging, auth negative tests, release notes | advanced admission attestations if no target cluster |
| Kubernetes staging | namespace/RBAC/pod security, NetworkPolicy verified on chosen CNI, resource/probes, TLS, canary/smoke checks, rollback drills | multi-cluster GitOps |
| AWS production | OIDC deployment role, protected env approval, reviewed immutable Terraform plan, separate state, cost estimate/budgets, least privilege, backup recovery test, admission & drift alerts | automatically applying unknown drift |

## GitHub Actions safe workflow review

1. Evaluate `on:` triggers: PR code is untrusted, never assume fork is safe; avoid `pull_request_target` checkout+run pattern.
2. Audit top-level and per-job `permissions`; use `contents: read` default; OIDC only for the trusted deploy job. Constrain AWS IAM trust `aud` and `sub` to exact repo and branch/environment. Note protected environment `sub` differs from branch `sub`.
3. Pin third-party actions and image versions/digests for privileged pipelines; evaluate external supply chain/renovations. `actions/checkout` credentials should not persist unnecessarily.
4. Separate untrusted lint/test from privileged plan/apply. Do not allow artifacts or Terraform plan produced by untrusted PR to be deployed without provenance/review. Watch PR comments and user-supplied inputs used in shell.
5. Plan jobs run `terraform init` against approved state. Attach cost and security policy results for review; protect plan artifact from unauthorized readers, no public JSON state/secret leaks; apply approved saved plan under exclusive concurrency/state lock.
6. Verify source commit SHA, locked dependencies, artifact image digest and environment version; preserve audit events and quick rollback metadata.

**Never copy a generic workflow verbatim:** ensure `working-directory` matches `infra/terraform/live/<env>/<component>/`, backend and credentials exist, trust policies/approval rules are enforced, `terraform test` uses mocked providers unless explicitly allowed to create cloud resources, and `apply` cannot run from unreviewed PR code.

## Ownership table

| Kind | Owner | Forbidden conflict |
|---|---|---|
| VPC, subnets, EKS, RDS, ECR, IAM, S3 state | Terraform | helm/app code creating shadow AWS resources without ADR |
| In-cluster Traefik controller, cert-manager, metrics, app charts | Helm or Argo CD chosen owner | Terraform and Argo both owning same release |
| Gateway/HTTPRoute, Deployment, Service, HPA, PDB, NetworkPolicy | Helm/GitOps one declared owner | duplicate manifests/Helm release managing same resource |
| App secrets | external secrets system/runtime reference | plaintext Helm values or Terraform state secret |
| Database migrations | owning application service CI/CD step | Helm hooks blindly replaying destructive migrations |

**EKS Pod Identity vs IRSA:** choose based on EKS/cluster add-on support and security requirements; prefer scoped per-service roles. Guard EKS control plane versions, nodes, capacity, budget and upgrade rollback strategies. Traefik in-cluster does not eliminate AWS external LB requirements for public traffic; avoid unnecessary extra hops when ALB/WAF suffice.

## Kubernetes hardening tests

Validate Pod `runAsNonRoot`, `allowPrivilegeEscalation:false`, `capabilities.drop:[ALL]`, `seccompProfile`, filesystem policies, resource requests/limits and probes (exceptions documented). Namespace-scoped RBAC; ServiceAccount token mount disabled when unneeded; default deny NetworkPolicy with explicit allowances, and test the CNI actually implements policy. Validate TLS certificates and trusted proxy chain; lock down Traefik dashboard. Never expose backend dashboards, databases or control ports to the public ingress.

## Terraform review gates

- Explicit `required_version` and pinned/controlled AWS provider; commit `.terraform.lock.hcl`; separate root/state per lifecycle.
- S3 backend hardened with encryption/KMS policy, bucket versioning, lockfile where supported, block-public, restricted access and restore procedure.
- `terraform plan -out=...` reviewed for all actions including replace/delete, implicit cascades, data loss, cost. No automatic `destroy`, `force-unlock`, state manipulation or live apply without approval.
- Check code with `terraform fmt`, `validate`, tflint, Trivy/Checkov, conftest/OPA if policy warranted; do not present scanner-only passing as secure.
- Budget guardrails: do not automatically create EKS/RDS/NAT/OME resources in GLITCH local phase; estimate ongoing and per-GB/request spend, tags and teardown plan for disposable labs.
