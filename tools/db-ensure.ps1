#Requires -Version 5.1
<#
.SYNOPSIS
  Apply deploy/docker/postgres/ensure/*.sql to the running local Postgres.

.DESCRIPTION
  init/ scripts run only when the postgres_data volume is first created. The
  ensure/ scripts add schemas and roles that came later (e.g. `search`) to an
  existing local database. They are idempotent and only CREATE / GRANT; they
  never drop or alter other schemas. Local Compose only.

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

foreach ($f in Get-ChildItem -LiteralPath $dir -Filter "*.sql" | Sort-Object Name) {
  Write-Host "[ensure] $($f.Name)" -ForegroundColor Cyan
  Get-Content -LiteralPath $f.FullName -Raw | docker exec -i $Container psql -q -v ON_ERROR_STOP=1 -U $User -d $Database
  if ($LASTEXITCODE -ne 0) {
    Write-Host "[fail] $($f.Name)" -ForegroundColor Red
    exit $LASTEXITCODE
  }
}
Write-Host "db-ensure done." -ForegroundColor Green
exit 0
