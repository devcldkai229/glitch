variable "environment" {
  description = "Environment name used in tags (e.g. dev)."
  type        = string
}

variable "ingest_bucket_name" {
  description = "Bucket for unscanned browser uploads (expires)."
  type        = string
  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$", var.ingest_bucket_name))
    error_message = "ingest_bucket_name must be a valid S3 bucket name without dots."
  }
}

variable "private_bucket_name" {
  description = "Bucket for private durable objects (attachments, stickers)."
  type        = string
  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$", var.private_bucket_name))
    error_message = "private_bucket_name must be a valid S3 bucket name without dots."
  }
}

variable "public_bucket_name" {
  description = "Bucket for publicly readable assets, served through CloudFront."
  type        = string
  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$", var.public_bucket_name))
    error_message = "public_bucket_name must be a valid S3 bucket name without dots."
  }
}

variable "cors_allowed_origins" {
  description = "Browser origins allowed to PUT/GET with presigned URLs."
  type        = list(string)
  validation {
    condition     = length(var.cors_allowed_origins) > 0 && alltrue([for o in var.cors_allowed_origins : o != "*"])
    error_message = "List explicit origins; \"*\" is not allowed."
  }
}

variable "ingest_expiration_days" {
  description = "Days before unscanned ingest objects are deleted."
  type        = number
  default     = 7
}

variable "private_noncurrent_days" {
  description = "Days a replaced/deleted private object version is kept (undo window)."
  type        = number
  default     = 30
}

variable "enable_public_cdn" {
  description = "Create the CloudFront distribution + OAC for the public bucket."
  type        = bool
  default     = true
}

variable "cdn_price_class" {
  description = "CloudFront price class (PriceClass_200 includes Asia)."
  type        = string
  default     = "PriceClass_200"
}

variable "tags" {
  description = "Extra tags."
  type        = map(string)
  default     = {}
}
