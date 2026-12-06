#Requires -Version 5.1
<#
.SYNOPSIS
  Run goose up for every service: Go via cmd/migrate, Python via the goose CLI (loads each .env).

.EXAMPLE
  .\tools\migrate-all.ps1
  pnpm services:migrate
#>
[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"
. (Join-Path $PSScriptRoot "services.ps1")

$repo = Get-GlitchRepoRoot
$go = Get-Command go -ErrorAction SilentlyContinue
if (-not $go) {
  Write-Host "ERROR: go not found on PATH" -ForegroundColor Red
  exit 1
}

Write-Host "=== GLITCH migrate-all ===" -ForegroundColor Cyan
$failed = 0

foreach ($svc in $script:GlitchServices) {
  $dir = Join-Path $repo $svc.RelPath
  $migrateCmd = Join-Path $dir "cmd\migrate"
  # Python services have no cmd/migrate: run the same goose version as the Go
  # services on their migrations/ folder (GL-ADR-020/029).
  $isPy = $svc.Lang -eq "py"
  if (-not $isPy -and -not (Test-Path $migrateCmd)) {
    continue
  }
  # The schema is the service name with '_' (voice-memory -> voice_memory).
  $migrateLine = if ($isPy) {
    "& go run github.com/pressly/goose/v3/cmd/goose@v3.24.1 -dir migrations -table $($svc.Name.Replace('-', '_')).goose_db_version postgres `$env:MIGRATION_DATABASE_URL up"
  } else {
    "& go run ./cmd/migrate up"
  }

  $envPath = Join-Path $dir ".env"
  if (-not (Test-Path $envPath)) {
    Write-Host "[skip] $($svc.Name): no .env (need MIGRATION_DATABASE_URL)" -ForegroundColor DarkYellow
    continue
  }

  # Isolate env per service in a child process.
  $runner = @"
`$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath '$dir'
. '$PSScriptRoot\services.ps1'
Import-GlitchDotEnv -Path '$envPath'
if (-not `$env:DATABASE_URL -and `$env:MIGRATION_DATABASE_URL) {
  `$env:DATABASE_URL = `$env:MIGRATION_DATABASE_URL
}
if (-not `$env:MIGRATION_DATABASE_URL -and `$env:DATABASE_URL) {
  `$env:MIGRATION_DATABASE_URL = `$env:DATABASE_URL
}
Write-Host '[migrate] $($svc.Name)' -ForegroundColor Cyan
$migrateLine
if (`$LASTEXITCODE -ne 0) { exit `$LASTEXITCODE }
"@

  $p = Start-Process -FilePath "powershell.exe" `
    -ArgumentList @("-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", $runner) `
    -WorkingDirectory $dir `
    -Wait `
    -PassThru `
    -NoNewWindow

  if ($p.ExitCode -ne 0) {
    Write-Host "[fail] $($svc.Name) migrate exit $($p.ExitCode)" -ForegroundColor Red
    if ($isPy) {
      Write-Host "       hint: run 'pnpm services:db-ensure' first (adds the $($svc.Name) schema and roles to an existing database)" -ForegroundColor DarkYellow
    }
    $failed++
  } else {
    Write-Host "[ok]   $($svc.Name)" -ForegroundColor Green
  }
}

if ($failed -gt 0) {
  Write-Host "migrate-all finished with $failed failure(s)." -ForegroundColor Red
  exit 1
}
Write-Host "migrate-all done." -ForegroundColor Green
exit 0
