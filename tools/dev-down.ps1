#Requires -Version 5.1
<#
.SYNOPSIS
  Stop what dev-up started: the web app, every service and worker, and
  (with -Docker) the Docker containers.

.DESCRIPTION
  -Docker runs `docker compose stop`: containers stop, data volumes stay.
  It never runs `down -v` or removes volumes.

.EXAMPLE
  pnpm dev:down
  pnpm dev:down -- -Docker
#>
[CmdletBinding()]
param(
  [switch]$Docker,
  [int]$WebPort = 3000
)

$ErrorActionPreference = "Stop"
. (Join-Path $PSScriptRoot "services.ps1")
$repo = Get-GlitchRepoRoot

Write-Host "=== GLITCH dev-down ===" -ForegroundColor Cyan

# Web: the recorded process tree (cmd -> pnpm -> node), then whatever still holds the port.
$webPidFile = Join-Path $PSScriptRoot "run-logs\web.pid"
if (Test-Path -LiteralPath $webPidFile) {
  $procId = 0
  if ([int]::TryParse((Get-Content -LiteralPath $webPidFile -Raw).Trim(), [ref]$procId) -and (Get-Process -Id $procId -ErrorAction SilentlyContinue)) {
    Write-Host "[stop] web tree PID $procId" -ForegroundColor Yellow
    & taskkill.exe /T /F /PID $procId | Out-Null
  }
  Remove-Item -LiteralPath $webPidFile -Force -ErrorAction SilentlyContinue
}
Stop-GlitchPortListeners -Ports @($WebPort)

& (Join-Path $PSScriptRoot "stop-all.ps1")

if ($Docker) {
  Write-Host "[stop] Docker containers (volumes kept)" -ForegroundColor Yellow
  Push-Location (Join-Path $repo "deploy\docker")
  try {
    & docker compose --profile live --profile ai stop
  } finally {
    Pop-Location
  }
}
Write-Host "Stopped." -ForegroundColor Green
