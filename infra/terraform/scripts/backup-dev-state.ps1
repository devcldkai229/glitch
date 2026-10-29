#Requires -Version 5.1
<#
.SYNOPSIS
  Copy live/dev Terraform state to a timestamped backup under the user profile.

.DESCRIPTION
  Does not print state contents. Restricts ACL to the current user on Windows.
  Prefer storing %USERPROFILE%\.glitch on a BitLocker-encrypted volume.
  State may contain Google OAuth client secret when Google IdP is enabled.

.EXAMPLE
  ..\..\scripts\backup-dev-state.ps1
#>
[CmdletBinding()]
param(
  [string]$StatePath = (Join-Path $env:USERPROFILE ".glitch\tfstate\dev\terraform.tfstate"),
  [string]$BackupRoot = (Join-Path $env:USERPROFILE ".glitch\tfstate-backups\dev")
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path $StatePath)) {
  Write-Host "ERROR: state file not found: $StatePath" -ForegroundColor Red
  Write-Host "Run init/apply via tf-dev.ps1 first."
  exit 1
}

if (-not (Test-Path $BackupRoot)) {
  New-Item -ItemType Directory -Path $BackupRoot -Force | Out-Null
}

$stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$dest = Join-Path $BackupRoot "terraform.tfstate.$stamp"
Copy-Item -Path $StatePath -Destination $dest -Force

# Restrict ACL to current user (Windows)
try {
  icacls $dest /inheritance:r | Out-Null
  icacls $dest /grant:r "${env:USERNAME}:(R,W)" | Out-Null
} catch {
  Write-Host "WARNING: could not set ACL via icacls: $($_.Exception.Message)" -ForegroundColor Yellow
}

Write-Host "Backup written (contents not displayed): $dest" -ForegroundColor Green
Write-Host "Keep this directory on encrypted storage. Do not commit or paste state into chat/logs."
exit 0
