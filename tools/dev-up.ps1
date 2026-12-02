#Requires -Version 5.1
<#
.SYNOPSIS
  Start the whole local GLITCH stack in one go: Docker infra, database, every
  service and worker, then the web app.

.DESCRIPTION
  1. Checks docker, go and pnpm are on PATH and Docker is running.
  2. Creates the per-service env files once if any is missing (dev-env-init).
  3. docker compose up -d (core infra + the `live` profile; `-WithAi` adds
     Elasticsearch). Never removes containers or volumes.
  4. Waits for glitch-postgres to be healthy, applies the idempotent ensure
     scripts (db-ensure) and runs every service's goose migrations (forward only).
  5. Builds and starts every Go / Python service and worker (run-all).
  6. Starts the web app (`next dev`, http://localhost:3000).
  7. Polls /health/live of every API and the web app and prints a summary.

  Logs: tools/run-logs/<unit>.log (web: web.log). Stop with `pnpm dev:down`.

.EXAMPLE
  pnpm dev:up
  pnpm dev:up -- -WithAi
  .\tools\dev-up.ps1 -SkipMigrate -NoWeb
#>
[CmdletBinding()]
param(
  # Also start Elasticsearch (profile `ai`) for Search & Ask.
  [switch]$WithAi,
  # Also start Jaeger, Prometheus and Grafana (profile `obs`, GL-ADR-049) and
  # send traces to it (OTEL_EXPORTER_OTLP_ENDPOINT for every service).
  [switch]$WithObs,
  # Skip the `live` profile (MediaMTX, LiveKit Egress, HLS edge).
  [switch]$NoLive,
  # Assume the containers are already up.
  [switch]$SkipDocker,
  # Skip db-ensure and migrations.
  [switch]$SkipMigrate,
  # Skip the restore step (Redis cluster heal, stickers and the S3 snapshot to LocalStack, search indexes).
  [switch]$SkipRestore,
  # Do not start the web app.
  [switch]$NoWeb,
  # One console window per service and for the web app.
  [switch]$Visible,
  [int]$WebPort = 3000
)

$ErrorActionPreference = "Stop"
. (Join-Path $PSScriptRoot "services.ps1")
$repo = Get-GlitchRepoRoot
$logDir = Join-Path $PSScriptRoot "run-logs"
if (-not (Test-Path $logDir)) { New-Item -ItemType Directory -Path $logDir -Force | Out-Null }
$clock = [Diagnostics.Stopwatch]::StartNew()

function Write-Step([string]$text) {
  Write-Host ""
  Write-Host ">>> $text" -ForegroundColor Cyan
}

function Invoke-Script([string]$name, [string[]]$params = @()) {
  & (Join-Path $PSScriptRoot $name) @params
  if ($LASTEXITCODE -and $LASTEXITCODE -ne 0) {
    throw "$name failed (exit $LASTEXITCODE)"
  }
}

# ---- 1. prerequisites
Write-Step "Checking tools"
foreach ($tool in @("docker", "go", "pnpm")) {
  if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
    Write-Host "ERROR: $tool not found on PATH" -ForegroundColor Red
    exit 1
  }
}
if (-not (Get-Command uv -ErrorAction SilentlyContinue)) {
  Write-Host "[warn] uv not on PATH: the Python search service will be skipped" -ForegroundColor DarkYellow
}
& docker info --format "{{.ServerVersion}}" *> $null
if ($LASTEXITCODE -ne 0) {
  Write-Host "ERROR: Docker is not running. Start Docker Desktop and try again." -ForegroundColor Red
  exit 1
}

# ---- 2. env files (created once; existing files are left alone)
$missing = @($script:GlitchServices | Where-Object { -not (Test-Path -LiteralPath (Join-Path (Join-Path $repo $_.RelPath) ".env")) } | ForEach-Object { $_.Name })
if ($missing.Count -gt 0) {
  Write-Step "Creating env files for: $($missing -join ', ')"
  Invoke-Script "dev-env-init.ps1"
}

# ---- 3. infra
$compose = Join-Path $repo "deploy\docker"
if (-not $SkipDocker) {
  $profiles = @()
  if (-not $NoLive) { $profiles += @("--profile", "live") }
  if ($WithAi) { $profiles += @("--profile", "ai") }
  if ($WithObs) { $profiles += @("--profile", "obs") }
  Write-Step "Starting Docker infra ($(if ($profiles) { ($profiles | Where-Object { $_ -ne '--profile' }) -join ', ' } else { 'core' }))"
  Push-Location $compose
  try {
    & docker compose @profiles up -d
    if ($LASTEXITCODE -ne 0) { throw "docker compose up failed" }
  } finally {
    Pop-Location
  }
}

Write-Step "Waiting for Postgres"
$deadline = (Get-Date).AddSeconds(90)
while ($true) {
  $state = (& docker inspect -f "{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}" glitch-postgres 2>$null)
  if ($state -eq "healthy" -or $state -eq "running") { break }
  if ((Get-Date) -gt $deadline) {
    Write-Host "ERROR: glitch-postgres is '$state' after 90 s (docker logs glitch-postgres)" -ForegroundColor Red
    exit 1
  }
  Start-Sleep -Seconds 2
}
Write-Host "glitch-postgres: $state" -ForegroundColor Green

# ---- 3b. restore what a Docker / LocalStack restart loses (all idempotent)
if (-not $SkipRestore) {
  Write-Step "Restoring local state"
  # Redis cache cluster: re-join nodes whose container IPs changed.
  try { Invoke-Script "redis-cache-heal.ps1" } catch { Write-Host "[warn] redis heal: $_" -ForegroundColor DarkYellow }
  # LocalStack S3 forgets every object on restart. Wait for its bootstrap
  # (buckets) first, then put back what is missing.
  $s3Ready = $false
  $deadline = (Get-Date).AddSeconds(90)
  $prev = $ErrorActionPreference
  $ErrorActionPreference = "Continue"
  while (-not $s3Ready -and (Get-Date) -lt $deadline) {
    & docker exec glitch-localstack awslocal s3api head-bucket --bucket glitch-local-assets *> $null
    if ($LASTEXITCODE -eq 0) { $s3Ready = $true } else { Start-Sleep -Seconds 3 }
  }
  $ErrorActionPreference = $prev
  if (-not $s3Ready) {
    Write-Host "[warn] LocalStack S3 not ready after 90 s; run pnpm s3:restore and pnpm stickers:restore later" -ForegroundColor DarkYellow
  } else {
    # Stickers: re-upload from the local catalog when objects are missing.
    $stickerRoot = "E:\glitch-worldseed\stickers"
    if (Test-Path -LiteralPath (Join-Path $stickerRoot "assets")) {
      $prev = $ErrorActionPreference
      $ErrorActionPreference = "Continue"
      # `s3 ls` exits 1 on an empty prefix: count lines, ignore the code.
      $have = @(& docker exec glitch-localstack awslocal s3 ls "s3://glitch-local-assets/stickers/" --recursive 2>$null).Count
      $ErrorActionPreference = $prev
      $want = 2 * @(Get-ChildItem -LiteralPath (Join-Path $stickerRoot "assets") -File).Count
      if ($have -lt $want) {
        try {
          & (Join-Path $PSScriptRoot "stickers-restore.ps1") -Root $stickerRoot
        } catch {
          Write-Host "[warn] stickers: $_" -ForegroundColor DarkYellow
        }
      } else {
        Write-Host "[stickers] $have objects present" -ForegroundColor DarkGray
      }
    } else {
      Write-Host "[skip] stickers: no catalog at $stickerRoot" -ForegroundColor DarkGray
    }
    # Everything else people uploaded (avatars, attachments, Glint media,
    # Designer art): the last `pnpm s3:backup` snapshot, missing objects only.
    if (Test-Path -LiteralPath (Join-Path $env:USERPROFILE ".glitch\s3-backup")) {
      try {
        & (Join-Path $PSScriptRoot "s3-restore.ps1")
      } catch {
        Write-Host "[warn] s3 restore: $_" -ForegroundColor DarkYellow
      }
    } else {
      Write-Host "[skip] s3: no snapshot yet (pnpm s3:backup)" -ForegroundColor DarkGray
    }
  }
}

# ---- 4. database
if (-not $SkipMigrate) {
  Write-Step "Ensuring schemas and roles"
  Invoke-Script "db-ensure.ps1"
  Write-Step "Running migrations"
  Invoke-Script "migrate-all.ps1"
}

# Search indexes + aliases (idempotent); needs Elasticsearch (profile ai) and uv.
if (-not $SkipRestore -and (Get-Command uv -ErrorAction SilentlyContinue) -and ((& docker inspect -f "{{.State.Running}}" glitch-elasticsearch 2>$null) -eq "true")) {
  Write-Step "Ensuring search indexes"
  # Child shell so the search env file does not leak into the services started below.
  $searchDir = Join-Path $repo "services\search"
  & powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "Set-Location -LiteralPath '$searchDir'; . '$PSScriptRoot\services.ps1'; Import-GlitchDotEnv -Path (Join-Path '$searchDir' '.env'); uv run --frozen search-cli es-init; exit `$LASTEXITCODE"
  if ($LASTEXITCODE -ne 0) { Write-Host "[warn] search es-init failed" -ForegroundColor DarkYellow }
}

# ---- 5. services
if ($WithObs) {
  # Inherited by every service run-all starts (their env files do not set it).
  $env:OTEL_EXPORTER_OTLP_ENDPOINT = "http://127.0.0.1:4318"
}
Write-Step "Building and starting services"
$runArgs = @()
if ($Visible) { $runArgs += "-Visible" }
Invoke-Script "run-all.ps1" $runArgs

# ---- 6. web
$webPidFile = Join-Path $logDir "web.pid"
if (-not $NoWeb) {
  Write-Step "Starting web on :$WebPort"
  if (Test-Path -LiteralPath $webPidFile) {
    $old = 0
    if ([int]::TryParse((Get-Content -LiteralPath $webPidFile -Raw).Trim(), [ref]$old) -and (Get-Process -Id $old -ErrorAction SilentlyContinue)) {
      & taskkill.exe /T /F /PID $old | Out-Null
    }
  }
  Stop-GlitchPortListeners -Ports @($WebPort)
  $web = Join-Path $repo "apps\web"
  if (-not (Test-Path -LiteralPath (Join-Path $web "node_modules"))) {
    Write-Host "[web] installing packages" -ForegroundColor DarkGray
    Push-Location $repo
    try { & pnpm install; if ($LASTEXITCODE -ne 0) { throw "pnpm install failed" } } finally { Pop-Location }
  }
  $webLog = Join-Path $logDir "web.log"
  $webErr = Join-Path $logDir "web.err.log"
  if ($Visible) {
    $cmd = "`$Host.UI.RawUI.WindowTitle = 'glitch-web:$WebPort'; Set-Location -LiteralPath '$web'; pnpm exec next dev -p $WebPort"
    $proc = Start-Process -FilePath "powershell.exe" -ArgumentList @("-NoProfile", "-ExecutionPolicy", "Bypass", "-NoExit", "-Command", $cmd) -WorkingDirectory $web -PassThru
  } else {
    $proc = Start-Process -FilePath "cmd.exe" -ArgumentList @("/c", "pnpm exec next dev -p $WebPort") -WorkingDirectory $web `
      -RedirectStandardOutput $webLog -RedirectStandardError $webErr -WindowStyle Hidden -PassThru
  }
  Set-Content -LiteralPath $webPidFile -Value $proc.Id -Encoding ascii
}

# ---- 7. health
Write-Step "Health checks"
function Test-Url([string]$url) {
  try {
    $r = Invoke-WebRequest -Uri $url -UseBasicParsing -TimeoutSec 3
    return $r.StatusCode -lt 500
  } catch {
    $code = $_.Exception.Response.StatusCode.value__
    return ($code -and $code -lt 500)
  }
}

$pending = @{}
foreach ($svc in $script:GlitchServices) {
  if ($svc.Lang -eq "py" -and -not (Get-Command uv -ErrorAction SilentlyContinue)) { continue }
  $pending[$svc.Name] = "http://127.0.0.1:$($svc.Port)/health/live"
}
$ok = @{}
$deadline = (Get-Date).AddSeconds(60)
while ($pending.Count -gt 0 -and (Get-Date) -lt $deadline) {
  foreach ($name in @($pending.Keys)) {
    if (Test-Url $pending[$name]) { $ok[$name] = $true; $pending.Remove($name) }
  }
  if ($pending.Count -gt 0) { Start-Sleep -Seconds 2 }
}
foreach ($svc in $script:GlitchServices) {
  if ($ok[$svc.Name]) {
    Write-Host ("  [ok]   {0,-14} :{1}" -f $svc.Name, $svc.Port) -ForegroundColor Green
  } elseif ($pending.ContainsKey($svc.Name)) {
    Write-Host ("  [down] {0,-14} :{1}  -> tools/run-logs/{0}.err.log" -f $svc.Name, $svc.Port) -ForegroundColor Red
  }
}

$webUp = $false
if (-not $NoWeb) {
  # The first `next dev` compile can take a while.
  $deadline = (Get-Date).AddSeconds(120)
  while (-not $webUp -and (Get-Date) -lt $deadline) {
    $webUp = Test-Url "http://localhost:$WebPort/"
    if (-not $webUp) { Start-Sleep -Seconds 3 }
  }
  if ($webUp) {
    Write-Host ("  [ok]   {0,-14} http://localhost:{1}" -f "web", $WebPort) -ForegroundColor Green
  } else {
    Write-Host ("  [down] {0,-14} -> tools/run-logs/web.log" -f "web") -ForegroundColor Red
  }
}

Write-Host ""
$secs = [int]$clock.Elapsed.TotalSeconds
if ($pending.Count -eq 0 -and ($NoWeb -or $webUp)) {
  Write-Host "GLITCH is up in $secs s. Open http://localhost:$WebPort  |  logs: pnpm services:logs  |  stop: pnpm dev:down" -ForegroundColor Green
  if ($WithObs) {
    Write-Host "Observability: Grafana http://localhost:3001  |  Jaeger http://localhost:16686  |  Prometheus http://localhost:9090  |  Alertmanager http://localhost:9097" -ForegroundColor Green
  }
} else {
  Write-Host "GLITCH started in $secs s with problems (see above). Logs: tools/run-logs/" -ForegroundColor Yellow
  exit 2
}
