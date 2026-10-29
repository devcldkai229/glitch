#Requires -Version 5.1
<#
.SYNOPSIS
  Tail GLITCH service logs under tools/run-logs (hidden run-all mode).

.EXAMPLE
  .\tools\tail-logs.ps1
  .\tools\tail-logs.ps1 -Service identity
  pnpm services:logs
  pnpm services:logs -- identity
#>
[CmdletBinding()]
param(
  [Parameter(Position = 0)]
  [string]$Service = "",
  [int]$Tail = 40
)

$ErrorActionPreference = "Stop"
$logDir = Join-Path $PSScriptRoot "run-logs"
if (-not (Test-Path $logDir)) {
  Write-Host "No run-logs yet. Start services first: pnpm services:run" -ForegroundColor Yellow
  exit 1
}

$names = @()
if ($Service) {
  $names = @($Service.Trim().ToLowerInvariant())
} else {
  $names = @(
    "gateway-auth", "identity", "community", "messaging",
    "realtime", "notification", "subscription"
  )
}

$files = @()
foreach ($n in $names) {
  foreach ($suf in @(".log", ".err.log")) {
    $p = Join-Path $logDir ($n + $suf)
    if (Test-Path $p) {
      $files += $p
    }
  }
}

if ($files.Count -eq 0) {
  Write-Host "No log files matched. Checked: $($names -join ', ')" -ForegroundColor Yellow
  exit 1
}

Write-Host "Tailing $($files.Count) file(s). Ctrl+C to stop." -ForegroundColor Cyan
foreach ($f in $files) {
  Write-Host "  $f" -ForegroundColor DarkGray
}
Write-Host ""

Get-Content -LiteralPath $files -Wait -Tail $Tail
