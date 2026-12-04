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
# Feature flags — default Cognito-only apply (messaging/storage off).
# ---------------------------------------------------------------------------

variable "enable_cognito" {
  description = "Provision Cognito User Pool + App Client (+ optional Google IdP / Hosted UI)."
  type        = bool
  default     = true
}

variable "cognito_deletion_protection" {
  description = "Keep true. GL-ADR-071 retirement: apply once with false, then set enable_cognito = false and apply again."
  type        = bool
  default     = true
}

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
# Cognito
# ---------------------------------------------------------------------------

variable "user_pool_name" {
  description = "Cognito User Pool name."
  type        = string
  default     = "glitch-dev-users"
}

variable "client_name" {
  description = "Cognito App Client name."
  type        = string
  default     = "glitch-web-dev"
}

variable "enable_hosted_ui_domain" {
  description = "Create Cognito prefix domain for Hosted UI (required for Google federation)."
  type        = bool
  default     = true
}

variable "domain_prefix" {
  description = "Cognito prefix domain (globally unique). Required when Hosted UI is enabled."
  type        = string
  default     = "glitch-dev-auth"

  validation {
    condition     = !var.enable_hosted_ui_domain || (length(var.domain_prefix) >= 1 && length(var.domain_prefix) <= 63)
    error_message = "domain_prefix is required (1–63 chars) when enable_hosted_ui_domain is true."
  }
}

variable "enable_google_idp" {
  description = "Register Google as a federated IdP (email/password COGNITO remains enabled)."
  type        = bool
  default     = true
}

variable "google_client_id" {
  description = "Google OAuth Client ID. Placeholder default is for validate only — replace before apply."
  type        = string
  default     = "REPLACE_WITH_GOOGLE_CLIENT_ID"
  sensitive   = true
}

variable "google_client_secret" {
  description = "Google OAuth Client Secret. Stored in Terraform state when Google IdP is enabled. Do not commit real values."
  type        = string
  default     = "REPLACE_WITH_GOOGLE_CLIENT_SECRET"
  sensitive   = true
}

variable "callback_urls" {
  description = "OAuth callback URLs when Hosted UI is enabled."
  type        = list(string)
  default     = ["http://localhost:3000/api/auth/callback/cognito"]
}

variable "logout_urls" {
  description = "OAuth logout URLs when Hosted UI is enabled."
  type        = list(string)
  default     = ["http://localhost:3000"]
}

variable "enable_user_password_auth" {
  description = "Allow USER_PASSWORD_AUTH for Identity POST /auth/login (custom UI). Default false until approved apply; see terraform.tfvars.example (PLAN_ONLY)."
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
