# Shared service catalogue for local host runs (not Docker profile apps).
# Ports match services/*/internal/config DefaultPort and .env.example.

$script:GlitchServices = @(
  @{ Name = "gateway-auth"; Port = 8080; RelPath = "services/gateway-auth" }
  @{ Name = "identity";     Port = 8081; RelPath = "services/identity" }
  @{ Name = "community";    Port = 8082; RelPath = "services/community" }
  @{ Name = "messaging";    Port = 8083; RelPath = "services/messaging" }
  @{ Name = "realtime";     Port = 8084; RelPath = "services/realtime" }
  @{ Name = "notification"; Port = 8085; RelPath = "services/notification" }
  @{ Name = "subscription"; Port = 8086; RelPath = "services/subscription" }
)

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
