---
paths:
  - "infra/**"
  - "deploy/**"
  - ".github/**"
  - "tools/**"
---

# Infrastructure, local platform and CI

Policy: `.cursor/rules/glitch-aws-change-control.mdc` (GL-ADR-006). Terraform detail: `/terraform-plan-review` and `.cursor/skills/terraform-skill/`.

## Environments: know which one you are touching

| Root / file | Target | Notes |
|---|---|---|
| `infra/terraform/live/dev` | **Real AWS account** (`allowed_account_ids`, named profile) | Cognito retired (GL-ADR-065, pool deleted 2026-12-05); every remaining module is gated off by default. State is outside the repo under `%USERPROFILE%\.glitch\tfstate\dev\`. Always go through `scripts/tf-dev.ps1` |
| `infra/terraform/live/local` | LocalStack `localhost:4566` | SNS/SQS/S3 only; no Cognito. Disposable state in the root (gitignored) |
| `infra/terraform/modules/*` | Shared by both roots | A module change affects real AWS on the next `live/dev` apply. Review it as a live change |
| `deploy/docker` | Local Compose | Volumes `postgres_data`, `redis_data`, `localstack_data` hold persistent dev data |
| `deploy/gateway` | Traefik file provider | Owns every route; do not add Docker-label routes |

A LocalStack endpoint does not make a command safe: a missing endpoint override, the wrong profile or the wrong root reaches real AWS.

## Agents may

- Read `.tf`, Compose and Traefik files; `terraform fmt -check -recursive`; `terraform init -backend=false`; `terraform validate`.
- Edit HCL, Compose, Traefik or CI files when the task asks for it, then run the static checks.
- Explain the plan/apply commands for the human to run.

## Agents never (hooks enforce most of this)

`terraform apply|destroy|import|state *|refresh|force-unlock|taint`, `-auto-approve`, `-replace`/`-target` on `live/dev`, `tf-dev.ps1 apply`, any AWS CLI call outside get/list/describe (LocalStack included), `kubectl`/`helm` mutations, `docker compose down -v`, `docker volume rm/prune`, deleting `*.tfstate`, reading `terraform.tfvars`/state/`.env`. A `terraform plan` on `live/dev` calls AWS with real credentials: ask first, and read `backend.tf`/`provider.tf` before proposing it.

Any change that can create cost, modify real AWS, or destroy persistent data needs the user's approval for that specific operation (account, region, root, resources, estimated cost). Approval of a code change is not approval to apply it.

## Invariants to preserve

- `live/dev/provider.tf`: no `endpoints`, `localhost`, `4566`, `skip_*`, `access_key`. Neither root has a Cognito module or `cognito-idp`. CI greps for these; keep those checks passing.
- `live/dev` messaging/storage flags stay `false` unless the user approves enabling them.
- Never commit `terraform.tfvars`, state, plans, `.terraform/`. Update `terraform.tfvars.example` with placeholders instead.
- CI (`.github/workflows/ci.yml`) never gets AWS credentials, `plan`, `apply`, `helm` or deploy steps. Actions stay pinned by commit SHA.
- `tools/*.ps1` are Windows PowerShell 5.1 scripts; `tools/*.mjs` must stay portable (CI runs them on Linux).
- A new Go service must be added to `tools/ci-affected.mjs` or CI silently skips it.
