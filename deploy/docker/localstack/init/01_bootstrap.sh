#!/usr/bin/env bash
# Runs after LocalStack is ready (mounted at /etc/localstack/init/ready.d/).
#
# Resource ownership:
# - infra/terraform/live/dev: real AWS Cognito only by default.
# - infra/terraform/live/local: LocalStack SNS/SQS/S3.
#
# This hook intentionally does not create resources. Terraform owns their
# definitions and state, so container restarts cannot create unmanaged drift.
set -euo pipefail

echo "[glitch-localstack] init hook: resources are managed by infra/terraform/live/local"
echo "[glitch-localstack] Cognito is disabled locally — use the real Cognito JWKS"
echo "[glitch-localstack] bootstrap done"
