#Requires -Version 5.1
<#
.SYNOPSIS
  Safe wrapper for Terraform against live/dev (real AWS: optional SNS/SQS/S3; Cognito retired).

.DESCRIPTION
  Static phase: init -backend=false / validate without calling AWS.
  Plan/apply require -Profile and -ExpectedAccountId and explicit confirmations.
  Destroy / import / state / force-unlock / -auto-approve / -replace / -target are blocked.
  Every module defaults off; enable_messaging / enable_storage / enable_object_storage need separate plans.

.EXAMPLE
  cd infra/terraform/live/dev
  ..\..\scripts\tf-dev.ps1 -Profile glitch-dev -ExpectedAccountId 123456789012 init -backend=false
  ..\..\scripts\tf-dev.ps1 -Profile glitch-dev -ExpectedAccountId 123456789012 validate
#>
[CmdletBinding()]
param(
  [Parameter(Mandatory = $true)]
  [string]$Profile,

  [Parameter(Mandatory = $true)]
  [string]$ExpectedAccountId,

  [Parameter(Position = 0, Mandatory = $true)]
  [string]$Command,

  [Parameter(Position = 1, ValueFromRemainingArguments = $true)]
  [string[]]$TerraformArgs
)

$ErrorActionPreference = "Stop"

$cwd = (Get-Location).Path
$leaf = Split-Path -Leaf $cwd
$parent = Split-Path -Leaf (Split-Path -Parent $cwd)
if ($leaf -ne "dev" -or $parent -ne "live") {
  Write-Host "ERROR: run from infra/terraform/live/dev" -ForegroundColor Red
  exit 1
}

if ($Profile -eq "default" -or [string]::IsNullOrWhiteSpace($Profile)) {
  Write-Host "ERROR: -Profile must be a dedicated profile, not default/empty" -ForegroundColor Red
  exit 1
}
if ($ExpectedAccountId -notmatch '^[0-9]{12}$') {
  Write-Host "ERROR: -ExpectedAccountId must be 12 digits" -ForegroundColor Red
  exit 1
}

# Strip HCL comments before contamination checks (comments may mention forbidden words).
$providerRaw = Get-Content (Join-Path $cwd "provider.tf") -Raw
$provider = ($providerRaw -split "`n" | Where-Object { $_ -notmatch '^\s*#' }) -join "`n"
if ($provider -match 'localhost' -or $provider -match '4566' -or $provider -match 'endpoints\s*\{' -or $provider -match 'skip_') {
  Write-Host "ERROR: provider.tf looks LocalStack-contaminated (localhost/4566/endpoints/skip_)" -ForegroundColor Red
  exit 1
}
if ($provider -match 'access_key') {
  Write-Host "ERROR: provider.tf must not hardcode access_key" -ForegroundColor Red
  exit 1
}

$blocked = @("destroy", "import", "force-unlock", "workspace")
if ($blocked -contains $Command.ToLowerInvariant()) {
  Write-Host "ERROR: command '$Command' is blocked for live/dev (GL-ADR-023)" -ForegroundColor Red
  exit 1
}
if ($Command -eq "state") {
  Write-Host "ERROR: terraform state * is blocked for live/dev" -ForegroundColor Red
  exit 1
}
if ($TerraformArgs -contains "-auto-approve" -or ($TerraformArgs | Where-Object { $_ -like "-replace*" }) -or ($TerraformArgs | Where-Object { $_ -like "-target*" })) {
  Write-Host "ERROR: -auto-approve / -replace / -target are blocked" -ForegroundColor Red
  exit 1
}
foreach ($name in @("TF_CLI_ARGS", "TF_CLI_ARGS_plan", "TF_CLI_ARGS_apply", "TF_CLI_ARGS_destroy", "TF_WORKSPACE")) {
  $val = [Environment]::GetEnvironmentVariable($name)
  if ($val) {
    Write-Host "ERROR: $name is set. Unset it before tf-dev." -ForegroundColor Red
    exit 1
  }
}

Remove-Item Env:AWS_ACCESS_KEY_ID -ErrorAction SilentlyContinue
Remove-Item Env:AWS_SECRET_ACCESS_KEY -ErrorAction SilentlyContinue
Remove-Item Env:AWS_SESSION_TOKEN -ErrorAction SilentlyContinue
Remove-Item Env:AWS_ENDPOINT_URL -ErrorAction SilentlyContinue
$env:AWS_PROFILE = $Profile
$env:AWS_DEFAULT_REGION = "ap-southeast-1"
$env:AWS_EC2_METADATA_DISABLED = "true"

$stateDir = Join-Path $env:USERPROFILE ".glitch\tfstate\dev"
$statePath = Join-Path $stateDir "terraform.tfstate"
if (-not (Test-Path $stateDir)) {
  New-Item -ItemType Directory -Path $stateDir -Force | Out-Null
}

$isOfflineInit = ($Command -eq "init" -and ($TerraformArgs -contains "-backend=false"))
$needsAws = @("plan", "apply", "refresh", "output", "show") -contains $Command.ToLowerInvariant()
$needsAws = $needsAws -or ($Command -eq "init" -and -not $isOfflineInit)

if ($needsAws) {
  Write-Host "Verifying AWS caller identity for profile '$Profile'..." -ForegroundColor Cyan
  $identityJson = & aws sts get-caller-identity --profile $Profile --output json 2>&1
  if ($LASTEXITCODE -ne 0) {
    Write-Host "ERROR: aws sts get-caller-identity failed. For static-only use: init -backend=false / validate" -ForegroundColor Red
    Write-Host $identityJson
    exit 1
  }
  $identity = $identityJson | ConvertFrom-Json
  if ($identity.Account -ne $ExpectedAccountId) {
    Write-Host "ERROR: account mismatch: got $($identity.Account), expected $ExpectedAccountId" -ForegroundColor Red
    exit 1
  }
  if ($identity.Arn -match ':root$') {
    Write-Host "ERROR: root account credentials are forbidden" -ForegroundColor Red
    exit 1
  }
  Write-Host "[OK] Account $($identity.Account) ARN $($identity.Arn)" -ForegroundColor Green
}

if ($Command -eq "apply") {
  if (-not $TerraformArgs -or $TerraformArgs.Count -lt 1) {
    Write-Host "ERROR: apply requires a saved plan file (no bare apply)." -ForegroundColor Red
    exit 1
  }
  $planFile = $TerraformArgs[0]
  if (-not (Test-Path $planFile)) {
    Write-Host "ERROR: plan file not found: $planFile" -ForegroundColor Red
    exit 1
  }
  $prompt = "Type the AWS account ID ($ExpectedAccountId) to apply live/dev plan '$planFile'"
  $typed = Read-Host $prompt
  if ($typed -ne $ExpectedAccountId) {
    Write-Host "Aborted - account ID confirmation failed." -ForegroundColor Yellow
    exit 1
  }
}

$tfArgs = @($Command)
if ($Command -eq "init" -and -not $isOfflineInit) {
  $tfArgs += "-backend-config=path=$statePath"
}
if ($TerraformArgs) {
  $tfArgs += $TerraformArgs
}

$joined = $tfArgs -join ' '
Write-Host "tf-dev: terraform $joined" -ForegroundColor Cyan
& terraform @tfArgs
exit $LASTEXITCODE
