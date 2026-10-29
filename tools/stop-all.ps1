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

# Also kill orphaned `go run` wrappers whose command line points at our service trees.
$markers = @(
  $script:GlitchServices | ForEach-Object {
    ($_.RelPath -replace '/', '\'),
    ($_.RelPath -replace '\\', '/')
  }
)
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
