#!/usr/bin/env bash
# Runs after LocalStack is ready (mounted at /etc/localstack/init/ready.d/).
#
# Ownership (GL-ADR-022): Terraform under infra/terraform/live/local owns
# Cognito / SNS / SQS / S3 resources. This script must NOT create the same
# resources (avoids drift and double-create races).
#
# Keep this hook as a no-op readiness marker so Compose health + init still work.
set -euo pipefail

echo "[glitch-localstack] init hook: resource provisioning deferred to Terraform (live/local)"
echo "[glitch-localstack] host flow: cd infra/terraform/live/local && ../../scripts/preflight.ps1 && terraform plan"
echo "[glitch-localstack] Cognito on Community LocalStack is partial — prefer AUTH_MODE=fixture for gateway-auth (GL-ADR-019)"
echo "[glitch-localstack] bootstrap done (no awslocal create-*)"
