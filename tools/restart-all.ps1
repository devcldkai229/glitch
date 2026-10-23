#Requires -Version 5.1
<#
.SYNOPSIS
  Stop host APIs, goose up all services with .env, then run-all.

.EXAMPLE
  .\tools\restart-all.ps1
  .\tools\restart-all.ps1 -Visible
  pnpm services:restart
#>
[CmdletBinding()]
param(
  [switch]$Visible
)

$ErrorActionPreference = "Stop"
$root = $PSScriptRoot

& (Join-Path $root "stop-all.ps1")
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

& (Join-Path $root "migrate-all.ps1")
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

if ($Visible) {
  & (Join-Path $root "run-all.ps1") -SkipStop -Visible
} else {
  & (Join-Path $root "run-all.ps1") -SkipStop
}
exit $LASTEXITCODE
