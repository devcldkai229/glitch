#Requires -Version 5.1
<#
.SYNOPSIS
  Apply deploy/docker/postgres/ensure/*.sql to the running local Postgres.

.DESCRIPTION
  init/ scripts run only when the postgres_data volume is first created. The
  ensure/ scripts add schemas and roles that came later (e.g. `search`) to an
  existing local database. They are idempotent and only CREATE / GRANT / set
  the local role password; they never drop or alter other schemas.
  The role password is the one the other services use (taken from Identity's
  DATABASE_URL, like tools/dev-env-init.ps1); it is passed to psql through
  stdin and never printed. Local Compose only.

.EXAMPLE
  pnpm services:db-ensure
#>
[CmdletBinding()]
param(
  [string]$Container = "glitch-postgres",
  [string]$User = "glitch",
  [string]$Database = "glitch"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$dir = Join-Path $root "deploy\docker\postgres\ensure"

$running = docker inspect -f "{{.State.Running}}" $Container 2>$null
if ($running -ne "true") {
  Write-Host "ERROR: container $Container is not running (cd deploy/docker; docker compose up -d postgres)" -ForegroundColor Red
  exit 1
}

# Local role password shared by every <svc>_app/_migrate role.
$rolePw = $null
$idEnvPath = Join-Path $root "services\identity\.env"
if (Test-Path -LiteralPath $idEnvPath) {
  foreach ($raw in Get-Content -LiteralPath $idEnvPath) {
    $line = $raw.Trim()
    if ($line -match '^DATABASE_URL\s*=\s*(.+)$') {
      try {
        $info = ([System.Uri]($Matches[1].Trim().Trim('"').Trim("'"))).UserInfo
        if ($info -match '^[^:]+:(.+)$') { $rolePw = [System.Uri]::UnescapeDataString($Matches[1]) }
      } catch { }
    }
  }
}
if (-not $rolePw) {
  Write-Host "[warn] no password in services/identity DATABASE_URL; using the init default" -ForegroundColor DarkYellow
}

foreach ($f in Get-ChildItem -LiteralPath $dir -Filter "*.sql" | Sort-Object Name) {
  Write-Host "[ensure] $($f.Name)" -ForegroundColor Cyan
  $sql = Get-Content -LiteralPath $f.FullName -Raw
  if ($rolePw) {
    # \set via stdin keeps the password off the command line; '' escapes quotes.
    $sql = "\set rolepw '" + $rolePw.Replace("'", "''") + "'`n" + $sql
  }
  $sql | docker exec -i $Container psql -q -v ON_ERROR_STOP=1 -U $User -d $Database
  if ($LASTEXITCODE -ne 0) {
    Write-Host "[fail] $($f.Name)" -ForegroundColor Red
    exit $LASTEXITCODE
  }
}
Write-Host "db-ensure done." -ForegroundColor Green
exit 0
