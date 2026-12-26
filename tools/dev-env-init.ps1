<#
.SYNOPSIS
  Creates/updates the local .env files every service needs to run together
  (Windows PowerShell 5.1). Run it yourself: it reads secrets, and agents
  must not.

.DESCRIPTION
  - Token settings (GL-ADR-065, Identity issues the tokens): AUTH_ISSUER and
    AUTH_CLIENT_ID from identity/.env (defaults https://auth.glitch.local and
    glitch-web), JWKS_URL = Identity's /.well-known/jwks.json. When identity has
    no AUTH_SIGNING_KEY_FILE, a key is created with cmd/auth-keygen under
    %USERPROFILE%\.glitch\auth (never printed). Mail goes to Mailpit (:1025).
  - Reads the Identity internal key (generated and added to identity/.env when missing).
  - For community, messaging, notification, realtime, subscription, search: copies
    .env.example to .env when missing, then sets DB URLs (local Compose
    passwords), token settings, internal keys (one per caller class, reused when
    already present, generated otherwise), Redis, cache cluster, gRPC,
    LocalStack SNS/SQS.
  - Updates apps/web/.env.local with the BFF upstream URLs, the Identity
    internal key, live data sources and the cache cluster.
  Prints only key NAMES it changed, never values. Idempotent.

.PARAMETER PostgresPort
  Moves the compose Postgres host port (writes POSTGRES_PORT in
  deploy/docker's env file). Recreate the container afterwards with
  "docker compose up -d postgres" (same volume, data kept), then run
  this script again so every DATABASE_URL follows the new port.

.PARAMETER Storage
  Object storage for identity, community, messaging, cosmetics and
  publishing: "localstack" (LocalStack S3) or "aws" (real S3 buckets
  <S3BucketPrefix>-ingest/-private/-public, credentials from -AwsProfile;
  no keys are written). Omitted: keep the mode already in identity's env.

.PARAMETER AwsProfile
  AWS CLI profile the services use with -Storage aws.

.PARAMETER PublicCdnUrl
  CloudFront origin of the public bucket (terraform output public_cdn_domain,
  with https://). Messaging redirects sticker files there. Omitted: keep the
  value already set; LocalStack mode clears it.

.EXAMPLE
  pnpm services:env
.EXAMPLE
  pnpm services:env -Storage aws -AwsProfile glitch-dev
.EXAMPLE
  pnpm services:env -PostgresPort 5434
#>
param(
  [string]$PostgresPort = "",
  [ValidateSet("", "localstack", "aws")][string]$Storage = "",
  [string]$AwsProfile = "",
  [string]$PublicCdnUrl = "",
  [string]$S3BucketPrefix = "glitch-dev",
  [string]$S3Region = "ap-southeast-1"
)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot

function Read-DotEnv([string]$Path) {
  $map = @{}
  if (-not (Test-Path -LiteralPath $Path)) { return $map }
  foreach ($raw in Get-Content -LiteralPath $Path) {
    $line = $raw.Trim()
    if ($line -eq "" -or $line.StartsWith("#")) { continue }
    $eq = $line.IndexOf("=")
    if ($eq -lt 1) { continue }
    $map[$line.Substring(0, $eq).Trim()] = $line.Substring($eq + 1).Trim().Trim('"').Trim("'")
  }
  return $map
}

function Test-Placeholder([string]$Value) {
  return [string]::IsNullOrWhiteSpace($Value) -or $Value.Contains("<")
}

function Set-DotEnv([string]$Path, [hashtable]$Values, [string]$Label) {
  $lines = @()
  if (Test-Path -LiteralPath $Path) { $lines = @(Get-Content -LiteralPath $Path) }
  $changed = @()
  foreach ($key in $Values.Keys) {
    $val = $Values[$key]
    $idx = -1
    for ($i = 0; $i -lt $lines.Count; $i++) {
      if ($lines[$i] -match "^\s*#?\s*$([regex]::Escape($key))\s*=") { $idx = $i; break }
    }
    $new = "$key=$val"
    if ($idx -ge 0) {
      if ($lines[$idx] -ne $new) { $lines[$idx] = $new; $changed += $key }
    } else {
      $lines += $new; $changed += $key
    }
  }
  Set-Content -LiteralPath $Path -Value $lines -Encoding ascii
  if ($changed.Count -gt 0) { Write-Host "  $Label : set $($changed -join ', ')" }
}

function New-InternalKey {
  $bytes = New-Object byte[] 32
  [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
  return -join ($bytes | ForEach-Object { $_.ToString("x2") })
}

function Get-Or-NewKey([string]$Name, [hashtable[]]$Sources) {
  foreach ($s in $Sources) {
    if ($s.ContainsKey($Name) -and -not (Test-Placeholder $s[$Name]) -and $s[$Name].Length -ge 32) { return $s[$Name] }
  }
  return New-InternalKey
}

$svcDir = { param($n) Join-Path $root "services\$n" }
$identityEnvPath = Join-Path (& $svcDir "identity") ".env"
if (-not (Test-Path -LiteralPath $identityEnvPath)) {
  throw "services/identity/.env is missing: create it from services/identity/.env.example first."
}
$idEnv = Read-DotEnv $identityEnvPath

# Identity issues the access tokens (GL-ADR-065); every service verifies them.
$issuer = $idEnv["AUTH_ISSUER"]
if (Test-Placeholder $issuer) { $issuer = "https://auth.glitch.local" }
$clientId = $idEnv["AUTH_CLIENT_ID"]
if (Test-Placeholder $clientId) { $clientId = "glitch-web" }
$jwks = "http://localhost:8081/.well-known/jwks.json"
# Signing key: outside the repo, created once, never printed.
$signingKey = $idEnv["AUTH_SIGNING_KEY_FILE"]
if (Test-Placeholder $signingKey) { $signingKey = Join-Path $env:USERPROFILE ".glitch\auth\signing.pem" }
if (-not (Test-Path -LiteralPath $signingKey)) {
  Push-Location (Join-Path $root "services\identity")
  try { go run ./cmd/auth-keygen -out $signingKey | Out-Null } finally { Pop-Location }
  if (-not (Test-Path -LiteralPath $signingKey)) { throw "could not create the signing key (go run ./cmd/auth-keygen)." }
  Write-Host "  created signing key under %USERPROFILE%\.glitch\auth"
}
# Ops realm (GL-ADR-068): its own issuer, signing key and MFA key, never the user ones.
$opsIssuer = $idEnv["AUTH_OPS_ISSUER"]
if (Test-Placeholder $opsIssuer) { $opsIssuer = "https://auth.glitch.local/ops" }
$opsSigningKey = $idEnv["AUTH_OPS_SIGNING_KEY_FILE"]
if (Test-Placeholder $opsSigningKey) { $opsSigningKey = Join-Path $env:USERPROFILE ".glitch\auth\ops-signing.pem" }
$opsMfaKey = $idEnv["AUTH_OPS_MFA_KEY_FILE"]
if (Test-Placeholder $opsMfaKey) { $opsMfaKey = Join-Path $env:USERPROFILE ".glitch\auth\ops-mfa.b64" }
Push-Location (Join-Path $root "services\identity")
try {
  if (-not (Test-Path -LiteralPath $opsSigningKey)) { go run ./cmd/auth-keygen -out $opsSigningKey | Out-Null }
  if (-not (Test-Path -LiteralPath $opsMfaKey)) { go run ./cmd/auth-keygen -aes -out $opsMfaKey | Out-Null }
} finally { Pop-Location }
if (-not (Test-Path -LiteralPath $opsSigningKey) -or -not (Test-Path -LiteralPath $opsMfaKey)) {
  throw "could not create the ops keys (go run ./cmd/auth-keygen)."
}

# Local role password: every <svc>_app/_migrate role shares the one Identity
# already connects with (deploy/docker/postgres/init), so reuse it from
# Identity's DATABASE_URL instead of hard-coding it here.
$dbPw = $null
if (-not (Test-Placeholder $idEnv["DATABASE_URL"])) {
  try {
    $info = ([System.Uri]$idEnv["DATABASE_URL"]).UserInfo
    if ($info -match '^[^:]+:(.+)$') { $dbPw = [System.Uri]::UnescapeDataString($Matches[1]) }
  } catch { }
}
if (-not $dbPw) { throw "Identity DATABASE_URL must carry the local Postgres role password." }
$dbPwEnc = [System.Uri]::EscapeDataString($dbPw)

$existing = @{}
foreach ($n in @("community", "messaging", "notification", "realtime", "subscription", "search", "media", "cosmetics", "publishing", "broadcast", "commerce", "payment", "interpreter", "voice-memory", "qa", "catchup", "lens", "moderation")) {
  $existing[$n] = Read-DotEnv (Join-Path (& $svcDir $n) ".env")
}
$all = @($idEnv) + @($existing.Values)
$keys = @{
  IDENTITY_INTERNAL_API_KEY       = Get-Or-NewKey "IDENTITY_INTERNAL_API_KEY" @($idEnv)
  COMMUNITY_INTERNAL_API_KEY      = Get-Or-NewKey "COMMUNITY_INTERNAL_API_KEY" $all
  MESSAGING_INTERNAL_API_KEY      = Get-Or-NewKey "MESSAGING_INTERNAL_API_KEY" @($existing["messaging"])
  MESSAGING_CONTENT_DELETION_KEY  = Get-Or-NewKey "MESSAGING_CONTENT_DELETION_KEY" @($existing["messaging"])
  MESSAGING_RETENTION_KEY         = Get-Or-NewKey "MESSAGING_RETENTION_KEY" @($existing["messaging"])
  # GLITCH Assistant replies (AI-3): only Q&A holds it, never the read key.
  MESSAGING_BOT_KEY               = Get-Or-NewKey "MESSAGING_BOT_KEY" @($existing["messaging"], $existing["qa"])
  # Lens channel files (AI-9): attachment list + CLEAN presign, Lens only.
  MESSAGING_LENS_KEY              = Get-Or-NewKey "MESSAGING_LENS_KEY" @($existing["messaging"], $existing["lens"])
  # AI Moderation (AI-1): files AI reports and hides messages; Moderation only.
  MESSAGING_MODERATION_KEY        = Get-Or-NewKey "MESSAGING_MODERATION_KEY" @($existing["messaging"], $existing["moderation"])
  SUBSCRIPTION_INTERNAL_API_KEY   = Get-Or-NewKey "SUBSCRIPTION_INTERNAL_API_KEY" @($existing["subscription"])
  SUBSCRIPTION_QUOTA_KEY          = Get-Or-NewKey "SUBSCRIPTION_QUOTA_KEY" @($existing["subscription"])
  # Payment Service → Subscription callback (GL-ADR-059), its own caller class.
  SUBSCRIPTION_PAYMENT_EVENTS_KEY = Get-Or-NewKey "SUBSCRIPTION_PAYMENT_EVENTS_KEY" @($existing["subscription"], $existing["payment"])
  # Payments (GL-ADR-028): card fingerprint HMAC key and the local PayOS mock's merchant keys.
  PAYMENT_CARD_FINGERPRINT_KEY    = Get-Or-NewKey "PAYMENT_CARD_FINGERPRINT_KEY" @($existing["payment"], $existing["subscription"])
  PAYOS_API_KEY                   = Get-Or-NewKey "PAYOS_API_KEY" @($existing["subscription"])
  PAYOS_CHECKSUM_KEY              = Get-Or-NewKey "PAYOS_CHECKSUM_KEY" @($existing["subscription"])
  # Search (GL-ADR-029): internal key for QA/Catch-up/BFF callers.
  SEARCH_INTERNAL_API_KEY         = Get-Or-NewKey "SEARCH_INTERNAL_API_KEY" @($existing["search"])
  # Lens chunks for Search (AI-9): only Search holds it.
  LENS_INTERNAL_API_KEY           = Get-Or-NewKey "LENS_INTERNAL_API_KEY" @($existing["lens"], $existing["search"])
  # LiveKit (GL-ADR-032): one secret shared by the SFU container and Media Control.
  LIVEKIT_API_SECRET              = Get-Or-NewKey "LIVEKIT_API_SECRET" @($existing["media"], (Read-DotEnv (Join-Path $root "deploy\docker\.env")))
  # Media internal reads (GL-ADR-036): Cosmetics asks who is in which voice room.
  MEDIA_INTERNAL_API_KEY          = Get-Or-NewKey "MEDIA_INTERNAL_API_KEY" @($existing["media"], $existing["cosmetics"], $existing["interpreter"], $existing["voice-memory"])
  # GLINT & LIVE (GL-ADR-038/040/042): each new service's own internal key.
  PUBLISHING_INTERNAL_API_KEY     = Get-Or-NewKey "PUBLISHING_INTERNAL_API_KEY" @($existing["publishing"])
  BROADCAST_INTERNAL_API_KEY      = Get-Or-NewKey "BROADCAST_INTERNAL_API_KEY" @($existing["broadcast"], $existing["commerce"])
  # Realtime /internal/v1/stats (operators only, never through Traefik).
  REALTIME_INTERNAL_API_KEY       = Get-Or-NewKey "REALTIME_INTERNAL_API_KEY" @($existing["realtime"])
  COMMERCE_INTERNAL_API_KEY       = Get-Or-NewKey "COMMERCE_INTERNAL_API_KEY" @($existing["commerce"])
  COSMETICS_INTERNAL_API_KEY      = Get-Or-NewKey "COSMETICS_INTERNAL_API_KEY" @($existing["cosmetics"], $existing["commerce"])
  # Payment Service (GL-ADR-053): owners (Commerce) call it with this key.
  PAYMENT_INTERNAL_API_KEY        = Get-Or-NewKey "PAYMENT_INTERNAL_API_KEY" @($existing["payment"], $existing["commerce"])
  # GLITCH Live (GL-ADR-040/041): signs playback grants and live-lane tickets;
  # shared by Broadcast Control (issues) and the Realtime live lane (verifies).
  LIVE_GRANT_SECRET               = Get-Or-NewKey "LIVE_GRANT_SECRET" @($existing["broadcast"], $existing["realtime"])
}

# Elasticsearch password: shared by Compose (deploy/docker/.env) and Search.
$dockerEnvPath = Join-Path $root "deploy\docker\.env"
$dockerEnv = Read-DotEnv $dockerEnvPath
$esPw = $null
foreach ($src in @(@{ v = $dockerEnv["ELASTIC_PASSWORD"] }, @{ v = $existing["search"]["ES_PASSWORD"] })) {
  if (-not (Test-Placeholder $src.v)) { $esPw = $src.v; break }
}
if (-not $esPw) { $esPw = (New-InternalKey).Substring(0, 32) }

$cache = "127.0.0.1:7001,127.0.0.1:7002,127.0.0.1:7003,127.0.0.1:7004,127.0.0.1:7005,127.0.0.1:7006"
$common = @{
  AUTH_ISSUER = $issuer; AUTH_CLIENT_ID = $clientId; JWKS_URL = $jwks
  IDENTITY_INTERNAL_URL = "http://127.0.0.1:8081"; COMMUNITY_INTERNAL_URL = "http://127.0.0.1:8082"
  IDENTITY_INTERNAL_API_KEY = $keys.IDENTITY_INTERNAL_API_KEY; COMMUNITY_INTERNAL_API_KEY = $keys.COMMUNITY_INTERNAL_API_KEY
  REDIS_URL = "redis://127.0.0.1:6379"
  CACHE_REDIS_ADDRS = $cache; CACHE_REDIS_HOST_REMAP = "1"
  IDENTITY_GRPC_ADDR = "127.0.0.1:9081"; COMMUNITY_GRPC_ADDR = "127.0.0.1:9082"
}
$sns = @{
  SNS_ENDPOINT = "http://127.0.0.1:4566"; SNS_REGION = "ap-southeast-1"
  SNS_TOPIC_ARN = "arn:aws:sns:ap-southeast-1:000000000000:glitch-local-domain-events"
  SNS_ACCESS_KEY_ID = "test"; SNS_SECRET_ACCESS_KEY = "test"
}
# LocalStack SQS for the account erasure saga consumers (queue per service).
function Get-SqsEnv([string]$Queue, [string]$UrlKey = "SQS_QUEUE_URL") {
  return @{
    SQS_ENDPOINT = "http://127.0.0.1:4566"; SQS_REGION = "ap-southeast-1"
    $UrlKey = "http://127.0.0.1:4566/000000000000/glitch-local-$Queue"
    SQS_ACCESS_KEY_ID = "test"; SQS_SECRET_ACCESS_KEY = "test"
  }
}

# Host port of the compose Postgres (POSTGRES_PORT may move it off 5432 when
# another local Postgres owns that port).
$pgPort = "5432"
try {
  $mapped = (docker port glitch-postgres 5432/tcp 2>$null | Select-Object -First 1)
  if ($mapped -match ':(\d+)$') { $pgPort = $Matches[1] }
} catch { }
if ($PostgresPort) {
  if ($PostgresPort -notmatch '^\d{4,5}$') { throw "PostgresPort must be a port number." }
  # An explicit port wins (the container may be stopped because its old port is taken).
  $pgPort = $PostgresPort
  Set-DotEnv $dockerEnvPath @{ POSTGRES_PORT = $PostgresPort } "deploy/docker"
}
# Object storage (S3_MODE, libs/go/platform/s3conn). Real S3 takes credentials
# from the AWS profile only; LocalStack keeps its dummy keys. Bucket roles:
# public (avatars, community assets, cosmetics, Glint renditions), private
# (message attachments, stickers), ingest (unscanned Glint uploads).
if (-not $Storage) { $Storage = $idEnv["S3_MODE"] }
if (-not $Storage) { $Storage = "localstack" }
if ($Storage -notin @("localstack", "aws")) { throw "S3_MODE in identity's env must be localstack or aws." }
if (-not $AwsProfile) { $AwsProfile = $idEnv["S3_AWS_PROFILE"] }
if ($Storage -eq "aws" -and -not $AwsProfile) { throw "-Storage aws needs -AwsProfile <aws-cli-profile>." }
function Get-S3Env([string]$Role) {
  if ($Storage -eq "aws") {
    return @{
      S3_MODE = "aws"; S3_AWS_PROFILE = $AwsProfile; S3_REGION = $S3Region; S3_BUCKET = "$S3BucketPrefix-$Role"
      S3_ENDPOINT = ""; S3_PRESIGN_ENDPOINT = ""; S3_ACCESS_KEY_ID = ""; S3_SECRET_ACCESS_KEY = ""
    }
  }
  return @{
    S3_MODE = "localstack"; S3_AWS_PROFILE = ""; S3_REGION = "ap-southeast-1"; S3_BUCKET = "glitch-local-assets"
    S3_ENDPOINT = "http://127.0.0.1:4566"; S3_PRESIGN_ENDPOINT = "http://localhost:4566"
    S3_ACCESS_KEY_ID = "test"; S3_SECRET_ACCESS_KEY = "test"
  }
}
Write-Host "Object storage: $Storage"

Write-Host "Updating local env files (values are never printed):"
$idVals = @{
  IDENTITY_INTERNAL_API_KEY = $keys.IDENTITY_INTERNAL_API_KEY; GRPC_PORT = "9081"
  CACHE_REDIS_ADDRS = $cache; CACHE_REDIS_HOST_REMAP = "1"; REDIS_URL = "redis://127.0.0.1:6379"
  # Deletion guard (#61) and the erasure saga (outbox-relay, deletion-worker).
  COMMUNITY_INTERNAL_URL = "http://127.0.0.1:8082"; COMMUNITY_INTERNAL_API_KEY = $keys.COMMUNITY_INTERNAL_API_KEY
}
foreach ($k in $sns.Keys) { $idVals[$k] = $sns[$k] }
$idSqs = Get-SqsEnv "identity"
foreach ($k in $idSqs.Keys) { $idVals[$k] = $idSqs[$k] }
$s3 = Get-S3Env "public"; foreach ($k in $s3.Keys) { $idVals[$k] = $s3[$k] }
# Identity's DB URLs are owner-maintained (they carry the role password):
# only their host port follows the compose Postgres, nothing else changes.
foreach ($k in @("DATABASE_URL", "MIGRATION_DATABASE_URL")) {
  $u = $idEnv[$k]
  if ($u -and -not (Test-Placeholder $u)) {
    $moved = $u -replace '@(127\.0\.0\.1|localhost):\d+/', ('@$1:' + $pgPort + '/')
    if ($moved -ne $u) { $idVals[$k] = $moved }
  }
}
$idVals["AUTH_ISSUER"] = $issuer; $idVals["AUTH_CLIENT_ID"] = $clientId
$idVals["AUTH_SIGNING_KEY_FILE"] = $signingKey
$idVals["AUTH_OPS_ISSUER"] = $opsIssuer
$idVals["AUTH_OPS_SIGNING_KEY_FILE"] = $opsSigningKey
$idVals["AUTH_OPS_MFA_KEY_FILE"] = $opsMfaKey
$idVals["OPS_BFF_KEY"] = Get-Or-NewKey "OPS_BFF_KEY" @($idEnv)
# One key per service that checks operators with Identity (GL-ADR-068).
$opsKeys = @{}
foreach ($n in @("payment", "commerce", "subscription", "community", "messaging", "broadcast", "media", "publishing", "cosmetics", "search", "qa", "catchup", "interpreter", "voice-memory", "lens", "moderation")) {
  $opsKeys[$n] = Get-Or-NewKey "OPS_SERVICE_KEY" @($existing[$n])
}
$idVals["OPS_SERVICE_KEYS"] = (($opsKeys.Keys | Sort-Object) | ForEach-Object { "$($_):$($opsKeys[$_])" }) -join ","
if (Test-Placeholder $idEnv["SMTP_ADDR"]) { $idVals["SMTP_ADDR"] = "localhost:1025"; $idVals["SMTP_FROM"] = "GLITCH <no-reply@glitch.local>" }
if (Test-Placeholder $idEnv["WEB_BASE_URL"]) { $idVals["WEB_BASE_URL"] = "http://localhost:3000" }
Set-DotEnv $identityEnvPath $idVals "identity"

# gateway-auth in Compose verifies Identity tokens; the old fixture mode is gone (GL-ADR-065).
Set-DotEnv $dockerEnvPath @{
  ELASTIC_PASSWORD = $esPw; LIVEKIT_API_SECRET = $keys.LIVEKIT_API_SECRET
  AUTH_MODE = "jwks"; AUTH_ISSUER = $issuer; AUTH_CLIENT_ID = $clientId
  JWKS_URL = "http://host.docker.internal:8081/.well-known/jwks.json"
  # 8088 is the Q&A service (AI-3); the Traefik dashboard moved to 8079.
  TRAEFIK_DASHBOARD_PORT = "8079"
} "deploy/docker"

foreach ($n in @("community", "messaging", "notification", "realtime", "subscription", "search", "media", "cosmetics", "publishing", "broadcast", "commerce", "payment", "interpreter", "voice-memory", "qa", "catchup", "lens", "moderation")) {
  $dir = & $svcDir $n
  $envPath = Join-Path $dir ".env"
  if (-not (Test-Path -LiteralPath $envPath)) {
    Copy-Item -LiteralPath (Join-Path $dir ".env.example") -Destination $envPath
    Write-Host "  $n : created .env from .env.example"
  }
  $v = @{}
  foreach ($k in $common.Keys) { $v[$k] = $common[$k] }
  if ($n -ne "realtime") {
    $v["DATABASE_URL"] = "postgres://$($n)_app:$($dbPwEnc)@127.0.0.1:$($pgPort)/glitch?sslmode=disable&search_path=$n"
    $v["MIGRATION_DATABASE_URL"] = "postgres://$($n)_migrate:$($dbPwEnc)@127.0.0.1:$($pgPort)/glitch?sslmode=disable&search_path=$n"
  }
  switch ($n) {
    "community" {
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }; $v["GRPC_PORT"] = "9082"; $v.Remove("COMMUNITY_GRPC_ADDR")
      $s3 = Get-S3Env "public"; foreach ($k in $s3.Keys) { $v[$k] = $s3[$k] }
      # Plan limits (Subscription #13) for creates and member_limit sync.
      $v["SUBSCRIPTION_INTERNAL_URL"] = "http://127.0.0.1:8086"; $v["SUBSCRIPTION_INTERNAL_API_KEY"] = $keys.SUBSCRIPTION_INTERNAL_API_KEY
      $q = Get-SqsEnv "community"; foreach ($k in $q.Keys) { $v[$k] = $q[$k] }
    }
    "messaging" {
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
      # Attachments (incl. DMs) and stickers: private bucket, presigned GET after authz.
      $s3 = Get-S3Env "private"; foreach ($k in $s3.Keys) { $v[$k] = $s3[$k] }
      # Stickers live in the public bucket and are served by CloudFront.
      if ($Storage -ne "aws") { $v["STICKER_PUBLIC_BASE_URL"] = "" }
      elseif ($PublicCdnUrl) {
        if ($PublicCdnUrl -notmatch '^https://[a-z0-9.-]+/?$') { throw "-PublicCdnUrl must look like https://dxxxx.cloudfront.net" }
        $v["STICKER_PUBLIC_BASE_URL"] = $PublicCdnUrl.TrimEnd("/")
      }
      foreach ($k in @("MESSAGING_INTERNAL_API_KEY", "MESSAGING_CONTENT_DELETION_KEY", "MESSAGING_RETENTION_KEY", "MESSAGING_BOT_KEY", "MESSAGING_LENS_KEY", "MESSAGING_MODERATION_KEY")) { $v[$k] = $keys[$k] }
      $q = Get-SqsEnv "messaging" "ERASURE_SQS_QUEUE_URL"; foreach ($k in $q.Keys) { $v[$k] = $q[$k] }
      # Upload plan limits (#13) and monthly storage quota (#14–#16).
      $v["SUBSCRIPTION_INTERNAL_URL"] = "http://127.0.0.1:8086"; $v["SUBSCRIPTION_INTERNAL_API_KEY"] = $keys.SUBSCRIPTION_INTERNAL_API_KEY
      $v["SUBSCRIPTION_QUOTA_KEY"] = $keys.SUBSCRIPTION_QUOTA_KEY
    }
    "subscription" {
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
      foreach ($k in @("SUBSCRIPTION_INTERNAL_API_KEY", "SUBSCRIPTION_QUOTA_KEY")) { $v[$k] = $keys[$k] }
      # Invoices are paid through the Payment Service (GL-ADR-059): no PayOS
      # keys or card vault here any more; Payment calls back with its own key.
      foreach ($k in @("PAYOS_BASE_URL", "PAYOS_CLIENT_ID", "PAYOS_API_KEY", "PAYOS_CHECKSUM_KEY", "PAYMENT_CARD_FINGERPRINT_KEY")) { $v.Remove($k) }
      $v["PAYMENT_INTERNAL_URL"] = "http://127.0.0.1:8096"; $v["PAYMENT_INTERNAL_API_KEY"] = $keys.PAYMENT_INTERNAL_API_KEY
      $v["SUBSCRIPTION_PAYMENT_EVENTS_KEY"] = $keys.SUBSCRIPTION_PAYMENT_EVENTS_KEY
      $v["PAYMENT_RETURN_URL"] = "http://localhost:3000/app/billing/return"
      $q = Get-SqsEnv "subscription"; foreach ($k in $q.Keys) { $v[$k] = $q[$k] }
    }
    "notification" {
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
      $v["SQS_ENDPOINT"] = "http://127.0.0.1:4566"; $v["SQS_REGION"] = "ap-southeast-1"
      $v["SQS_QUEUE_URL"] = "http://127.0.0.1:4566/000000000000/glitch-local-notification"
      $v["SQS_ACCESS_KEY_ID"] = "test"; $v["SQS_SECRET_ACCESS_KEY"] = "test"
    }
    "search" {
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "IDENTITY_INTERNAL_URL", "COMMUNITY_INTERNAL_URL")) { $v.Remove($k) }
      $v["PORT"] = "8090"
      $v["MESSAGING_INTERNAL_URL"] = "http://127.0.0.1:8083"; $v["MESSAGING_INTERNAL_API_KEY"] = $keys.MESSAGING_INTERNAL_API_KEY
      $v["SEARCH_INTERNAL_API_KEY"] = $keys.SEARCH_INTERNAL_API_KEY
      $v["ES_URL"] = "http://127.0.0.1:9200"; $v["ES_USERNAME"] = "elastic"; $v["ES_PASSWORD"] = $esPw
      $v["OLLAMA_BASE_URL"] = "http://127.0.0.1:11434"
      $q = Get-SqsEnv "search"; foreach ($k in $q.Keys) { $v[$k] = $q[$k] }
      # Lens (AI-9): lens.* on their own queue; chunks read from Lens with its key.
      $v["SQS_LENS_QUEUE_URL"] = "http://127.0.0.1:4566/000000000000/glitch-local-lens"
      $v["LENS_INTERNAL_URL"] = "http://127.0.0.1:8100"; $v["LENS_INTERNAL_API_KEY"] = $keys.LENS_INTERNAL_API_KEY
    }
    "qa" {
      # Q&A (AI-3): Messaging read key + bot key, Search retrieve, its own ES
      # index (glitch-qa-cards), Redis rt:user for private suggestions.
      # META_API_KEY is the owner's, never set here.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "IDENTITY_INTERNAL_URL", "COMMUNITY_INTERNAL_URL")) { $v.Remove($k) }
      $v["PORT"] = "8088"; $v["HTTP_BIND"] = "127.0.0.1"; $v["METRICS_PORT"] = "9188"; $v["WORKER_METRICS_PORT"] = "9288"
      $v["MESSAGING_INTERNAL_URL"] = "http://127.0.0.1:8083"; $v["MESSAGING_INTERNAL_API_KEY"] = $keys.MESSAGING_INTERNAL_API_KEY
      $v["MESSAGING_BOT_KEY"] = $keys.MESSAGING_BOT_KEY
      $v["SEARCH_INTERNAL_URL"] = "http://127.0.0.1:8090"; $v["SEARCH_INTERNAL_API_KEY"] = $keys.SEARCH_INTERNAL_API_KEY
      $v["ES_URL"] = "http://127.0.0.1:9200"; $v["ES_USERNAME"] = "elastic"; $v["ES_PASSWORD"] = $esPw
      $v["OLLAMA_BASE_URL"] = "http://127.0.0.1:11434"
    }
    "catchup" {
      # Catch-up (AI-5, no Radio): Messaging read key (range, last-seq, read
      # states #32), Community gRPC for ACL, SNS outbox (LocalStack only).
      # META_API_KEY is the owner's, never set here.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "IDENTITY_INTERNAL_URL", "COMMUNITY_INTERNAL_URL")) { $v.Remove($k) }
      $v["PORT"] = "8089"; $v["HTTP_BIND"] = "127.0.0.1"; $v["METRICS_PORT"] = "9189"; $v["WORKER_METRICS_PORT"] = "9289"
      $v["MESSAGING_INTERNAL_URL"] = "http://127.0.0.1:8083"; $v["MESSAGING_INTERNAL_API_KEY"] = $keys.MESSAGING_INTERNAL_API_KEY
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
      $v["OLLAMA_BASE_URL"] = "http://127.0.0.1:11434"
    }
    "lens" {
      # Lens (AI-9, GL-ADR-066): Messaging Lens key (attachments, CLEAN presign),
      # Community gRPC + guest-visible (HTTP), SNS outbox (LocalStack only), and
      # the key Search uses to read chunks. META_API_KEY is the owner's, never set here.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "IDENTITY_INTERNAL_URL")) { $v.Remove($k) }
      $v["PORT"] = "8100"; $v["HTTP_BIND"] = "127.0.0.1"; $v["METRICS_PORT"] = "9195"; $v["WORKER_METRICS_PORT"] = "9295"
      $v["MESSAGING_INTERNAL_URL"] = "http://127.0.0.1:8083"; $v["MESSAGING_LENS_KEY"] = $keys.MESSAGING_LENS_KEY
      $v["LENS_INTERNAL_API_KEY"] = $keys.LENS_INTERNAL_API_KEY
      # Quick Ask retrieves messages and Lens chunks through Search (one ACL).
      $v["SEARCH_INTERNAL_URL"] = "http://127.0.0.1:8090"; $v["SEARCH_INTERNAL_API_KEY"] = $keys.SEARCH_INTERNAL_API_KEY
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
      # Event-driven discovery (S1): message and channel lifecycle on its own queue.
      $v["SQS_ENDPOINT"] = "http://127.0.0.1:4566"; $v["SQS_REGION"] = "ap-southeast-1"
      $v["SQS_LENS_INGEST_QUEUE_URL"] = "http://127.0.0.1:4566/000000000000/glitch-local-lens-ingest"
      $v["SQS_ACCESS_KEY_ID"] = "test"; $v["SQS_SECRET_ACCESS_KEY"] = "test"
      $v["OLLAMA_BASE_URL"] = "http://127.0.0.1:11434"
    }
    "interpreter" {
      # Interpreter (AI-10, GL-ADR-062): Messaging + Identity on behalf of the
      # user (bearer forwarded), Media for rosters and the hidden capture token.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "COMMUNITY_INTERNAL_URL")) { $v.Remove($k) }
      $v["PORT"] = "8097"; $v["HTTP_BIND"] = "127.0.0.1"; $v["METRICS_PORT"] = "9197"; $v["WORKER_METRICS_PORT"] = "9297"
      $v["MESSAGING_INTERNAL_URL"] = "http://127.0.0.1:8083"
      $v["MEDIA_INTERNAL_URL"] = "http://127.0.0.1:8087"; $v["MEDIA_INTERNAL_API_KEY"] = $keys.MEDIA_INTERNAL_API_KEY
      $v["OLLAMA_BASE_URL"] = "http://127.0.0.1:11434"
    }
    "moderation" {
      # AI Moderation (AI-1, GL-ADR-070): local models only; files findings with Messaging.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "COMMUNITY_INTERNAL_URL")) { $v.Remove($k) }
      $v["PORT"] = "8101"; $v["HTTP_BIND"] = "127.0.0.1"; $v["METRICS_PORT"] = "9201"; $v["WORKER_METRICS_PORT"] = "9301"
      $v["MESSAGING_INTERNAL_URL"] = "http://127.0.0.1:8083"; $v["MESSAGING_MODERATION_KEY"] = $keys.MESSAGING_MODERATION_KEY
      $sqs = Get-SqsEnv "moderation"; foreach ($k in $sqs.Keys) { $v[$k] = $sqs[$k] }
      $v["OLLAMA_BASE_URL"] = "http://127.0.0.1:11434"
    }
    "voice-memory" {
      # Voice Memory (AI-11, GL-ADR-064): Media rosters + hidden capture token,
      # Identity display names, Search retrieve for connected knowledge, SNS
      # outbox (LocalStack only). META_API_KEY is the owner's, never set here.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "COMMUNITY_INTERNAL_URL")) { $v.Remove($k) }
      $v["DATABASE_URL"] = "postgres://voice_memory_app:$($dbPwEnc)@127.0.0.1:$($pgPort)/glitch?sslmode=disable&search_path=voice_memory"
      $v["MIGRATION_DATABASE_URL"] = "postgres://voice_memory_migrate:$($dbPwEnc)@127.0.0.1:$($pgPort)/glitch?sslmode=disable&search_path=voice_memory"
      $v["PORT"] = "8098"; $v["HTTP_BIND"] = "127.0.0.1"; $v["METRICS_PORT"] = "9198"; $v["WORKER_METRICS_PORT"] = "9298"
      $v["MEDIA_INTERNAL_URL"] = "http://127.0.0.1:8087"; $v["MEDIA_INTERNAL_API_KEY"] = $keys.MEDIA_INTERNAL_API_KEY
      $v["IDENTITY_INTERNAL_URL"] = "http://127.0.0.1:8081"
      $v["SEARCH_INTERNAL_URL"] = "http://127.0.0.1:8090"; $v["SEARCH_INTERNAL_API_KEY"] = $keys.SEARCH_INTERNAL_API_KEY
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
      $v["OLLAMA_BASE_URL"] = "http://127.0.0.1:11434"
    }
    "media" {
      # Media Control (GL-ADR-032): LiveKit admin API on loopback, browser
      # signaling through Traefik's RTC edge (ForwardAuth back to Media).
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "IDENTITY_GRPC_ADDR", "COMMUNITY_GRPC_ADDR")) { $v.Remove($k) }
      $v["PORT"] = "8087"; $v["HTTP_BIND"] = "127.0.0.1"
      $v["LIVEKIT_API_URL"] = "http://127.0.0.1:7880"; $v["LIVEKIT_PUBLIC_URL"] = "ws://rtc.localhost"
      $v["LIVEKIT_API_KEY"] = "glitch-local"; $v["LIVEKIT_API_SECRET"] = $keys.LIVEKIT_API_SECRET
      $v["MEDIA_INTERNAL_API_KEY"] = $keys.MEDIA_INTERNAL_API_KEY
    }
    "cosmetics" {
      # Cosmetics (GL-ADR-034): Community + Messaging internal reads for the effect triggers.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "IDENTITY_GRPC_ADDR", "COMMUNITY_GRPC_ADDR")) { $v.Remove($k) }
      $v["PORT"] = "8091"; $v["HTTP_BIND"] = "127.0.0.1"
      $v["MESSAGING_INTERNAL_URL"] = "http://127.0.0.1:8083"; $v["MESSAGING_INTERNAL_API_KEY"] = $keys.MESSAGING_INTERNAL_API_KEY
      # Designer Studio asset library (GL-ADR-035): public bucket (LocalStack: shared assets bucket).
      $s3 = Get-S3Env "public"; foreach ($k in $s3.Keys) { $v[$k] = $s3[$k] }
      # Voice-join entrance (GL-ADR-036): Media internal read.
      $v["MEDIA_INTERNAL_URL"] = "http://127.0.0.1:8087"; $v["MEDIA_INTERNAL_API_KEY"] = $keys.MEDIA_INTERNAL_API_KEY
      # Live gift effects (GL-ADR-042): Commerce reads them over /internal.
      $v["COSMETICS_INTERNAL_API_KEY"] = $keys.COSMETICS_INTERNAL_API_KEY
    }
    "publishing" {
      # Publishing (GL-ADR-038): Glints; LocalStack S3 quarantine + assets buckets, SNS events.
      # Keeps CACHE_REDIS_ADDRS: hot Glint reads go through cachex (M7).
      foreach ($k in @("IDENTITY_GRPC_ADDR", "COMMUNITY_GRPC_ADDR")) { $v.Remove($k) }
      $v["PORT"] = "8092"; $v["HTTP_BIND"] = "127.0.0.1"
      $v["PUBLISHING_INTERNAL_API_KEY"] = $keys.PUBLISHING_INTERNAL_API_KEY
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
      # Source uploads land in the ingest/quarantine bucket; renditions go to the public bucket.
      $s3 = Get-S3Env "public"; foreach ($k in $s3.Keys) { $v[$k] = $s3[$k] }
      if ($Storage -eq "aws") { $v["S3_QUARANTINE_BUCKET"] = "$S3BucketPrefix-ingest" } else { $v["S3_QUARANTINE_BUCKET"] = "glitch-local-uploads" }
    }
    "broadcast" {
      # Broadcast Control (GL-ADR-040): Media stage, LiveKit Egress, MediaMTX auth callback.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "IDENTITY_GRPC_ADDR", "COMMUNITY_GRPC_ADDR")) { $v.Remove($k) }
      $v["PORT"] = "8093"; $v["HTTP_BIND"] = "127.0.0.1"
      $v["BROADCAST_INTERNAL_API_KEY"] = $keys.BROADCAST_INTERNAL_API_KEY
      $v["MEDIA_INTERNAL_URL"] = "http://127.0.0.1:8087"; $v["MEDIA_INTERNAL_API_KEY"] = $keys.MEDIA_INTERNAL_API_KEY
      $v["LIVEKIT_API_URL"] = "http://127.0.0.1:7880"; $v["LIVEKIT_API_KEY"] = "glitch-local"; $v["LIVEKIT_API_SECRET"] = $keys.LIVEKIT_API_SECRET
      $v["LIVE_GRANT_SECRET"] = $keys.LIVE_GRANT_SECRET; $v["REDIS_LIVE_URL"] = "redis://127.0.0.1:6380/0"
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
    }
    "commerce" {
      # Commerce (GL-ADR-042): Flares simulator; asks Broadcast Control who may receive gifts.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "IDENTITY_GRPC_ADDR", "COMMUNITY_GRPC_ADDR")) { $v.Remove($k) }
      $v["PORT"] = "8094"; $v["HTTP_BIND"] = "127.0.0.1"
      $v["COMMERCE_INTERNAL_API_KEY"] = $keys.COMMERCE_INTERNAL_API_KEY
      $v["BROADCAST_INTERNAL_URL"] = "http://127.0.0.1:8093"; $v["BROADCAST_INTERNAL_API_KEY"] = $keys.BROADCAST_INTERNAL_API_KEY
      # Gift effects are Cosmetics GIFT_EFFECT items (pinned by revision); gift frames go to the live lane Redis.
      $v["COSMETICS_INTERNAL_URL"] = "http://127.0.0.1:8091"; $v["COSMETICS_INTERNAL_API_KEY"] = $keys.COSMETICS_INTERNAL_API_KEY
      $v["REDIS_LIVE_URL"] = "redis://127.0.0.1:6380/0"
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
      # Coin top-ups (GL-ADR-043): the same local PayOS mock as Subscription (merchant keys shared).
      $com = $existing["commerce"]
      if (-not $com.ContainsKey("PAYOS_BASE_URL") -or (Test-Placeholder $com["PAYOS_BASE_URL"]) -or $com["PAYOS_BASE_URL"] -like "http://127.0.0.1:*") {
        $v["PAYOS_BASE_URL"] = "http://127.0.0.1:8099"; $v["PAYOS_CLIENT_ID"] = "glitch-local-mock"
        $v["PAYOS_API_KEY"] = $keys.PAYOS_API_KEY; $v["PAYOS_CHECKSUM_KEY"] = $keys.PAYOS_CHECKSUM_KEY
      }
      $v["TOPUP_RETURN_URL"] = "http://localhost:3000/app/wallet/topup/return"
      # Payments go through the Payment Service (GL-ADR-053).
      $v["PAYMENT_INTERNAL_URL"] = "http://127.0.0.1:8096"; $v["PAYMENT_INTERNAL_API_KEY"] = $keys.PAYMENT_INTERNAL_API_KEY
    }
    "payment" {
      # Payment Service (GL-ADR-053): intents, card simulator, PayOS (local mock), owner callbacks.
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP", "IDENTITY_GRPC_ADDR", "COMMUNITY_GRPC_ADDR", "REDIS_URL")) { $v.Remove($k) }
      $v["PORT"] = "8096"; $v["HTTP_BIND"] = "127.0.0.1"
      $v["PAYMENT_INTERNAL_API_KEY"] = $keys.PAYMENT_INTERNAL_API_KEY
      $v["PAYOS_BASE_URL"] = "http://127.0.0.1:8099"; $v["PAYOS_CLIENT_ID"] = "glitch-local-mock"
      $v["PAYOS_API_KEY"] = $keys.PAYOS_API_KEY; $v["PAYOS_CHECKSUM_KEY"] = $keys.PAYOS_CHECKSUM_KEY
      $v["COMMERCE_CALLBACK_URL"] = "http://127.0.0.1:8094/internal/v1/payment-events"
      $v["COMMERCE_INTERNAL_API_KEY"] = $keys.COMMERCE_INTERNAL_API_KEY
      # Subscription is an owner too (GL-ADR-059); the mock's webhooks land on Payment (GL-ADR-058).
      $v["SUBSCRIPTION_CALLBACK_URL"] = "http://127.0.0.1:8086/internal/v1/payment-events"
      $v["SUBSCRIPTION_PAYMENT_EVENTS_KEY"] = $keys.SUBSCRIPTION_PAYMENT_EVENTS_KEY
      $v["PAYOS_MOCK_WEBHOOK_URL"] = "http://127.0.0.1:8096/v1/webhooks/payos"
      # payment.* also go to the domain-events topic for Notification (GL-ADR-058).
      foreach ($k in $sns.Keys) { $v[$k] = $sns[$k] }
      # The card vault lives here now (GL-ADR-059).
      $v["PAYMENT_CARD_FINGERPRINT_KEY"] = $keys.PAYMENT_CARD_FINGERPRINT_KEY
    }
    "realtime" {
      $v["WS_PUBLIC_URL"] = "ws://127.0.0.1:8084/ws"; $v["WS_ALLOWED_ORIGINS"] = "localhost:3000"
      $v["REALTIME_INTERNAL_API_KEY"] = $keys.REALTIME_INTERNAL_API_KEY
      # Live lane (GL-ADR-041, cmd/live on :8095): verifies Broadcast's tickets, own Redis.
      $v["LIVE_GRANT_SECRET"] = $keys.LIVE_GRANT_SECRET; $v["REDIS_LIVE_URL"] = "redis://127.0.0.1:6380/0"; $v["LIVE_PORT"] = "8095"
      foreach ($k in @("CACHE_REDIS_ADDRS", "CACHE_REDIS_HOST_REMAP")) { $v.Remove($k) }
    }
  }
  if ($opsKeys.ContainsKey($n)) {
    $v["AUTH_OPS_ISSUER"] = $opsIssuer; $v["OPS_IDENTITY_URL"] = "http://127.0.0.1:8081"; $v["OPS_SERVICE_KEY"] = $opsKeys[$n]
  }
  Set-DotEnv $envPath $v $n
}

# Operations Center (GL-ADR-068): only its BFF holds the key Identity asks for.
$opsEnv = Join-Path $root "apps\ops\.env.local"
if (-not (Test-Path -LiteralPath $opsEnv)) {
  Copy-Item -LiteralPath (Join-Path $root "apps\ops\.env.example") -Destination $opsEnv
  Write-Host "  ops : created .env.local from .env.example"
}
Set-DotEnv $opsEnv @{ OPS_ENV = "LOCAL"; OPS_BFF_KEY = $idVals["OPS_BFF_KEY"] } "ops"

$webEnv = Join-Path $root "apps\web\.env.local"
if (-not (Test-Path -LiteralPath $webEnv)) {
  Copy-Item -LiteralPath (Join-Path $root "apps\web\.env.example") -Destination $webEnv
  Write-Host "  web : created .env.local from .env.example (set NEXTAUTH_SECRET yourself)"
}
Set-DotEnv $webEnv @{
  IDENTITY_INTERNAL_URL = "http://127.0.0.1:8081"; COMMUNITY_INTERNAL_URL = "http://127.0.0.1:8082"
  MESSAGING_INTERNAL_URL = "http://127.0.0.1:8083"; REALTIME_INTERNAL_URL = "http://127.0.0.1:8084"
  NOTIFICATION_INTERNAL_URL = "http://127.0.0.1:8085"; SUBSCRIPTION_INTERNAL_URL = "http://127.0.0.1:8086"
  SEARCH_INTERNAL_URL = "http://127.0.0.1:8090"; MEDIA_INTERNAL_URL = "http://127.0.0.1:8087"
  COSMETICS_INTERNAL_URL = "http://127.0.0.1:8091"
  PUBLISHING_INTERNAL_URL = "http://127.0.0.1:8092"; BROADCAST_INTERNAL_URL = "http://127.0.0.1:8093"
  COMMERCE_INTERNAL_URL = "http://127.0.0.1:8094"; INTERPRETER_INTERNAL_URL = "http://127.0.0.1:8097"; VOICE_MEMORY_INTERNAL_URL = "http://127.0.0.1:8098"; QA_INTERNAL_URL = "http://127.0.0.1:8088"; CATCHUP_INTERNAL_URL = "http://127.0.0.1:8089"; LENS_INTERNAL_URL = "http://127.0.0.1:8100"; MODERATION_INTERNAL_URL = "http://127.0.0.1:8101"
  NEXT_PUBLIC_REALTIME_WS_URL = "ws://127.0.0.1:8084/ws"; NEXT_PUBLIC_LIVE_BOARD_WS_URL = "ws://127.0.0.1:8095/live/board"
  IDENTITY_INTERNAL_KEY = $keys.IDENTITY_INTERNAL_API_KEY
  NEXT_PUBLIC_COMMUNITY_DATA_SOURCE = "live"; NEXT_PUBLIC_MESSAGING_DATA_SOURCE = "live"
  NEXT_PUBLIC_IDENTITY_PROFILE_MODE = "live"
  CACHE_REDIS_ADDRS = $cache; CACHE_REDIS_HOST_REMAP = "1"
  IDENTITY_PUBLIC_URL = "http://localhost:8081"
} "web"
Write-Host "Done. Next: pnpm services:db-ensure ; pnpm services:migrate ; pnpm search:es-init ; pnpm services:run ; pnpm --filter web dev"
# Success: do not leak the exit code of a probe command run above (dev-up reads it).
exit 0
