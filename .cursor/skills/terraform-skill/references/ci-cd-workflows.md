# CI/CD Workflows for Terraform

> **Part of:** [terraform-skill](../SKILL.md)
> **Purpose:** CI/CD integration patterns for Terraform/OpenTofu

This document provides detailed CI/CD workflow templates and optimization strategies for infrastructure-as-code pipelines.

> **GLITCH PROJECT SAFETY OVERRIDE:** Examples below are generic reference material and NOT production-ready copy-paste configurations. For GLITCH, `main` push does **not** authorize `terraform apply`. PR default must be credential-free/offline, cloud plans must have read-only OIDC approval, and any real apply requires a separate, explicitly authorized environment/cost/plan gate. **Do not enable any AWS-mutating job by default.** See [GLITCH IaC Delivery](glitch-iac-delivery-and-tests.md), [AWS Cost Approval](glitch-aws-cost-approval.md).

---

## Table of Contents

1. [GitHub Actions Workflow](#github-actions-workflow)
2. [GitLab CI Template](#gitlab-ci-template)
3. [Cost Optimization](#cost-optimization)
4. [Automated Cleanup](#automated-cleanup)
5. [Best Practices](#best-practices)

---

## GitHub Actions Workflow

### Complete Example — GLITCH safe, non-deploying PR skeleton

This example intentionally **does not** run Terraform `plan` against AWS, integration tests that create resources, `apply`, or `destroy`. A separate approved workflow is required for cloud plans and deployments. See [GLITCH IaC Delivery](glitch-iac-delivery-and-tests.md).

```yaml
# .github/workflows/ci-terraform.yml (illustrative; pin versions for your repo)
name: Terraform Static Checks
on:
  pull_request:
    paths: ['infra/terraform/**', '.github/workflows/ci-terraform.yml']
  workflow_dispatch:
permissions:
  contents: read
jobs:
  validate:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: hashicorp/setup-terraform@v3
      - name: Format
        run: terraform fmt -check -recursive infra/terraform
      - name: Validate reusable modules, offline backend
        shell: bash
        run: |
          set -euo pipefail
          for dir in infra/terraform/modules/*/; do
            [ -f "${dir}/main.tf" ] || continue
            terraform -chdir="${dir}" init -backend=false -input=false
            terraform -chdir="${dir}" validate -no-color
          done
# Add TFLint, Trivy/Checkov and mocked tests after pinning exact versions.
# No AWS credentials / plan / apply / destroy on pull requests.
```

### With Cost Estimation (Infracost)

```yaml
  cost-estimate:
    needs: plan
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Setup Infracost
        uses: infracost/actions/setup@v2
        with:
          api-key: ${{ secrets.INFRACOST_API_KEY }}

      - name: Generate Cost Estimate
        run: |
          infracost breakdown --path . \
            --format json \
            --out-file /tmp/infracost.json

      - name: Post Cost Comment
        uses: infracost/actions/comment@v1
        with:
          path: /tmp/infracost.json
          behavior: update
```

---

## GitLab CI Template

**GLITCH uses GitHub Actions.** This generic GitLab reference is intentionally limited to offline validation; real tests and deploy stages require the same cost/approval gates and isolated plan/apply trust roles as GitHub.

```yaml
# .gitlab-ci.yml — safe illustration only
stages: [validate]
validate:
  stage: validate
  image: hashicorp/terraform:1.11.4  # example version; re-verify and pin supported runtime
  script:
    - terraform fmt -check -recursive infra/terraform
    # Initialize/validate each root/module with -backend=false before production use.
# Deliberately no terraform apply/destroy, remote plan, or paid tests.
```

---

## Cost Optimization

### Strategy

1. **Use mocking for PR validation** (free)
2. **Run integration tests only on main branch** (controlled cost)
3. **Implement auto-cleanup** (prevent orphaned resources)
4. **Tag all test resources** (track spending)

### Example: Conditional Test Execution

```yaml
# GitHub Actions
test:
  runs-on: ubuntu-latest
  steps:
    - name: Run Unit Tests (Mocked)
      run: terraform test

    - name: Run Integration Tests
      if: github.ref == 'refs/heads/main'
      run: |
        cd tests
        go test -v -timeout 30m
```

### Cost-Aware Test Tags

```go
// In Terratest
terraformOptions := &terraform.Options{
    TerraformDir: "../examples/complete",
    Vars: map[string]interface{}{
        "tags": map[string]string{
            "Environment": "test",
            "CreatedAt":   time.Now().Format(time.RFC3339),
            "CreatedBy":   "CI",
            "JobID":       os.Getenv("GITHUB_RUN_ID"),
        },
    },
}
```

---

## Automated Cleanup

### Cleanup Script (Bash)

```bash
#!/bin/bash
# cleanup-test-resources.sh
# Resources are tagged with CreatedAt = ISO8601 timestamp (RFC3339).
# AWS resourcegroupstaggingapi tag filters only support equality, so we
# fetch by Environment=test and filter by timestamp client-side with jq.

set -euo pipefail

CUTOFF=$(date -u -d '2 hours ago' +%s)

aws resourcegroupstaggingapi get-resources \
  --tag-filters Key=Environment,Values=test \
  --query 'ResourceTagMappingList[]' \
  --output json | \
  jq -r --argjson cutoff "$CUTOFF" '
    .[]
    | select(
        any(.Tags[]; .Key == "CreatedAt" and (.Value | fromdateiso8601) < $cutoff)
      )
    | .ResourceARN
  ' | while read -r arn; do
    instance_id=$(echo "$arn" | grep -oP 'instance/\K[^/]+' || true)
    if [ -n "$instance_id" ]; then
      echo "Terminating instance: $instance_id"
      aws ec2 terminate-instances --instance-ids "$instance_id"
    fi
  done
```

### Scheduled Cleanup (GitHub Actions)

```yaml
# .github/workflows/cleanup.yml
name: Cleanup Test Resources

on:
  schedule:
    - cron: '0 */2 * * *'  # Every 2 hours
  workflow_dispatch:        # Manual trigger

permissions:
  id-token: write   # required for OIDC role assumption
  contents: read

jobs:
  cleanup:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Configure AWS Credentials
        uses: aws-actions/configure-aws-credentials@v4
        with:
          role-to-assume: ${{ secrets.AWS_CLEANUP_ROLE_ARN }}
          aws-region: us-east-1

      - name: Run Cleanup Script
        run: ./scripts/cleanup-test-resources.sh
```

---

## Best Practices

### 1. Separate Environments

```yaml
# Different workflows for different environments
.github/workflows/
  terraform-dev.yml
  terraform-staging.yml
  terraform-prod.yml
```

Or use reusable workflows:

```yaml
# .github/workflows/terraform-deploy.yml (reusable)
on:
  workflow_call:
    inputs:
      environment:
        required: true
        type: string

jobs:
  deploy:
    environment: ${{ inputs.environment }}
    # ... deployment steps
```

### 2. Require Approvals for Production

```yaml
# GitHub Actions — configure required reviewers on the `production`
# environment in repo Settings -> Environments -> Protection rules.
apply:
  environment:
    name: production
```

### 3. Use Remote State

```hcl
# backend.tf
terraform {
  backend "s3" {
    bucket       = "my-terraform-state"
    key          = "prod/terraform.tfstate"
    region       = "us-east-1"
    use_lockfile = true # 1.10+, native S3 locking (replaces DynamoDB)
    encrypt      = true
  }
}
```

### 4. Implement State Locking

```yaml
# In CI, use -lock-timeout to handle concurrent runs
- name: Terraform Apply
  run: terraform apply -lock-timeout=10m tfplan
```

### 5. Cache Terraform Plugins

```yaml
# GitHub Actions — set TF_PLUGIN_CACHE_DIR so `terraform init` actually
# writes into the cached path, then restore the cache between runs.
jobs:
  plan:
    runs-on: ubuntu-latest
    env:
      TF_PLUGIN_CACHE_DIR: ${{ runner.temp }}/terraform-plugin-cache
    steps:
      - uses: actions/checkout@v4
      - uses: hashicorp/setup-terraform@v3

      - name: Create plugin cache dir
        run: mkdir -p "$TF_PLUGIN_CACHE_DIR"

      - name: Cache Terraform Plugins
        uses: actions/cache@v4
        with:
          path: ${{ runner.temp }}/terraform-plugin-cache
          key: ${{ runner.os }}-terraform-${{ hashFiles('**/.terraform.lock.hcl') }}

      - name: Terraform Init
        run: terraform init
```

### 6. Security Scanning in CI

```yaml
security-scan:
  runs-on: ubuntu-latest
  steps:
    - uses: actions/checkout@v4

    - name: Run Trivy
      uses: aquasecurity/trivy-action@0.29.0
      with:
        scan-type: 'config'
        scan-ref: '.'

    - name: Run Checkov
      uses: bridgecrewio/checkov-action@v12.2.0
      with:
        directory: .
        framework: terraform
```

### OIDC Trust Policy Correctness

| Platform | Expected `aud` | Where to pin `sub` |
|----------|----------------|---------------------|
| GitHub Actions → AWS | `sts.amazonaws.com` | `repo:<org>/<repo>:ref:refs/heads/<branch>` |
| GitHub Actions → Azure AD | `api://AzureADTokenExchange` | `repo:<org>/<repo>:environment:<env>` |
| GitHub Actions → GCP | value passed via `audience` parameter | repo + ref or environment |
| GitLab CI → AWS | matches `$CI_SERVER_URL` | project path + ref |

Use keyless OIDC for all three clouds (AWS OIDC / Azure federated credentials / GCP Workload Identity Federation). Static keys only if OIDC is unavailable (non-OIDC CI / self-hosted runners) - prefer keyless.

**Rules:**
- ✅ pin `aud` to the exact value from the table
- ✅ pin `sub` to a specific repo + branch or environment — no wildcards across org/repo
- ❌ `sub` wildcards like `repo:*:*` or `repo:<org>/*:ref:*` let any repo assume the role
- ❌ mismatched `aud` → token rejected with opaque error; fix `aud` per table, do not relax `sub`

✅ DO — AWS IAM trust-policy `Condition` block (the only non-boilerplate fragment):

```json
"Condition": {
  "StringEquals": {
    "token.actions.githubusercontent.com:aud": "sts.amazonaws.com"
  },
  "StringLike": {
    "token.actions.githubusercontent.com:sub": "repo:my-org/my-repo:ref:refs/heads/main"
  }
}
```

### Drift Detection — Alert, Do Not Auto-Apply

Scheduled drift detection alerts; it never auto-applies.

✅ DO — scheduled plan with alert on drift (exit code 2):

```yaml
# .github/workflows/drift-detection.yml
on:
  schedule:
    - cron: '0 */6 * * *'

jobs:
  detect:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: hashicorp/setup-terraform@v3
      - run: terraform init
      - name: Plan (detect drift)
        id: plan
        run: terraform plan -detailed-exitcode -out=plan.bin
        continue-on-error: true
      - name: Alert on drift
        if: steps.plan.outcome == 'failure' && steps.plan.outputs.exitcode == '2'
        run: |
          echo "Drift detected. Requires human review before apply."
          # send to Slack / PagerDuty / issue tracker
```

`plan -detailed-exitcode` exit codes: `0` = no drift, `1` = plan failed, `2` = drift detected.

❌ DON'T — scheduled auto-apply that silently reconciles drift:

```yaml
jobs:
  reconcile:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: terraform apply -auto-approve
```

---

## Atlantis Integration

[Atlantis](https://www.runatlantis.io/) provides Terraform automation via pull request comments.

### atlantis.yaml

```yaml
version: 3
projects:
  - name: production
    dir: environments/prod
    workspace: default
    terraform_version: 1.12.0
    workflow: custom

workflows:
  custom:
    plan:
      steps:
        - init
        - plan:
            extra_args: ["-lock=false"]
    apply:
      steps:
        - apply
```

### Benefits

- Plan results as PR comments
- Apply via PR comments
- Locking prevents concurrent changes
- Integrates with VCS (GitHub, GitLab, Bitbucket)

---

## Troubleshooting

### Issue: Tests fail in CI but pass locally

**Cause:** Different Terraform/provider versions

**Solution:**

```hcl
# versions.tf - Pin versions
terraform {
  required_version = ">= 1.6.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
}
```

### Issue: Parallel tests conflict

**Cause:** Resource naming collisions

**Solution:**

```go
// Use unique identifiers
uniqueId := random.UniqueId()
bucketName := fmt.Sprintf("test-bucket-%s-%s",
    os.Getenv("GITHUB_RUN_ID"),
    uniqueId)
```

---

## LLM Mistake Checklist — CI/CD

Common model mistakes to correct before returning pipeline recommendations:

- generates a pipeline with no lockfile strategy (`.terraform.lock.hcl` uncommitted or unreviewed)
- re-runs `terraform plan` inside the apply job instead of consuming the reviewed plan artifact from the plan stage
- omits environment protection / approval gates on production apply
- uses unpinned provider versions, causing drift between local and CI runs
- skips the policy/security stage despite the pipeline claiming compliance
- grants CI long-lived static cloud credentials instead of OIDC / workload-identity federation
- writes OIDC trust policies with wildcard `sub` claims (`repo:*:*`, `repo:<org>/*:ref:*`) — any repo or branch can assume the role
- mismatches the `aud` claim between CI platform and cloud provider, then relaxes `sub` to "fix" the resulting error
- implements scheduled "drift detection" as `terraform apply -auto-approve` on cron — silently reverts out-of-band changes; use `plan -detailed-exitcode` + alert
- fails to restrict artifact access when `terraform show -json` results may contain sensitive plan output
- merges provider/runtime upgrades with functional changes in the same PR

---

**Back to:** [Main Skill File](../SKILL.md)
