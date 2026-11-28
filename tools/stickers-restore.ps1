#Requires -Version 5.1
<#
.SYNOPSIS
  Re-upload the sticker / animated emoji files to LocalStack S3.

.DESCRIPTION
  LocalStack community does not keep S3 objects across container restarts,
  while Postgres keeps messaging.stickers. The picker then shows broken
  images. The catalog files built by `worldseed stickers fetch` are still on
  disk (content-addressed WebP): assets/{sha}.webp and thumbs/{sha}.webp map
  to s3://<bucket>/stickers/{sha}.webp and stickers/thumbs/{sha}.webp, the
  object keys Messaging reads. `s3 sync` only uploads what is missing, so this
  is safe to run any time (local LocalStack only; never real AWS).

.PARAMETER Root
  Catalog folder (default E:\glitch-worldseed\stickers).

.PARAMETER Bucket
  Messaging's S3_BUCKET (default glitch-local-assets).

.EXAMPLE
  pnpm stickers:restore
#>
[CmdletBinding()]
param(
  [string]$Root = "E:\glitch-worldseed\stickers",
  [string]$Bucket = "glitch-local-assets"
)

$ErrorActionPreference = "Stop"
$container = "glitch-localstack"

foreach ($d in @("assets", "thumbs")) {
  if (-not (Test-Path (Join-Path $Root $d))) { throw "missing $Root\$d (run: uv run worldseed stickers fetch)" }
}
$running = docker inspect -f "{{.State.Running}}" $container 2>$null
if ($running -ne "true") { throw "$container is not running (cd deploy/docker; docker compose up -d localstack)" }

$before = (docker exec $container awslocal s3 ls "s3://$Bucket/stickers/" --recursive | Measure-Object -Line).Lines
Write-Host "[stickers] objects in s3://$Bucket/stickers/ before: $before"

docker exec $container rm -rf /tmp/glitch-stickers | Out-Null
docker exec $container mkdir -p /tmp/glitch-stickers | Out-Null
docker cp (Join-Path $Root "assets") "${container}:/tmp/glitch-stickers/assets"
docker cp (Join-Path $Root "thumbs") "${container}:/tmp/glitch-stickers/thumbs"

$common = @("--content-type", "image/webp", "--cache-control", "public, max-age=31536000, immutable", "--only-show-errors")
docker exec $container awslocal s3 sync /tmp/glitch-stickers/assets "s3://$Bucket/stickers/" @common
docker exec $container awslocal s3 sync /tmp/glitch-stickers/thumbs "s3://$Bucket/stickers/thumbs/" @common
docker exec $container rm -rf /tmp/glitch-stickers | Out-Null

$after = (docker exec $container awslocal s3 ls "s3://$Bucket/stickers/" --recursive | Measure-Object -Line).Lines
Write-Host "[stickers] objects after: $after (expected about 5065 = full + thumbs)"
