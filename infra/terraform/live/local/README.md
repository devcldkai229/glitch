# Terraform root: `live/local` (LocalStack only)

Fail-closed LocalStack provisioning for Cognito, SNS/SQS, and S3. **Not real AWS.**

## Prerequisites

1. Docker Compose LocalStack healthy (`deploy/docker`).
2. Terraform `>= 1.9` on PATH.
3. No `AWS_PROFILE` / real AWS keys in the shell.

## Safe workflow

```powershell
cd deploy/docker
docker compose up -d localstack

cd ../../infra/terraform/live/local
..\..\scripts\preflight.ps1
terraform init
terraform plan -out=tfplan
# Human reviews the plan. Apply requires SEPARATE explicit approval.
# terraform apply tfplan   # DO NOT run until approved
```

Destroy is blocked for Cognito and S3 via `lifecycle.prevent_destroy = true`. Queues/topics can be destroyed; protected resources require intentionally removing the lifecycle block first.

## Endpoints

| Caller | LocalStack URL |
|---|---|
| Host (Terraform, Commander Desktop, browser) | `http://localhost:4566` |
| Containers on Compose network `glitch` | `http://localstack:4566` |

Presigned S3 URLs must use the hostname the **consumer** can resolve (host vs container).

## Cognito note (GL-ADR-019)

Community LocalStack Cognito is incomplete. Keep `AUTH_MODE=fixture` for Traefik ForwardAuth. This stack provisions pool/client for SDK smoke tests only — not Cognito E2E proof.

## Outputs (after approved apply)

See `outputs.tf`: pool/client IDs, JWKS URL (host), SNS ARN, SQS URLs, S3 bucket names.
