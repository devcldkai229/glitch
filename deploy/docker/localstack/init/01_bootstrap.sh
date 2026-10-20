#!/usr/bin/env bash
# Runs after LocalStack is ready (mounted at /etc/localstack/init/ready.d/).
#
# Terraform AWS ownership is infra/terraform/live/dev (real AWS, Cognito-first).
# This Compose LocalStack container is an optional emulator only — do NOT create
# the same resources here (avoids drift). Prefer AUTH_MODE=fixture for gateway-auth.
set -euo pipefail

echo "[glitch-localstack] init hook: no awslocal create-* (Terraform owns AWS via live/dev)"
echo "[glitch-localstack] Cognito on Community LocalStack is unsupported — use AUTH_MODE=fixture or real Cognito JWKS"
echo "[glitch-localstack] bootstrap done"
