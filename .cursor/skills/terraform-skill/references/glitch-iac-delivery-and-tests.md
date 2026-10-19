# GLITCH — Safe Terraform Delivery, CI and Tests

## Golden rule

PR merging is not authorization to mutate AWS. Default pipelines produce code/test/security evidence, NOT AWS resources. Test plans and credentials have their own trust boundary. A reviewed plan must be tied to commit, provider lockfile, backend key, environment and actual account; stale/re-planned changes require re-review.

## Pipeline by stage

| Stage | Trigger | Allowed without AWS approval | Gate |
|---|---|---|---|
| Author/lint | local, PR | HCL modules, `fmt`, `tflint`, `trivy config`, `checkov` (when installed) | Code review, blocked P0/P1 findings |
| Offline validate | PR | `terraform init -backend=false -input=false`, `terraform validate` | Use pinned providers from lockfiles, no cloud credentials |
| Native mocked tests | PR | `terraform test` ONLY after checking `*.tftest.hcl` contains no real-cloud `apply` behavior | Read individual test definitions first; plan-only mocks |
| Remote plan | requested & authorized read scope | AWS read-only OIDC role with least privilege | Actual account/region/state verified; secrets in plan protected |
| Cloud integration / Terratest | explicit approved sandbox | Real creates only after approved resource/cost/TTL scope | Cleanup proof, budget, tagged owner, no uncontrolled loop |
| Apply | explicit separate authorized operation | Not enabled by default | Approved cost packet, reviewed immutable plan, protected environment, no automatic main push apply |
| Drift check | scheduled only if read-only approved | Plan/report; never auto-remediate | Alert human; discuss state and intended config drift |
| Destroy/recovery | explicit dedicated consent | No default automation | Full destroy list/backups/restoration, approval |

### Starter GitHub Actions — VALIDATION ONLY

```yaml
# Example: .github/workflows/ci-terraform.yml
name: CI Terraform (no AWS apply)
on:
  pull_request:
    paths:
      - 'infra/terraform/**'
      - '.github/workflows/ci-terraform.yml'
  workflow_dispatch:
permissions:
  contents: read
jobs:
  static-validate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: hashicorp/setup-terraform@v3
        with:
          terraform_version: '1.11.4' # example; update to a security-supported pinned version after review
      - name: Terraform format
        run: terraform fmt -check -recursive infra/terraform
      - name: Validate reusable modules without backend
        shell: bash
        run: |
          set -euo pipefail
          for dir in infra/terraform/modules/*/; do
            [ -f "${dir}/main.tf" ] || continue
            terraform -chdir="${dir}" init -backend=false -input=false -lockfile=readonly
            terraform -chdir="${dir}" validate -no-color
          done
      # Add tflint/trivy/checkov with scoped pinned versions + reviewed rulesets.
      # Never add default terraform apply/destroy or untrusted PR AWS OIDC.
```

**Example, NOT copy-paste to prod unchanged:** pin GitHub Action SHA digests for privileged workflow, verify Terraform runtime and provider lockfiles in YOUR repo. `-lockfile=readonly` assumes each module has its `.terraform.lock.hcl`; generate and commit it first or intentionally adjust initialization for modules without locks. Check version used is still supported. This workflow is deliberately credential-free and cannot prove real AWS plan success.

## Application vs infrastructure pipelines

- `infra/terraform/**` PR → static Terraform checks, optional read-only plan after authorization; never auto-provision.
- `platform/kubernetes/charts/**` → helm lint/template, kubeconform/policy scans; no Terraform apply.
- `services/messaging/**` → Go tests, image build, DB migration review; managed by Helm release/GitOps; does not mutate VPC/EKS.
- `platform/kubernetes/gateway/**` → HTTPRoute/Gateway route & Traefik compatibility validation; do not create a second route owner.
- `.github/workflows/**` or authorization security changes → elevated security review; do not merge pipelines that make plan state or untrusted code accessible to privileged AWS roles.

## Sensitive plan artifact protocol (only AFTER approved AWS read-plan)

1. On a trusted ref and restricted runner, verify correct account (`sts get-caller-identity`) and region; enforce protected environment if appropriate.
2. `init` against exact backend key with locking, ensure lockfile/provider versions and module code commit pinned.
3. `plan -out=...` and policy scans in isolated workspace. Binary/JSON plans may include unmasked sensitive values; never post raw artifact to PR or public logs.
4. Generate **redacted summary** for review with resource address, action, replace/destroy flags and cost assumptions. Human verifies estimate and desired changes.
5. If apply authorized later, use same verified plan only within controlled artifact lifecycle; check commit/backend/state freshness, protected environment and restricted OIDC apply role; verify state drift/concurrency. If anything changed, re-plan and reapprove.
6. Post-apply (only if approved): smoke check, AWS bill review, alarms, retained change record, cleanup and rollback rehearsal.

## Avoid misleading 'green checks'

- `terraform validate` is schema/static consistency validation, not proof of IAM permission, AWS quota, EKS add-on readiness, resource availability or cost.
- `terraform plan` is not a guarantee runtime `apply` succeeds; providers often return computed values only after create. Plan can evaluate untrusted `external` data source/provisioners in config; inspect code first.
- Native `terraform test` may apply to real providers even in test environments. Mocking behavior must be verified; `terraform test` is NOT automatically offline.
- Test important changes with realistic negative scenarios, but **do not create billable resources** solely for testing unless separate budget/scope approval exists.
