#Requires -Version 5.1
<#
.SYNOPSIS
  Copy every object of the local LocalStack S3 buckets to the host (read-only on S3).

.DESCRIPTION
  LocalStack community keeps no S3 objects across a restart, while Postgres
  keeps the rows that point at them (avatars, attachments, Glint media,
  Designer sheets, gift art). Run this while the objects are there; restore
  them after a restart with `pnpm s3:restore`.

  The snapshot is written by tools/s3_snapshot.py inside the container
  (GET / LIST only) and copied to -Root: one folder per bucket plus a
  <bucket>.manifest.jsonl with each object's content type, cache control and
  metadata. Each backup merges into the previous snapshot (an empty S3 after a
  restart never wipes it). Local containers only.

.PARAMETER Root
  Host folder for the snapshot (default %USERPROFILE%\.glitch\s3-backup).

.PARAMETER Bucket
  Only these buckets (default: all).

.EXAMPLE
  pnpm s3:backup
#>
[CmdletBinding()]
param(
  [string]$Root = (Join-Path $env:USERPROFILE ".glitch\s3-backup"),
  [string[]]$Bucket = @()
)

$ErrorActionPreference = "Stop"
$container = "glitch-localstack"
$inside = "/tmp/glitch-s3-snapshot"

if ((docker inspect -f "{{.State.Running}}" $container 2>$null) -ne "true") {
  throw "$container is not running (pnpm dev:up)"
}

docker exec $container rm -rf $inside | Out-Null
docker exec $container mkdir -p $inside | Out-Null
docker cp (Join-Path $PSScriptRoot "s3_snapshot.py") "${container}:/tmp/s3_snapshot.py" | Out-Null
docker exec $container python3 /tmp/s3_snapshot.py backup $inside @Bucket
if ($LASTEXITCODE -ne 0) { throw "snapshot failed" }

$staging = "$Root.new"
if (Test-Path -LiteralPath $staging) { Remove-Item -LiteralPath $staging -Recurse -Force }
New-Item -ItemType Directory -Path (Split-Path $staging -Parent) -Force | Out-Null
docker cp "${container}:$inside" $staging | Out-Null
docker exec $container rm -rf $inside /tmp/s3_snapshot.py | Out-Null

# Merge into the existing snapshot instead of replacing it: a backup taken
# right after a LocalStack restart (empty buckets) must never wipe a good one.
# New objects are added, changed ones updated; objects no longer in S3 stay
# in the snapshot (restore only puts back what is missing).
New-Item -ItemType Directory -Path $Root -Force | Out-Null
foreach ($manifest in Get-ChildItem -LiteralPath $staging -Filter "*.manifest.jsonl") {
  $name = $manifest.Name -replace "\.manifest\.jsonl$", ""
  $src = Join-Path $staging $name
  $dst = Join-Path $Root $name
  New-Item -ItemType Directory -Path $dst -Force | Out-Null
  if (Test-Path -LiteralPath $src) {
    Get-ChildItem -LiteralPath $src -Force | Copy-Item -Destination $dst -Recurse -Force
  }
  $merged = [ordered]@{}
  $old = Join-Path $Root $manifest.Name
  foreach ($file in @($old, $manifest.FullName)) {
    if (-not (Test-Path -LiteralPath $file)) { continue }
    foreach ($line in [System.IO.File]::ReadAllLines($file)) {
      if (-not $line.Trim()) { continue }
      $merged[($line | ConvertFrom-Json).key] = $line
    }
  }
  [System.IO.File]::WriteAllLines($old, [string[]]@($merged.Values), (New-Object System.Text.UTF8Encoding($false)))
  Write-Host ("[s3-backup] {0}: {1} objects in the snapshot" -f $name, $merged.Count)
}
Remove-Item -LiteralPath $staging -Recurse -Force
Write-Host "[s3-backup] snapshot at $Root" -ForegroundColor Green
