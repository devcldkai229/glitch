#Requires -Version 5.1
<#
.SYNOPSIS
  Fail-closed safety checks before any Terraform command against live/local.

.DESCRIPTION
  Validates that the working directory is infra/terraform/live/local, backend is local,
  provider endpoints target LocalStack, no real AWS profile/credentials are active,
  and LocalStack health responds. Exit 0 on success, nonzero on failure.

  This script is advisory enforcement: bypassing it or editing HCL can remove protection.
  It does NOT authorize terraform apply/destroy.

.EXAMPLE
  cd infra/terraform/live/local
  ..\..\scripts\preflight.ps1
  terraform plan
#>
[CmdletBinding()]
param(
  [string]$ExpectedEndpoint = "http://localhost:4566"
)

$ErrorActionPreference = "Stop"
$script:fail = $false

function Fail {
  param([string]$Message)
  Write-Host "[PREFLIGHT FAIL] $Message" -ForegroundColor Red
  $script:fail = $true
}

function Ok {
  param([string]$Message)
  Write-Host "[PREFLIGHT OK] $Message" -ForegroundColor Green
}

Write-Host "=== GLITCH Terraform LocalStack preflight ===" -ForegroundColor Cyan

# 1) Must run from live/local
$cwd = (Get-Location).Path
$leaf = Split-Path -Leaf $cwd
$parent = Split-Path -Leaf (Split-Path -Parent $cwd)
if ($leaf -ne "local" -or $parent -ne "live") {
  Fail "Current directory must be infra/terraform/live/local (got: $cwd)"
} else {
  Ok "Working directory is live/local"
}

# 2) Required files exist
$required = @("backend.tf", "provider.tf", "main.tf", "versions.tf")
foreach ($f in $required) {
  if (-not (Test-Path (Join-Path $cwd $f))) {
    Fail "Missing required file: $f"
  }
}
if (-not $script:fail) {
  Ok "Required Terraform files present"
}

# 3) Backend must be local
$backendPath = Join-Path $cwd "backend.tf"
if (Test-Path $backendPath) {
  $backend = Get-Content $backendPath -Raw
  if ($backend -notmatch 'backend\s+"local"') {
    Fail 'backend.tf must declare backend "local"'
  }
  if ($backend -match 'backend\s+"(s3|remote|http|gcs|azurerm|cos)"') {
    Fail "Remote/cloud backend detected in backend.tf - forbidden for live/local"
  } elseif (-not $script:fail) {
    Ok "Backend is local"
  }
}

# 4) Provider endpoints must point at LocalStack
$providerPath = Join-Path $cwd "provider.tf"
if (Test-Path $providerPath) {
  $provider = Get-Content $providerPath -Raw
  foreach ($svc in @("sns", "sqs", "s3", "cognitoidp", "sts", "iam")) {
    if ($provider -notmatch [regex]::Escape($svc)) {
      Fail "provider.tf missing endpoints entry for $svc"
    }
  }
  if ($provider -notmatch 'skip_credentials_validation\s*=\s*true') {
    Fail "provider.tf must set skip_credentials_validation = true"
  }
  if ($provider -notmatch 'skip_metadata_api_check\s*=\s*true') {
    Fail "provider.tf must set skip_metadata_api_check = true"
  }
  if ($provider -notmatch 'skip_requesting_account_id\s*=\s*true') {
    Fail "provider.tf must set skip_requesting_account_id = true"
  }
  if ($provider -notmatch 'access_key\s*=\s*"test"') {
    Fail 'provider.tf must use access_key = "test"'
  }
  if (-not $script:fail) {
    Ok "Provider isolation flags and endpoints present"
  }
}

# 5) Environment must be local
$varsPath = Join-Path $cwd "variables.tf"
if (Test-Path $varsPath) {
  $vars = Get-Content $varsPath -Raw
  if ($vars -notmatch 'default\s*=\s*"local"') {
    Fail 'variables.tf must default environment to "local"'
  } else {
    Ok 'Environment marked local'
  }
}

# 6) No real AWS profile / suspicious credentials
if ($env:AWS_PROFILE -and $env:AWS_PROFILE.Trim() -ne "") {
  Fail "AWS_PROFILE is set ($($env:AWS_PROFILE)). Unset it before LocalStack Terraform."
}
if ($env:AWS_DEFAULT_PROFILE -and $env:AWS_DEFAULT_PROFILE.Trim() -ne "") {
  Fail "AWS_DEFAULT_PROFILE is set. Unset it before LocalStack Terraform."
}
$allowedKeys = @("test", "localstack", "000000000000")
if ($env:AWS_ACCESS_KEY_ID -and ($allowedKeys -notcontains $env:AWS_ACCESS_KEY_ID)) {
  Fail "AWS_ACCESS_KEY_ID looks non-dummy ($($env:AWS_ACCESS_KEY_ID)). Use test/test only."
}
$allowedSecrets = @("test", "localstack")
if ($env:AWS_SECRET_ACCESS_KEY -and ($allowedSecrets -notcontains $env:AWS_SECRET_ACCESS_KEY)) {
  Fail "AWS_SECRET_ACCESS_KEY looks non-dummy. Use test/test only."
}
if ($env:AWS_SESSION_TOKEN -and $env:AWS_SESSION_TOKEN.Trim() -ne "") {
  Fail "AWS_SESSION_TOKEN is set - refuse real session credentials."
}
if (-not $script:fail) {
  Ok "No real AWS credentials/profile detected in environment"
}

# 7) LocalStack reachable + health identifies emulator
$candidates = @($ExpectedEndpoint)
if ($ExpectedEndpoint -match 'localhost') {
  $candidates += ($ExpectedEndpoint -replace 'localhost', '127.0.0.1')
}
$healthOk = $false
$lastErr = $null
foreach ($base in $candidates) {
  $healthUrl = "$base/_localstack/health"
  try {
    $resp = Invoke-WebRequest -Uri $healthUrl -UseBasicParsing -TimeoutSec 10
    if ($resp.StatusCode -eq 200) {
      $body = [string]$resp.Content
      if ($body -match '\{' -or $body -match 'services') {
        Ok "LocalStack health endpoint reachable at $healthUrl"
        $healthOk = $true
        break
      }
      $lastErr = "health body not LocalStack JSON"
    } else {
      $lastErr = "HTTP $($resp.StatusCode)"
    }
  } catch {
    $lastErr = $_.Exception.Message
  }
}
if (-not $healthOk) {
  Fail "LocalStack not reachable at $ExpectedEndpoint - start Compose first. $lastErr"
}

# 8) Refuse real AWS hostnames in tfvars
$tfvarsCandidates = @("terraform.tfvars", "local.auto.tfvars")
foreach ($tv in $tfvarsCandidates) {
  $p = Join-Path $cwd $tv
  if (Test-Path $p) {
    $content = Get-Content $p -Raw
    if ($content -match 'amazonaws\.com' -or $content -match 'https://') {
      Fail "$tv contains amazonaws.com or https endpoint - forbidden for live/local"
    }
  }
}

if ($script:fail) {
  Write-Host ""
  Write-Host "Preflight FAILED. Do not run terraform plan/apply/destroy." -ForegroundColor Red
  exit 1
}

Write-Host ""
Write-Host "Preflight PASSED. Safe static workflow:" -ForegroundColor Green
Write-Host "  terraform init"
Write-Host "  terraform plan"
Write-Host "Apply/destroy require SEPARATE explicit human approval (GL-ADR-006/022)."
exit 0
