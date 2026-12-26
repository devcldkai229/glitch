#Requires -Version 5.1
<#
.SYNOPSIS
  Stop any prior local GLITCH APIs, then start all Go services on the host.

.DESCRIPTION
  Calls stop-all first so ports are free. Loads each service `.env` if present,
  forces PORT from the catalogue, builds each Go service once
  (`go build -o bin/ ./cmd/...`) and starts bin/api.exe, then each worker of
  the service (bin/<worker>.exe, e.g. messaging outbox-relay and
  asset-scanner) with the same env file. -Visible keeps `go run` in one
  window per process. Worker process trees are recorded in
  tools/run-logs/workers.pids so stop-all can end them (they have no port).

  Default: hidden windows; stdout/stderr → tools/run-logs/<service>.log|.err.log
  -Visible: one PowerShell window per service (live logs in that terminal).

.EXAMPLE
  .\tools\run-all.ps1
  .\tools\run-all.ps1 -Visible
  .\tools\run-all.ps1 -Only community,messaging,search-chunker -SkipStop
  pnpm services:run
  pnpm services:run:visible
#>
[CmdletBinding()]
param(
  [switch]$SkipStop,
  # Start only these processes (names as in tools/run-logs, e.g. messaging, search-chunker).
  [string[]]$Only = @(),
  [switch]$Visible
)

$ErrorActionPreference = "Stop"
. (Join-Path $PSScriptRoot "services.ps1")

$repo = Get-GlitchRepoRoot
$logDir = Join-Path $PSScriptRoot "run-logs"
if (-not (Test-Path $logDir)) {
  New-Item -ItemType Directory -Path $logDir -Force | Out-Null
}

if (-not $SkipStop) {
  & (Join-Path $PSScriptRoot "stop-all.ps1")
  if ($LASTEXITCODE -ne 0) {
    Write-Host "ERROR: stop-all failed" -ForegroundColor Red
    exit $LASTEXITCODE
  }
}

$go = Get-Command go -ErrorAction SilentlyContinue
if (-not $go) {
  Write-Host "ERROR: go not found on PATH" -ForegroundColor Red
  exit 1
}

$modeLabel = if ($Visible) { "VISIBLE windows" } else { "hidden + run-logs" }
Write-Host "=== GLITCH run-all (host, $modeLabel) ===" -ForegroundColor Cyan

# Hidden mode runs prebuilt binaries (services/<svc>/bin/<cmd>.exe): no
# PowerShell or `go run` wrapper per process, which saves about 100 MB per unit.
$units = @(Get-GlitchProcessUnits -Repo $repo)
# `powershell -File` passes "a,b" as one string.
$Only = @($Only | ForEach-Object { $_ -split "," } | Where-Object { $_ })
if ($Only.Count -gt 0) {
  $unknown = @($Only | Where-Object { $_ -notin $units.Name })
  if ($unknown.Count -gt 0) {
    Write-Host "ERROR: unknown process: $($unknown -join ', ')" -ForegroundColor Red
    exit 1
  }
  $units = @($units | Where-Object { $_.Name -in $Only })
}
if (-not $Visible) {
  foreach ($d in ($units | Where-Object { $_.Run -like "go run*" } | Select-Object -ExpandProperty Dir -Unique)) {
    Write-Host "[build] $(Split-Path $d -Leaf)" -ForegroundColor DarkGray
    Push-Location $d
    try {
      & go build -o bin/ ./cmd/...
      if ($LASTEXITCODE -ne 0) { throw "go build failed in $d" }
    } finally {
      Pop-Location
    }
  }
}

# The Python AI services embed with Ollama (bge-m3) and fall back to it for chat;
# without it Search stops building semantic chunks. Start it when it is down.
if ($units | Where-Object { $_.Run -like "uv run*" }) {
  $ollamaUp = $false
  try { $null = Invoke-WebRequest -UseBasicParsing -TimeoutSec 3 http://127.0.0.1:11434/api/tags; $ollamaUp = $true } catch { }
  if (-not $ollamaUp) {
    $ollama = Get-Command ollama -ErrorAction SilentlyContinue
    if ($ollama) {
      Write-Host "[start] ollama serve" -ForegroundColor DarkGray
      Start-Process -WindowStyle Hidden -FilePath $ollama.Source -ArgumentList "serve"
    } else {
      Write-Host "[warn] Ollama is not running and not on PATH: Search embeddings and local AI fallback are unavailable" -ForegroundColor DarkYellow
    }
  }
}

$started = @()
$workerPids = @()
foreach ($unit in $units) {
  $dir = $unit.Dir
  $logPath = Join-Path $logDir "$($unit.Name).log"
  $errPath = Join-Path $logDir "$($unit.Name).err.log"
  $envPath = Join-Path $dir ".env"
  $port = $unit.Port
  $runLine = $unit.Run
  $isWorker = $port -eq ""
  $title = if ($isWorker) { "glitch-$($unit.Name)" } else { "glitch-$($unit.Name):$port" }
  # APIs get the catalogue port; workers listen on nothing.
  # HTTP_BIND=127.0.0.1: listen on loopback only, so Windows Firewall never prompts for the
  # freshly built api.exe; Traefik still reaches it through Docker Desktop's host.docker.internal.
  $portLine = if ($isWorker) { "" } else { "`$env:PORT = '$port'; `$env:HTTP_BIND = '127.0.0.1'" }

  # Fresh log files for this launch.
  # Fresh log files; a file still held by a leftover process gets a new name
  # instead of aborting the whole run.
  foreach ($pathVar in @("logPath", "errPath")) {
    $path = Get-Variable -Name $pathVar -ValueOnly
    try {
      "" | Set-Content -LiteralPath $path -Encoding utf8 -ErrorAction Stop
    } catch {
      $alt = $path -replace "\.log$", (".{0}.log" -f (Get-Date -Format "HHmmss"))
      Write-Host "[warn] $path is locked; logging to $alt" -ForegroundColor DarkYellow
      Set-Variable -Name $pathVar -Value $alt
      "" | Set-Content -LiteralPath $alt -Encoding utf8
    }
  }

  if ($Visible) {
    # Live console (no RedirectStandard* — that hides output from the window).
    # Tee stdout/stderr into run-logs for pnpm services:logs.
    $runner = @"
`$Host.UI.RawUI.WindowTitle = '$title'
`$ErrorActionPreference = 'Continue'
Set-Location -LiteralPath '$dir'
. '$PSScriptRoot\services.ps1'
Import-GlitchDotEnv -Path '$envPath'
$portLine
Write-Host '[start] $title  (Ctrl+C stops this process only)' -ForegroundColor Cyan
Write-Host '---' -ForegroundColor DarkGray
& cmd.exe /c '$runLine 2>&1' | ForEach-Object {
  `$_ | Tee-Object -FilePath '$logPath' -Append | Write-Host
}
Write-Host ''
Write-Host '[exit] $($unit.Name) stopped. Press Enter to close.' -ForegroundColor Yellow
Read-Host | Out-Null
"@
    $proc = Start-Process -FilePath "powershell.exe" `
      -ArgumentList @(
        "-NoProfile",
        "-ExecutionPolicy", "Bypass",
        "-NoExit",
        "-Command", $runner
      ) `
      -WorkingDirectory $dir `
      -WindowStyle Normal `
      -PassThru
  }
  elseif ($unit.Run -like "go run*") {
    # Prebuilt binary, started directly with the service env (restored afterwards).
    $exe = Join-Path $dir "bin\$($unit.Cmd).exe"
    $saved = @{}
    Get-ChildItem Env: | ForEach-Object { $saved[$_.Name] = $_.Value }
    try {
      Import-GlitchDotEnv -Path $envPath
      if (-not $isWorker) {
        $env:PORT = $port
        $env:HTTP_BIND = "127.0.0.1"
      }
      $proc = Start-Process -FilePath $exe `
        -WorkingDirectory $dir `
        -RedirectStandardOutput $logPath `
        -RedirectStandardError $errPath `
        -WindowStyle Hidden `
        -PassThru
    } finally {
      Get-ChildItem Env: | ForEach-Object { if (-not $saved.ContainsKey($_.Name)) { Remove-Item -LiteralPath "Env:$($_.Name)" } }
      foreach ($k in $saved.Keys) { Set-Item -LiteralPath "Env:$k" -Value $saved[$k] }
    }
  }
  else {
    $runner = @"
`$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath '$dir'
. '$PSScriptRoot\services.ps1'
Import-GlitchDotEnv -Path '$envPath'
$portLine
Write-Host '[start] $title'
& cmd.exe /c '$runLine'
exit `$LASTEXITCODE
"@
    $proc = Start-Process -FilePath "powershell.exe" `
      -ArgumentList @("-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", $runner) `
      -WorkingDirectory $dir `
      -RedirectStandardOutput $logPath `
      -RedirectStandardError $errPath `
      -WindowStyle Hidden `
      -PassThru
  }

  if ($isWorker) {
    $workerPids += $proc.Id
    Write-Host "[start] $($unit.Name) hostPID=$($proc.Id) (worker)" -ForegroundColor Green
  } else {
    $started += [pscustomobject]@{
      Name = $unit.Name
      Port = $port
      Pid  = $proc.Id
      Log  = $logPath
    }
    Write-Host "[start] $($unit.Name) hostPID=$($proc.Id) port=$port" -ForegroundColor Green
  }
  Start-Sleep -Milliseconds 250
}
if ($workerPids.Count -gt 0) {
  # With -SkipStop, workers of an earlier launch may still run: keep them listed.
  $pidFile = Join-Path $logDir "workers.pids"
  if ($SkipStop) { $workerPids | Add-Content -LiteralPath $pidFile -Encoding ascii }
  else { $workerPids | Set-Content -LiteralPath $pidFile -Encoding ascii }
}

Start-Sleep -Seconds 2
Write-Host ""
Write-Host "Listening check:" -ForegroundColor Cyan
foreach ($s in $started) {
  $up = $false
  try {
    $up = [bool](Get-NetTCPConnection -LocalPort ([int]$s.Port) -State Listen -ErrorAction SilentlyContinue)
  } catch {
    $up = $false
  }
  if ($up) {
    Write-Host ("  OK  {0,-14} :{1}" -f $s.Name, $s.Port) -ForegroundColor Green
  } else {
    Write-Host ("  ..  {0,-14} :{1} (still starting - see {2})" -f $s.Name, $s.Port, $s.Log) -ForegroundColor DarkYellow
  }
}

Write-Host ""
Write-Host "run-all launched $($started.Count) service(s) and $($workerPids.Count) worker(s). Stop with: pnpm services:stop" -ForegroundColor Cyan
if ($Visible) {
  Write-Host "Each service has its own window titled glitch-<name>:<port>." -ForegroundColor DarkGray
} else {
  Write-Host "Hidden mode: live tail with  pnpm services:logs   or  pnpm services:logs -- identity" -ForegroundColor DarkGray
  Write-Host "Want windows?           pnpm services:run:visible" -ForegroundColor DarkGray
}
exit 0
