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
    $_.Name -match '^(python|search-[a-z-]+|interpreter-[a-z]+|voice-memory-[a-z]+|qa-[a-z]+|catchup-[a-z]+|lens-[a-z]+|moderation-[a-z]+)\.exe$' -and $_.CommandLine -and
    $_.CommandLine -match '\\.venv\\Scripts\\(search-(api|indexer|chunker|lens-indexer)|interpreter-(api|worker)|voice-memory-(api|worker)|qa-(api|worker)|catchup-(api|worker)|lens-(api|worker)|moderation-(api|worker))'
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

# Ports a unit binds besides its HTTP port: gRPC (9081/9082), loopback
# metrics (90xx/91xx/92xx), the live lane and its replica, the Broadcast
# replica, the PayOS mock. A process left on one of them makes the next
# run's unit fail to bind half of its listeners (risk R-15). Only binaries of
# this repo are stopped (services\...in or a go-build temp dir); anything
# else on such a port is reported, never killed.
$extraPorts = @(8095, 8099, 8193, 8195, 9080, 9081, 9082, 9083, 9084, 9085, 9086, 9087, 9091, 9092, 9093, 9094,
  9095, 9096, 9181, 9182, 9193, 9286, 9293, 9294, 9296)
$repoServices = (Join-Path (Get-GlitchRepoRoot) "services").ToLowerInvariant()
function Test-GlitchBinary([int]$procId) {
  $p = Get-CimInstance Win32_Process -Filter "ProcessId = $procId" -ErrorAction SilentlyContinue
  if (-not $p -or -not $p.ExecutablePath) { return $false }
  $path = $p.ExecutablePath.ToLowerInvariant()
  return $path.StartsWith($repoServices) -or $path.Contains("go-build")
}
foreach ($port in $extraPorts) {
  $owners = @(Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
      Select-Object -ExpandProperty OwningProcess -Unique | Where-Object { $_ -gt 0 })
  foreach ($procId in $owners) {
    if (Test-GlitchBinary $procId) {
      Write-Host "[stop] port $port -> leftover PID $procId" -ForegroundColor Yellow
      Stop-Process -Id $procId -Force -ErrorAction SilentlyContinue
    }
  }
}
Start-Sleep -Milliseconds 300

# Verify: nothing of ours may still listen on a GLITCH port.
$left = @()
foreach ($port in ($ports + $extraPorts)) {
  foreach ($procId in @(Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
        Select-Object -ExpandProperty OwningProcess -Unique | Where-Object { $_ -gt 0 })) {
    $name = (Get-Process -Id $procId -ErrorAction SilentlyContinue).ProcessName
    if (Test-GlitchBinary $procId) {
      $left += "port $port PID $procId ($name)"
    } else {
      Write-Host "[stop] port $port is used by PID $procId ($name), not a GLITCH unit; left alone" -ForegroundColor DarkYellow
    }
  }
}
if ($left.Count -gt 0) {
  Write-Host "stop-all: GLITCH processes still listening: $($left -join '; ')" -ForegroundColor Red
  exit 1
}
Write-Host "stop-all done." -ForegroundColor Green
exit 0
