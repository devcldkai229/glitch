#Requires -Version 5.1
<#
.SYNOPSIS
  Re-join the local Redis cache cluster after Docker gave its nodes new IPs.

.DESCRIPTION
  The 6 cache nodes keep their cluster identity in nodes.conf, but gossip
  uses container IPs. After a Docker restart the IPs can change and the
  cluster reports cluster_state:fail (services then fall back to Postgres and
  get slower, sometimes 503). CLUSTER MEET with the current IPs updates the
  addresses; it never touches keys or slot ownership. Safe to run any time.

.EXAMPLE
  pnpm infra:redis-heal
#>
[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"
$nodes = 1..6
$ips = @{}
foreach ($i in $nodes) {
  $ip = (docker inspect -f "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}" "glitch-redis-cache-$i").Trim()
  if (-not $ip) { throw "glitch-redis-cache-$i is not running (cd deploy/docker; docker compose up -d)" }
  $ips[$i] = $ip
}

$state = (docker exec glitch-redis-cache-1 redis-cli -p 7001 cluster info | Select-String "cluster_state").ToString().Trim()
Write-Host "[redis-heal] before: $state"
if ($state -eq "cluster_state:ok") {
  Write-Host "[redis-heal] cluster already healthy"
  exit 0
}

foreach ($i in $nodes) {
  foreach ($j in $nodes) {
    if ($i -eq $j) { continue }
    docker exec "glitch-redis-cache-$i" redis-cli -p "700$i" cluster meet $ips[$j] "700$j" "1700$j" | Out-Null
  }
}

for ($t = 0; $t -lt 15; $t++) {
  Start-Sleep -Seconds 1
  $state = (docker exec glitch-redis-cache-1 redis-cli -p 7001 cluster info | Select-String "cluster_state").ToString().Trim()
  if ($state -eq "cluster_state:ok") { break }
}
Write-Host "[redis-heal] after: $state"
if ($state -ne "cluster_state:ok") { exit 1 }
