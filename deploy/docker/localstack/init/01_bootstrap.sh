#!/usr/bin/env bash
# Runs after LocalStack is ready (mounted at /etc/localstack/init/ready.d/).
# Creates local stubs for SQS / SNS / S3. Cognito pool creation is best-effort
# (Community LocalStack Cognito is limited — see README).
set -euo pipefail

echo "[glitch-localstack] bootstrapping SQS / SNS / S3 ..."

awslocal s3 mb s3://glitch-local-uploads || true
awslocal s3 mb s3://glitch-local-assets || true

awslocal sqs create-queue --queue-name glitch-outbox-relay || true
awslocal sqs create-queue --queue-name glitch-notifications || true

awslocal sns create-topic --name glitch-domain-events || true

# Best-effort Cognito User Pool stub (may no-op or partially succeed on Community).
if awslocal cognito-idp create-user-pool --pool-name glitch-local 2>/dev/null; then
  echo "[glitch-localstack] cognito-idp user pool created (emulator only)"
else
  echo "[glitch-localstack] cognito-idp create-user-pool skipped/unavailable — use offline JWT fixtures or approved real Cognito (GL-ADR-019)"
fi

echo "[glitch-localstack] bootstrap done"
