# Shared service catalogue for local host runs (not Docker profile apps).
# Ports match services/*/internal/config DefaultPort and .env.example.

$script:GlitchServices = @(
  @{ Name = "gateway-auth"; Port = 8080; RelPath = "services/gateway-auth" }
  @{ Name = "identity";     Port = 8081; RelPath = "services/identity"; Workers = @("outbox-relay", "deletion-worker") }
  @{ Name = "community";    Port = 8082; RelPath = "services/community"; Workers = @("outbox-relay", "worker") }
  # Workers: extra `cmd/<name>` processes started next to cmd/api (no port).
  @{ Name = "messaging";    Port = 8083; RelPath = "services/messaging"; Workers = @("outbox-relay", "asset-scanner", "retention-worker") }
  @{ Name = "realtime";     Port = 8084; RelPath = "services/realtime"; Workers = @("live") }
  @{ Name = "notification"; Port = 8085; RelPath = "services/notification"; Workers = @("outbox-relay", "worker") }
  @{ Name = "subscription"; Port = 8086; RelPath = "services/subscription"; Workers = @("outbox-relay", "worker") }
  @{ Name = "media";        Port = 8087; RelPath = "services/media" }
  @{ Name = "cosmetics";    Port = 8091; RelPath = "services/cosmetics" }
  @{ Name = "publishing";   Port = 8092; RelPath = "services/publishing"; Workers = @("transcoder", "outbox-relay") }
  @{ Name = "broadcast";    Port = 8093; RelPath = "services/broadcast"; Workers = @("outbox-relay") }
  @{ Name = "commerce";     Port = 8094; RelPath = "services/commerce"; Workers = @("outbox-relay") }
  # payos-mock (GL-ADR-058): the local PayOS stand-in on 127.0.0.1:8099, webhooks to Payment.
  @{ Name = "payment";      Port = 8096; RelPath = "services/payment"; Workers = @("outbox-relay", "payos-mock") }
  # Python (uv workspace, GL-ADR-029): entry points from services/search/pyproject.toml
  # (search-api, search-indexer, search-chunker). Skipped when uv is missing.
  @{ Name = "search";       Port = 8090; RelPath = "services/search"; Lang = "py"; Workers = @("indexer", "chunker", "lens-indexer") }
  # AI-10 Interpreter (GL-ADR-062): interpreter-api + interpreter-worker (voice capture, STT, captions).
  @{ Name = "interpreter";  Port = 8097; RelPath = "services/interpreter"; Lang = "py"; Workers = @("worker") }
  # AI-11 Voice Memory (GL-ADR-064): voice-memory-api + voice-memory-worker (capture, analysis, report, outbox).
  @{ Name = "voice-memory"; Port = 8098; RelPath = "services/voice-memory"; Lang = "py"; Workers = @("worker") }
  # AI-3 Q&A: qa-api + qa-worker (detector poll, answer, curator).
  @{ Name = "qa";           Port = 8088; RelPath = "services/qa"; Lang = "py"; Workers = @("worker") }
  # AI-5 Catch-up (no Radio): catchup-api + catchup-worker (warmer, daily, outbox, janitor).
  @{ Name = "catchup";      Port = 8089; RelPath = "services/catchup"; Lang = "py"; Workers = @("worker") }
  # AI-9 Lens (GL-ADR-066): lens-api + lens-worker (parse, outbox, janitor/purge).
  @{ Name = "lens";         Port = 8100; RelPath = "services/lens"; Lang = "py"; Workers = @("worker") }
  # AI-1 Moderation (GL-ADR-070): moderation-api + moderation-worker (reads message events).
  @{ Name = "moderation";   Port = 8101; RelPath = "services/moderation"; Lang = "py"; Workers = @("worker") }
)

# Every process run-all starts: one per cmd/api plus one per worker.
# Workers log as <service>-<worker> (e.g. messaging-outbox-relay).
function Get-GlitchProcessUnits {
  param(
    [Parameter(Mandatory = $true)]
    [string]$Repo
  )
  $units = @()
  $hasUv = [bool](Get-Command uv -ErrorAction SilentlyContinue)
  foreach ($svc in $script:GlitchServices) {
    $dir = Join-Path $Repo $svc.RelPath
    if ($svc.Lang -eq "py") {
      if (-not $hasUv) {
        Write-Host "[skip] $($svc.Name): uv not on PATH (https://docs.astral.sh/uv/)" -ForegroundColor DarkYellow
        continue
      }
      # Run = the command line run-all executes inside the service directory.
      $units += [pscustomobject]@{ Name = $svc.Name; Dir = $dir; Cmd = "api"; Port = [string]$svc.Port; Run = "uv run --frozen $($svc.Name)-api" }
      foreach ($w in @($svc.Workers)) {
        if ($w) { $units += [pscustomobject]@{ Name = "$($svc.Name)-$w"; Dir = $dir; Cmd = $w; Port = ""; Run = "uv run --frozen $($svc.Name)-$w" } }
      }
      continue
    }
    if (Test-Path (Join-Path $dir "cmd/api")) {
      $units += [pscustomobject]@{ Name = $svc.Name; Dir = $dir; Cmd = "api"; Port = [string]$svc.Port; Run = "go run ./cmd/api" }
    } else {
      Write-Host "[skip] $($svc.Name): missing cmd/api" -ForegroundColor DarkYellow
    }
    foreach ($w in @($svc.Workers)) {
      if (-not $w) { continue }
      if (Test-Path (Join-Path $dir "cmd/$w")) {
        $units += [pscustomobject]@{ Name = "$($svc.Name)-$w"; Dir = $dir; Cmd = $w; Port = ""; Run = "go run ./cmd/$w" }
      }
    }
  }
  return $units
}

# Log/display names of every unit (services first, then workers).
function Get-GlitchUnitNames {
  $names = @()
  foreach ($svc in $script:GlitchServices) {
    $names += $svc.Name
    foreach ($w in @($svc.Workers)) {
      if ($w) { $names += "$($svc.Name)-$w" }
    }
  }
  return $names
}

# Process image names `go run` produces for our commands (api.exe, outbox-relay.exe, …).
function Get-GlitchExeNames {
  $exe = @("go", "api")
  foreach ($svc in $script:GlitchServices) {
    foreach ($w in @($svc.Workers)) {
      if ($w) { $exe += $w }
    }
  }
  return $exe | Select-Object -Unique
}

function Get-GlitchRepoRoot {
  Split-Path -Parent $PSScriptRoot
}

function Import-GlitchDotEnv {
  param(
    [Parameter(Mandatory = $true)]
    [string]$Path
  )
  if (-not (Test-Path -LiteralPath $Path)) {
    return
  }
  Get-Content -LiteralPath $Path | ForEach-Object {
    $line = $_.Trim()
    if ($line -eq "" -or $line.StartsWith("#")) {
      return
    }
    $eq = $line.IndexOf("=")
    if ($eq -lt 1) {
      return
    }
    $key = $line.Substring(0, $eq).Trim()
    $val = $line.Substring($eq + 1).Trim()
    if (
      ($val.StartsWith('"') -and $val.EndsWith('"')) -or
      ($val.StartsWith("'") -and $val.EndsWith("'"))
    ) {
      $val = $val.Substring(1, $val.Length - 2)
    }
    Set-Item -Path "Env:$key" -Value $val
  }
}

function Stop-GlitchPortListeners {
  param(
    [Parameter(Mandatory = $true)]
    [int[]]$Ports
  )
  foreach ($port in $Ports) {
    $conns = @()
    try {
      $conns = Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue
    } catch {
      $conns = @()
    }
    $pids = $conns | Select-Object -ExpandProperty OwningProcess -Unique | Where-Object { $_ -and $_ -gt 0 }
    foreach ($procId in $pids) {
      try {
        $proc = Get-Process -Id $procId -ErrorAction Stop
        Write-Host "[stop] port $port -> PID $procId ($($proc.ProcessName))" -ForegroundColor Yellow
        Stop-Process -Id $procId -Force -ErrorAction Stop
      } catch {
        Write-Host "[stop] port $port PID $procId already gone" -ForegroundColor DarkYellow
      }
    }
  }
}
