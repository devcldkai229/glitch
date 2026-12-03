# Real-AWS object storage for GLITCH (three buckets, split by trust level).
#
#   ingest  — browser presigned PUT target for unscanned bytes (Glint source
#             videos today). Objects expire; never served.
#   private — durable private objects (message attachments incl. DMs,
#             stickers). Read only through short-lived presigned GET issued
#             after the owning service checks permission. Versioned.
#   public  — avatars, community icons/banners, cosmetics, Glint renditions.
#             Still Block Public Access: readers go through CloudFront with
#             Origin Access Control; the bucket is never world-readable.
#
# All buckets: BucketOwnerEnforced, SSE-S3 with bucket keys, TLS-only policy,
# CORS limited to var.cors_allowed_origins.

locals {
  common_tags = merge(
    {
      Project     = "glitch"
      Environment = var.environment
      ManagedBy   = "terraform"
      Module      = "object-storage"
    },
    var.tags,
  )

  buckets = {
    ingest  = var.ingest_bucket_name
    private = var.private_bucket_name
    public  = var.public_bucket_name
  }
}

resource "aws_s3_bucket" "this" {
  for_each = local.buckets

  bucket        = each.value
  force_destroy = false
  tags          = merge(local.common_tags, { Purpose = each.key })
}

resource "aws_s3_bucket_public_access_block" "this" {
  for_each = aws_s3_bucket.this

  bucket                  = each.value.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_ownership_controls" "this" {
  for_each = aws_s3_bucket.this

  bucket = each.value.id
  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "this" {
  for_each = aws_s3_bucket.this

  bucket = each.value.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
    bucket_key_enabled = true
  }
}

resource "aws_s3_bucket_versioning" "private" {
  bucket = aws_s3_bucket.this["private"].id
  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_cors_configuration" "this" {
  for_each = aws_s3_bucket.this

  bucket = each.value.id
  cors_rule {
    allowed_headers = ["*"]
    allowed_methods = ["GET", "PUT", "HEAD"]
    allowed_origins = var.cors_allowed_origins
    expose_headers  = ["ETag"]
    max_age_seconds = 3000
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "ingest" {
  bucket = aws_s3_bucket.this["ingest"].id

  rule {
    id     = "expire-unscanned-uploads"
    status = "Enabled"
    filter {}
    expiration {
      days = var.ingest_expiration_days
    }
    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "private" {
  bucket     = aws_s3_bucket.this["private"].id
  depends_on = [aws_s3_bucket_versioning.private]

  rule {
    id     = "noncurrent-and-multipart-cleanup"
    status = "Enabled"
    filter {}
    noncurrent_version_expiration {
      noncurrent_days = var.private_noncurrent_days
    }
    expiration {
      expired_object_delete_marker = true
    }
    abort_incomplete_multipart_upload {
      days_after_initiation = 7
    }
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "public" {
  bucket = aws_s3_bucket.this["public"].id

  rule {
    id     = "abort-incomplete-multipart"
    status = "Enabled"
    filter {}
    abort_incomplete_multipart_upload {
      days_after_initiation = 7
    }
  }
}

# ---------------------------------------------------------------------------
# CloudFront in front of the public bucket (Origin Access Control).
# ---------------------------------------------------------------------------

data "aws_cloudfront_cache_policy" "optimized" {
  count = var.enable_public_cdn ? 1 : 0
  name  = "Managed-CachingOptimized"
}

resource "aws_cloudfront_origin_access_control" "public" {
  count = var.enable_public_cdn ? 1 : 0

  name                              = "${var.public_bucket_name}-oac"
  description                       = "GLITCH public assets (${var.environment})"
  origin_access_control_origin_type = "s3"
  signing_behavior                  = "always"
  signing_protocol                  = "sigv4"
}

resource "aws_cloudfront_distribution" "public" {
  count = var.enable_public_cdn ? 1 : 0

  enabled         = true
  comment         = "GLITCH public assets (${var.environment})"
  price_class     = var.cdn_price_class
  is_ipv6_enabled = true
  http_version    = "http2and3"

  origin {
    origin_id                = "public-bucket"
    domain_name              = aws_s3_bucket.this["public"].bucket_regional_domain_name
    origin_access_control_id = aws_cloudfront_origin_access_control.public[0].id
  }

  default_cache_behavior {
    target_origin_id       = "public-bucket"
    viewer_protocol_policy = "redirect-to-https"
    allowed_methods        = ["GET", "HEAD", "OPTIONS"]
    cached_methods         = ["GET", "HEAD"]
    compress               = true
    cache_policy_id        = data.aws_cloudfront_cache_policy.optimized[0].id
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  viewer_certificate {
    cloudfront_default_certificate = true
  }

  tags = merge(local.common_tags, { Purpose = "public-cdn" })
}

# ---------------------------------------------------------------------------
# Bucket policies: TLS only everywhere; the public bucket also lets this
# CloudFront distribution (and nothing else) read objects.
# ---------------------------------------------------------------------------

data "aws_iam_policy_document" "bucket" {
  for_each = aws_s3_bucket.this

  statement {
    sid     = "DenyInsecureTransport"
    effect  = "Deny"
    actions = ["s3:*"]
    resources = [
      each.value.arn,
      "${each.value.arn}/*",
    ]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }

  dynamic "statement" {
    for_each = each.key == "public" && var.enable_public_cdn ? [1] : []
    content {
      sid       = "AllowCloudFrontRead"
      effect    = "Allow"
      actions   = ["s3:GetObject"]
      resources = ["${each.value.arn}/*"]
      principals {
        type        = "Service"
        identifiers = ["cloudfront.amazonaws.com"]
      }
      condition {
        test     = "StringEquals"
        variable = "AWS:SourceArn"
        values   = [aws_cloudfront_distribution.public[0].arn]
      }
    }
  }
}

resource "aws_s3_bucket_policy" "this" {
  for_each = aws_s3_bucket.this

  bucket = each.value.id
  policy = data.aws_iam_policy_document.bucket[each.key].json

  depends_on = [aws_s3_bucket_public_access_block.this]
}
