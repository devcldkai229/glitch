# GLITCH Terraform

Terraform owns **emulated AWS resources** in LocalStack for local development (GL-ADR-022). Real AWS roots (`live/dev|staging|prod`) are **not implemented** and must not be filled without cost approval (GL-ADR-006).

```text
infra/terraform/
├── modules/
│   ├── cognito/     # User Pool + App Client (prevent_destroy)
│   ├── messaging/   # SNS + SQS + DLQ + subscriptions
│   └── storage/     # S3 uploads/assets (prevent_destroy)
├── live/
│   ├── local/       # ONLY executable root today (LocalStack)
│   ├── dev/         # PLACEHOLDER — blocked
│   ├── staging/     # PLACEHOLDER — blocked
│   └── prod/        # PLACEHOLDER — blocked
└── scripts/
    ├── preflight.ps1
    └── preflight.sh
```

## Ownership

| Layer | Owns |
|---|---|
| Docker Compose | LocalStack container lifecycle |
| Terraform `live/local` | Cognito / SNS / SQS / S3 **inside** LocalStack |
| Helm / K8s | Not this tree |
| Commander Desktop | External client to `localhost:4566` (not a Compose service) |

Do not recreate the same resources in `deploy/docker/localstack/init/` scripts.

## Isolation guarantees (local)

1. `backend "local"` only — no S3/remote state.
2. Provider endpoints forced to `http://localhost:4566` (or `127.0.0.1`).
3. Dummy credentials `test` / `test`; `skip_credentials_validation`, `skip_metadata_api_check`, `skip_requesting_account_id`.
4. Preflight refuses real `AWS_PROFILE` / session tokens.
5. Cognito + S3: `lifecycle.prevent_destroy = true`.

**Residual risk:** A human can bypass preflight or edit HCL. Documented workflow is fail-closed; it is not absolute kernel enforcement.

## Static checks (CI-safe)

```powershell
cd infra/terraform/live/local
..\..\scripts\preflight.ps1   # needs LocalStack up
terraform fmt -check -recursive ../..
terraform init -input=false
terraform validate
```

Never run `terraform apply` / `destroy` / `import` / `state rm` in CI or agent automation without per-operation approval.

## Security review — billing failure paths

| Path | Mitigation | Residual |
|---|---|---|
| Real creds in env | Preflight rejects non-dummy keys / profiles | User unsets check |
| Provider falls back to AWS | Explicit `endpoints {}` + skip flags | Provider bugs |
| Remote state on AWS | Local backend only | Manual backend override |
| CI auto-apply | No apply job; CI validates only | Future PR adds apply |
| Accidental destroy of Cognito/S3 | `prevent_destroy` | User removes lifecycle |

## Cognito / S3 destroy protection

`terraform destroy` **fails** while `prevent_destroy` remains on Cognito and S3 resources. Messaging queues remain destroyable. To delete protected resources intentionally: remove the lifecycle block in a reviewed PR, then approve a targeted destroy — never casually.
