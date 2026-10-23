#Requires -Version 5.1
<#
.SYNOPSIS
  Stop any prior local GLITCH APIs, then start all Go services on the host.

.DESCRIPTION
  Calls stop-all first so ports are free. Loads each service `.env` if present,
  forces PORT from the catalogue, runs `go run ./cmd/api`.

  Default: hidden windows; stdout/stderr → tools/run-logs/<service>.log|.err.log
  -Visible: one PowerShell window per service (live logs in that terminal).

.EXAMPLE
  .\tools\run-all.ps1
  .\tools\run-all.ps1 -Visible
  pnpm services:run
  pnpm services:run:visible
#>
[CmdletBinding()]
param(
  [switch]$SkipStop,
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

$started = @()
foreach ($svc in $script:GlitchServices) {
  $dir = Join-Path $repo $svc.RelPath
  if (-not (Test-Path (Join-Path $dir "cmd\api"))) {
    Write-Host "[skip] $($svc.Name): missing cmd/api" -ForegroundColor DarkYellow
    continue
  }

  $logPath = Join-Path $logDir "$($svc.Name).log"
  $errPath = Join-Path $logDir "$($svc.Name).err.log"
  $envPath = Join-Path $dir ".env"
  $port = [string]$svc.Port
  $title = "glitch-$($svc.Name):$port"

  # Fresh log files for this launch.
  "" | Set-Content -LiteralPath $logPath -Encoding utf8
  "" | Set-Content -LiteralPath $errPath -Encoding utf8

  if ($Visible) {
    # Live console (no RedirectStandard* — that hides output from the window).
    # Tee stdout/stderr into run-logs for pnpm services:logs.
    $runner = @"
`$Host.UI.RawUI.WindowTitle = '$title'
`$ErrorActionPreference = 'Continue'
Set-Location -LiteralPath '$dir'
. '$PSScriptRoot\services.ps1'
Import-GlitchDotEnv -Path '$envPath'
`$env:PORT = '$port'
Write-Host '[start] $($svc.Name) :$port  (Ctrl+C stops this service only)' -ForegroundColor Cyan
Write-Host '---' -ForegroundColor DarkGray
& go run ./cmd/api 2>&1 | ForEach-Object {
  `$_ | Tee-Object -FilePath '$logPath' -Append | Write-Host
}
Write-Host ''
Write-Host '[exit] $($svc.Name) stopped. Press Enter to close.' -ForegroundColor Yellow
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
  else {
    $runner = @"
`$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath '$dir'
. '$PSScriptRoot\services.ps1'
Import-GlitchDotEnv -Path '$envPath'
`$env:PORT = '$port'
Write-Host '[start] $($svc.Name) :$port'
& go run ./cmd/api
"@
    $proc = Start-Process -FilePath "powershell.exe" `
      -ArgumentList @("-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", $runner) `
      -WorkingDirectory $dir `
      -RedirectStandardOutput $logPath `
      -RedirectStandardError $errPath `
      -WindowStyle Hidden `
      -PassThru
  }

  $started += [pscustomobject]@{
    Name = $svc.Name
    Port = $port
    Pid  = $proc.Id
    Log  = $logPath
  }
  Write-Host "[start] $($svc.Name) hostPID=$($proc.Id) port=$port" -ForegroundColor Green
  Start-Sleep -Milliseconds 250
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
Write-Host "run-all launched $($started.Count) service(s). Stop with: pnpm services:stop" -ForegroundColor Cyan
if ($Visible) {
  Write-Host "Each service has its own window titled glitch-<name>:<port>." -ForegroundColor DarkGray
} else {
  Write-Host "Hidden mode: live tail with  pnpm services:logs   or  pnpm services:logs -- identity" -ForegroundColor DarkGray
  Write-Host "Want windows?           pnpm services:run:visible" -ForegroundColor DarkGray
}
exit 0
