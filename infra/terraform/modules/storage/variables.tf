variable "uploads_bucket_name" {
  description = "S3 bucket for message attachments / media uploads (private)."
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$", var.uploads_bucket_name))
    error_message = "uploads_bucket_name must be a valid S3 bucket name."
  }
}

variable "assets_bucket_name" {
  description = "S3 bucket for user avatars / static assets (private)."
  type        = string

  validation {
    condition     = can(regex("^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$", var.assets_bucket_name))
    error_message = "assets_bucket_name must be a valid S3 bucket name."
  }
}

variable "environment" {
  description = "Deployment environment label (local emulator or AWS dev)."
  type        = string

  validation {
    condition     = contains(["local", "dev"], var.environment)
    error_message = "storage module environment must be \"local\" or \"dev\"."
  }
}

variable "enable_incomplete_multipart_lifecycle" {
  description = "Configure cleanup for incomplete multipart uploads. Disable on LocalStack versions that do not refresh this resource consistently."
  type        = bool
  default     = true
}

variable "cors_allowed_origins" {
  description = "CORS allowed origins for local browser uploads (presigned URL flows)."
  type        = list(string)
  default     = ["http://localhost:3000", "http://api.localhost", "http://localhost"]
}

variable "tags" {
  description = "Additional resource tags."
  type        = map(string)
  default     = {}
}
