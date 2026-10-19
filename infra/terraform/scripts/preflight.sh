#!/usr/bin/env bash
# Fail-closed safety checks before Terraform against live/local.
# Bypass removes protection. Does NOT authorize apply/destroy.
set -euo pipefail

EXPECTED_ENDPOINT="${1:-http://localhost:4566}"
FAIL=0

fail() { echo "[PREFLIGHT FAIL] $*" >&2; FAIL=1; }
ok() { echo "[PREFLIGHT OK] $*"; }

echo "=== GLITCH Terraform LocalStack preflight ==="

cwd="$(pwd)"
leaf="$(basename "$cwd")"
parent="$(basename "$(dirname "$cwd")")"
if [[ "$leaf" != "local" || "$parent" != "live" ]]; then
  fail "Current directory must be infra/terraform/live/local (got: $cwd)"
else
  ok "Working directory is live/local"
fi

for f in backend.tf provider.tf main.tf versions.tf; do
  [[ -f "$f" ]] || fail "Missing required file: $f"
done

if [[ -f backend.tf ]]; then
  grep -Eq 'backend[[:space:]]+"local"' backend.tf || fail 'backend.tf must declare backend "local"'
  if grep -Eq 'backend[[:space:]]+"(s3|remote|http|gcs|azurerm|cos)"' backend.tf; then
    fail "Remote/cloud backend detected — forbidden for live/local"
  else
    ok "Backend is local"
  fi
fi

if [[ -f provider.tf ]]; then
  for svc in sns sqs s3 cognitoidp sts iam; do
    grep -q "$svc" provider.tf || fail "provider.tf missing endpoints entry for $svc"
  done
  grep -Eq 'skip_credentials_validation[[:space:]]*=[[:space:]]*true' provider.tf || fail "missing skip_credentials_validation"
  grep -Eq 'skip_metadata_api_check[[:space:]]*=[[:space:]]*true' provider.tf || fail "missing skip_metadata_api_check"
  grep -Eq 'skip_requesting_account_id[[:space:]]*=[[:space:]]*true' provider.tf || fail "missing skip_requesting_account_id"
  grep -Eq 'access_key[[:space:]]*=[[:space:]]*"test"' provider.tf || fail 'access_key must be "test"'
  ok "Provider isolation flags and endpoints present"
fi

if [[ -n "${AWS_PROFILE:-}" ]]; then
  fail "AWS_PROFILE is set ($AWS_PROFILE). Unset it."
fi
if [[ -n "${AWS_SESSION_TOKEN:-}" ]]; then
  fail "AWS_SESSION_TOKEN is set — refuse real session credentials."
fi
if [[ -n "${AWS_ACCESS_KEY_ID:-}" && "$AWS_ACCESS_KEY_ID" != "test" && "$AWS_ACCESS_KEY_ID" != "localstack" ]]; then
  fail "AWS_ACCESS_KEY_ID looks non-dummy."
fi
ok "No real AWS credentials/profile detected (or dummy only)"

if ! curl -fsS --max-time 5 "${EXPECTED_ENDPOINT}/_localstack/health" >/dev/null; then
  fail "LocalStack not reachable at ${EXPECTED_ENDPOINT}"
else
  ok "LocalStack health endpoint reachable"
fi

if [[ "$FAIL" -ne 0 ]]; then
  echo "Preflight FAILED. Do not run terraform plan/apply/destroy." >&2
  exit 1
fi

echo
echo "Preflight PASSED. Next: terraform init && terraform plan"
echo "Apply/destroy require SEPARATE explicit human approval."
exit 0
