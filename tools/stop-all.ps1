#Requires -Version 5.1
<#
.SYNOPSIS
  Stop all GLITCH Go API processes listening on local service ports (8080–8086).

.EXAMPLE
  .\tools\stop-all.ps1
  pnpm services:stop
#>
[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"
. (Join-Path $PSScriptRoot "services.ps1")

$ports = @($script:GlitchServices | ForEach-Object { [int]$_.Port })
Write-Host "=== GLITCH stop-all (ports $($ports -join ', ')) ===" -ForegroundColor Cyan
Stop-GlitchPortListeners -Ports $ports

# Workers have no port: kill the process trees run-all recorded (host shell →
# go run → worker binary), then any leftover worker binary built by `go run`.
$pidFile = Join-Path $PSScriptRoot "run-logs\workers.pids"
if (Test-Path -LiteralPath $pidFile) {
  foreach ($line in Get-Content -LiteralPath $pidFile) {
    $procId = 0
    if ([int]::TryParse($line.Trim(), [ref]$procId) -and $procId -gt 0) {
      if (Get-Process -Id $procId -ErrorAction SilentlyContinue) {
        Write-Host "[stop] worker tree PID $procId" -ForegroundColor Yellow
        & taskkill.exe /T /F /PID $procId | Out-Null
      }
    }
  }
  Remove-Item -LiteralPath $pidFile -Force -ErrorAction SilentlyContinue
}
$workerExe = @(Get-GlitchExeNames | Where-Object { $_ -ne "go" -and $_ -ne "api" })
Get-CimInstance Win32_Process -ErrorAction SilentlyContinue |
  Where-Object {
    $workerExe -contains [System.IO.Path]::GetFileNameWithoutExtension($_.Name) -and
    $_.ExecutablePath -and $_.ExecutablePath -like "*go-build*"
  } |
  ForEach-Object {
    Write-Host "[stop] leftover worker $($_.Name) PID $($_.ProcessId)" -ForegroundColor Yellow
    Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue
  }

# Prebuilt units (services/<svc>/bin/*.exe) whose PID record was lost, e.g. a
# run-all that was interrupted: they would keep their log files locked.
$binRoot = (Join-Path (Get-GlitchRepoRoot) "services").ToLowerInvariant()
Get-CimInstance Win32_Process -ErrorAction SilentlyContinue |
  Where-Object {
    $_.ExecutablePath -and $_.ExecutablePath.ToLowerInvariant().StartsWith($binRoot) -and
    $_.ExecutablePath.ToLowerInvariant().Contains("\bin\")
  } |
  ForEach-Object {
    Write-Host "[stop] orphan $($_.Name) PID $($_.ProcessId)" -ForegroundColor Yellow
    Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue
  }

# Also kill orphaned `go run` wrappers whose command line points at our service trees.
$markers = @(
  $script:GlitchServices | ForEach-Object {
    ($_.RelPath -replace '/', '\'),
    ($_.RelPath -replace '\\', '/')
  }
)
# Python units (uv run → .venv launcher → python): match the entry point name.
Get-CimInstance Win32_Process -ErrorAction SilentlyContinue |
  Where-Object {
    $_.Name -match '^(python|search-[a-z]+)\.exe$' -and $_.CommandLine -and
    $_.CommandLine -match '\\.venv\Scripts\search-(api|indexer|chunker)'
  } |
  ForEach-Object {
    Write-Host "[stop] leftover $($_.Name) PID $($_.ProcessId)" -ForegroundColor Yellow
    Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue
  }

Get-CimInstance Win32_Process -ErrorAction SilentlyContinue |
  Where-Object {
    $_.Name -match '^(go|api)\.exe$' -and
    $_.CommandLine -and
    ($cmd = $_.CommandLine) -and
    ($markers | Where-Object { $cmd -like "*$_*" } | Select-Object -First 1)
  } |
  ForEach-Object {
    Write-Host "[stop] leftover $($_.Name) PID $($_.ProcessId)" -ForegroundColor Yellow
    Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue
  }

Start-Sleep -Milliseconds 400
Write-Host "stop-all done." -ForegroundColor Green
exit 0
