#Requires -Version 5.1
<#
.SYNOPSIS
  Unattended, resumable WorldSeed generation on the local Ollama (free, no paid API).

.DESCRIPTION
  - Starts `ollama serve` if the local server is not answering.
  - Profile S first, then M: plan + sessions are built once (deterministic), then
    `generate` runs in a loop. Every accepted session is fsync'd to a journal, so a
    shutdown, crash or Ctrl+C loses at most the session being written; the next run
    continues where it stopped (never from the beginning).
  - Only talks to 127.0.0.1 (WorldSeed refuses any non-local model endpoint).
  Log: <out>\runner.log. Stop: Ctrl+C or close the window; rerun to continue.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File tools\worldseed\run-overnight.ps1
  powershell -ExecutionPolicy Bypass -File tools\worldseed\run-overnight.ps1 -Profiles M
#>
[CmdletBinding()]
param(
  [string[]]$Profiles = @("S", "M"),
  [string]$Out = "E:\glitch-worldseed",
  [string]$Model = "qwen2.5:latest"
)

$ErrorActionPreference = "Continue"
$repo = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$ws = Join-Path $repo ".venv\Scripts\worldseed.exe"
New-Item -ItemType Directory -Force -Path $Out | Out-Null
$log = Join-Path $Out "runner.log"

function Write-Log([string]$msg) {
  $line = "$(Get-Date -Format 'yyyy-MM-dd HH:mm:ss') $msg"
  Add-Content -LiteralPath $log -Value $line -Encoding utf8
  Write-Host $line
}

function Test-Ollama {
  try { Invoke-RestMethod -Uri "http://127.0.0.1:11434/api/version" -TimeoutSec 3 | Out-Null; return $true } catch { return $false }
}

function Start-OllamaIfNeeded {
  if (Test-Ollama) { return }
  $exe = Join-Path $env:LOCALAPPDATA "Programs\Ollama\ollama.exe"
  if (-not (Test-Path $exe)) { $exe = "ollama" }
  Write-Log "starting ollama serve"
  Start-Process -FilePath $exe -ArgumentList "serve" -WindowStyle Hidden | Out-Null
  for ($i = 0; $i -lt 30 -and -not (Test-Ollama); $i++) { Start-Sleep -Seconds 2 }
}

if (-not (Test-Path $ws)) { Write-Log "ERROR: $ws missing (run: uv sync)"; exit 1 }
$env:PYTHONIOENCODING = "utf-8"

foreach ($p in $Profiles) {
  $dir = Join-Path $Out $p
  if (-not (Test-Path (Join-Path $dir "world"))) {
    Write-Log "[$p] plan (deterministic world)"
    & $ws --out $Out plan --profile $p | Out-Null
  }
  if (-not (Test-Path (Join-Path $dir "plan"))) {
    Write-Log "[$p] sessions"
    & $ws --out $Out sessions --profile $p | Out-Null
  }
  while ($true) {
    Start-OllamaIfNeeded
    Write-Log "[$p] generate (resume)"
    $res = & $ws --out $Out generate --profile $p --model $Model --max-hours 6 2>&1 | Select-Object -Last 40
    $text = ($res | Out-String)
    if ($text -match '"remaining":\s*0' -and $text -match '"todo":\s*0') {
      Write-Log "[$p] generation complete"
      break
    }
    if ($text -match '"todo":\s*(\d+)') { Write-Log "[$p] pass finished, todo was $($Matches[1]); continuing" }
    Start-Sleep -Seconds 10
  }
}
Write-Log "all profiles done"
