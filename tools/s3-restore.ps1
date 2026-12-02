#Requires -Version 5.1
<#
.SYNOPSIS
  Put the objects of the last `pnpm s3:backup` snapshot back into LocalStack S3.

.DESCRIPTION
  Writes to the LOCAL LocalStack S3 only (glitch-localstack, its own
  localhost:4566). For each object in the snapshot it checks whether it is
  there (HEAD) and uploads only the missing ones, with their content type,
  cache control and metadata. Existing objects are never overwritten and no
  bucket is created or deleted, so it is safe to run any time.

.PARAMETER Root
  Snapshot folder (default %USERPROFILE%\.glitch\s3-backup).

.PARAMETER Bucket
  Only these buckets (default: every bucket that exists now).

.EXAMPLE
  pnpm s3:restore
#>
[CmdletBinding()]
param(
  [string]$Root = (Join-Path $env:USERPROFILE ".glitch\s3-backup"),
  [string[]]$Bucket = @()
)

$ErrorActionPreference = "Stop"
$container = "glitch-localstack"
$inside = "/tmp/glitch-s3-snapshot"

if (-not (Test-Path -LiteralPath $Root)) { throw "no snapshot at $Root (run pnpm s3:backup while the objects exist)" }
if ((docker inspect -f "{{.State.Running}}" $container 2>$null) -ne "true") {
  throw "$container is not running (pnpm dev:up)"
}

docker exec $container rm -rf $inside | Out-Null
docker cp $Root "${container}:$inside" | Out-Null
docker cp (Join-Path $PSScriptRoot "s3_snapshot.py") "${container}:/tmp/s3_snapshot.py" | Out-Null
docker exec $container python3 /tmp/s3_snapshot.py restore $inside @Bucket
$code = $LASTEXITCODE
docker exec $container rm -rf $inside /tmp/s3_snapshot.py | Out-Null
if ($code -ne 0) { throw "restore failed" }
Write-Host "[s3-restore] done" -ForegroundColor Green
