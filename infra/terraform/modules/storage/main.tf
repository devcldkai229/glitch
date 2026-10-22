# Reusable private S3 bucket module (GL-ADR-022/023).
# live/local uses it for disposable LocalStack storage; live/dev keeps it
# disabled until an independently approved real-AWS plan needs storage.
# Cognito remains separate in live/dev and is never emulated by this module.
# Buckets are NOT public by default. Presigned URLs: host uses localhost:4566; containers use localstack:4566.

locals {
  common_tags = merge(
    {
      Project     = "glitch"
      Environment = var.environment
      ManagedBy   = "terraform"
      Module      = "storage"
    },
    var.tags,
  )
}

resource "aws_s3_bucket" "uploads" {
  bucket = var.uploads_bucket_name
  tags   = merge(local.common_tags, { Purpose = "uploads" })
}

resource "aws_s3_bucket" "assets" {
  bucket = var.assets_bucket_name
  tags   = merge(local.common_tags, { Purpose = "assets" })
}

resource "aws_s3_bucket_public_access_block" "uploads" {
  bucket = aws_s3_bucket.uploads.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_public_access_block" "assets" {
  bucket = aws_s3_bucket.assets.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_ownership_controls" "uploads" {
  bucket = aws_s3_bucket.uploads.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_ownership_controls" "assets" {
  bucket = aws_s3_bucket.assets.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_cors_configuration" "uploads" {
  bucket = aws_s3_bucket.uploads.id

  cors_rule {
    allowed_headers = ["*"]
    allowed_methods = ["GET", "PUT", "HEAD"]
    allowed_origins = var.cors_allowed_origins
    expose_headers  = ["ETag"]
    max_age_seconds = 3000
  }
}

resource "aws_s3_bucket_cors_configuration" "assets" {
  bucket = aws_s3_bucket.assets.id

  cors_rule {
    allowed_headers = ["*"]
    allowed_methods = ["GET", "PUT", "HEAD"]
    allowed_origins = var.cors_allowed_origins
    expose_headers  = ["ETag"]
    max_age_seconds = 3000
  }
}

# Optional local cleanup of incomplete multipart uploads (not object data lifecycle delete).
resource "aws_s3_bucket_lifecycle_configuration" "uploads" {
  count  = var.enable_incomplete_multipart_lifecycle ? 1 : 0
  bucket = aws_s3_bucket.uploads.id

  rule {
    id     = "abort-incomplete-multipart"
    status = "Enabled"

    filter {}

    abort_incomplete_multipart_upload {
      days_after_initiation = 7
    }
  }
}
