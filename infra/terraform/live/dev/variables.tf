variable "environment" {
  description = "Must be \"dev\" for this Terraform root."
  type        = string
  default     = "dev"

  validation {
    condition     = var.environment == "dev"
    error_message = "live/dev only accepts environment = \"dev\"."
  }
}

variable "aws_region" {
  description = "AWS region for live/dev resources."
  type        = string
  default     = "ap-southeast-1"
}

variable "aws_profile" {
  description = "Dedicated AWS CLI profile (never \"default\", never root credentials)."
  type        = string

  validation {
    condition     = length(var.aws_profile) > 0 && var.aws_profile != "default"
    error_message = "aws_profile must be a non-empty dedicated profile, not \"default\"."
  }
}

variable "expected_account_id" {
  description = "12-digit AWS account ID that must match the profile (no default)."
  type        = string

  validation {
    condition     = can(regex("^[0-9]{12}$", var.expected_account_id))
    error_message = "expected_account_id must be exactly 12 digits."
  }
}

# ---------------------------------------------------------------------------
# Feature flags: every module is off until separately approved.
# ---------------------------------------------------------------------------

variable "enable_messaging" {
  description = "Provision SNS topic + SQS queues. Keep false until separately approved."
  type        = bool
  default     = false
}

variable "enable_storage" {
  description = "Provision S3 buckets. Keep false until separately approved."
  type        = bool
  default     = false
}

# ---------------------------------------------------------------------------
# Messaging (SNS/SQS) — only instantiated when enable_messaging=true
# ---------------------------------------------------------------------------

variable "sns_topic_name" {
  description = "SNS topic for domain/integration events."
  type        = string
  default     = "glitch-dev-domain-events"
}

variable "consumer_queues" {
  description = "Map of consumer key => SQS queue name."
  type        = map(string)
  default = {
    realtime     = "glitch-dev-realtime"
    search       = "glitch-dev-search"
    moderation   = "glitch-dev-moderation"
    notification = "glitch-dev-notification"
  }
}

# ---------------------------------------------------------------------------
# Storage (S3) — only instantiated when enable_storage=true
# ---------------------------------------------------------------------------

variable "uploads_bucket_name" {
  description = "S3 bucket for attachments / media (must be globally unique)."
  type        = string
  default     = "glitch-dev-uploads"
}

variable "assets_bucket_name" {
  description = "S3 bucket for avatars / assets (must be globally unique)."
  type        = string
  default     = "glitch-dev-assets"
}

# ---------------------------------------------------------------------------
# Object storage (three buckets + CloudFront) — only when enable_object_storage=true
# ---------------------------------------------------------------------------

variable "enable_object_storage" {
  description = "Provision the ingest/private/public buckets and the public CDN. Keep false until approved."
  type        = bool
  default     = false
}

variable "ingest_bucket_name" {
  description = "Unscanned upload bucket (globally unique)."
  type        = string
  default     = "glitch-dev-ingest"
}

variable "private_bucket_name" {
  description = "Private durable object bucket (globally unique)."
  type        = string
  default     = "glitch-dev-private"
}

variable "public_bucket_name" {
  description = "Public asset bucket behind CloudFront (globally unique)."
  type        = string
  default     = "glitch-dev-public"
}

variable "storage_cors_allowed_origins" {
  description = "Browser origins allowed to use presigned URLs."
  type        = list(string)
  default     = ["http://localhost:3000", "http://127.0.0.1:3000"]
}
