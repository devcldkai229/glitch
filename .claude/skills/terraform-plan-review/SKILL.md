---
name: terraform-plan-review
description: Read-only review of GLITCH Terraform (infra/terraform/live/dev real AWS, live/local LocalStack, modules messaging/storage/object-storage) — fmt, offline validate, environment-isolation checks, resource/cost/security review of HCL or of a plan the user ran. Never applies, imports, refreshes or touches state. Use for any change under infra/terraform or questions about what a Terraform change would do.
---

# Terraform plan review (read-only)

Policy: `.claude/rules/infrastructure.md` and `.cursor/rules/glitch-aws-change-control.mdc`. Deep reference: `.cursor/skills/terraform-skill/SKILL.md` plus its `references/glitch-*.md` (cost approval, security, delivery).

**This skill never runs** `apply`, `destroy`, `import`, `refresh`, `state *`, `force-unlock`, `taint`, `tf-dev.ps1 apply`, or AWS CLI mutations. The guard hook blocks them; do not look for a way around it.

## 1. Identify the root and its blast radius

- `live/dev` = real AWS account (named profile + `allowed_account_ids`, local backend outside the repo, every module gated off by default; Cognito retired by GL-ADR-065).
- `live/local` = LocalStack only.
- `modules/*` = shared; a module diff reaches real AWS on the next `live/dev` apply.

Read `backend.tf`, `provider.tf`, `versions.tf`, `variables.tf` and `terraform.tfvars.example` of the root. **Do not read** `terraform.tfvars`, `*.tfstate*` or `.terraform/` (permission-denied by design).

## 2. Static checks (safe, offline)

```bash
cd infra/terraform && terraform fmt -check -recursive
cd infra/terraform/live/local && terraform init -backend=false -input=false && terraform validate
cd infra/terraform/live/dev   && terraform init -backend=false -input=false && terraform validate
```

`init -backend=false` downloads providers into `.terraform/` (network, no AWS calls). The CI version is Terraform 1.9.8; note it if the local version differs.

Re-run the CI isolation assertions by reading the files: `live/dev/provider.tf` has no `endpoints`, `localhost`, `4566`, `skip_`, `access_key` and has `allowed_account_ids`; `live/local` has no `module "cognito"` and no `cognito-idp`; `enable_messaging`/`enable_storage` still default to `false` in `live/dev`.

## 3. Review the change

| Area | Questions |
|---|---|
| Replacement churn | Does any change force replacement (renamed resource without `moved {}`, changed immutable attribute such as an S3 bucket name)? Replacing a bucket loses its objects. A new identity provider resource (Cognito or any paid IdP) is a P0 finding: GL-ADR-065 retired it |
| Protection | `prevent_destroy`, `deletion_protection = "ACTIVE"` still present? |
| Secrets | Sensitive variables marked `sensitive = true`; no secret defaults; Google client secret only via tfvars (and therefore in state) |
| Security | Least-privilege IAM, S3 public access blocked + encryption, SQS/SNS policies scoped, callback/logout URLs exact |
| Cost | New billable resources? SNS/SQS requests, S3 storage/egress, CloudFront. Give a rough monthly estimate or say it is unknown |
| Isolation | Nothing in `live/local` points at real AWS; nothing in `live/dev` points at LocalStack |
| Gating | Feature flags respected; no CI step added that plans/applies |

## 4. If a plan is needed

A plan against `live/dev` calls AWS with the user's credentials. Do not run it; give the user:

```powershell
cd infra/terraform/live/dev
..\..\scripts\tf-dev.ps1 -Profile <profile> -ExpectedAccountId <12-digit-id> plan -out tfplan
terraform show -no-color tfplan > plan.txt   # share plan.txt, not the binary plan
```

When they share the plan text, review each `create` / `update` / `replace` / `destroy` line against §3. Any `destroy` or `-/+` on a bucket that holds data, or any `create` of an identity provider, is a P0 finding.

## 5. Output

```
Root: live/dev | live/local | module <name>
Static checks: fmt …, validate … (or why not run)
Resource changes: + n  ~ n  -/+ n  - n   (from plan, or "no plan reviewed")
Findings: P0..P3 | file:line | risk | fix
Cost: … (estimate / unknown)
Status: PLAN_ONLY — apply requires explicit user approval for account, region, root and resources
```
