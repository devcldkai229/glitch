variable "user_pool_name" {
  description = "Name of the Cognito User Pool (real AWS)."
  type        = string

  validation {
    condition     = length(var.user_pool_name) >= 1 && length(var.user_pool_name) <= 128
    error_message = "user_pool_name must be 1–128 characters."
  }
}

variable "client_name" {
  description = "Name of the Cognito User Pool App Client."
  type        = string

  validation {
    condition     = length(var.client_name) >= 1 && length(var.client_name) <= 128
    error_message = "client_name must be 1–128 characters."
  }
}

variable "environment" {
  description = "Deployment environment label (must be dev for this module)."
  type        = string

  validation {
    condition     = var.environment == "dev"
    error_message = "cognito module for real AWS must use environment = \"dev\"."
  }
}

variable "user_pool_tier" {
  description = "Cognito feature plan. Only LITE is allowed without separate approval."
  type        = string
  default     = "LITE"

  validation {
    condition     = var.user_pool_tier == "LITE"
    error_message = "Only user_pool_tier = \"LITE\" is permitted without separate approval (GL-ADR-023)."
  }
}

variable "callback_urls" {
  description = "OAuth callback URLs (Hosted UI / NextAuth Cognito callback)."
  type        = list(string)
  default     = ["http://localhost:3000/api/auth/callback/cognito"]
}

variable "logout_urls" {
  description = "OAuth logout URLs."
  type        = list(string)
  default     = ["http://localhost:3000"]
}

variable "enable_hosted_ui_domain" {
  description = "Create Cognito prefix domain for Hosted UI. Required when Google IdP is enabled."
  type        = bool
  default     = false
}

variable "domain_prefix" {
  description = "Cognito prefix domain (required when enable_hosted_ui_domain is true)."
  type        = string
  default     = ""

  validation {
    condition     = !var.enable_hosted_ui_domain || (length(var.domain_prefix) >= 1 && length(var.domain_prefix) <= 63)
    error_message = "domain_prefix is required (1–63 chars) when enable_hosted_ui_domain is true."
  }
}

variable "enable_google_idp" {
  description = "Register Google as a federated identity provider (requires Hosted UI domain + Google OAuth client)."
  type        = bool
  default     = false

  validation {
    condition     = !var.enable_google_idp || var.enable_hosted_ui_domain
    error_message = "enable_google_idp requires enable_hosted_ui_domain = true."
  }
}

variable "google_client_id" {
  description = "Google OAuth 2.0 Client ID (public). Required when enable_google_idp is true."
  type        = string
  default     = ""
  sensitive   = true

  validation {
    condition     = !var.enable_google_idp || length(var.google_client_id) > 0
    error_message = "google_client_id is required when enable_google_idp is true."
  }
}

variable "google_client_secret" {
  description = "Google OAuth 2.0 Client Secret. Stored in Terraform state when Google IdP is enabled."
  type        = string
  default     = ""
  sensitive   = true

  validation {
    condition     = !var.enable_google_idp || length(var.google_client_secret) > 0
    error_message = "google_client_secret is required when enable_google_idp is true."
  }
}

variable "enable_user_password_auth" {
  description = "Allow ALLOW_USER_PASSWORD_AUTH for first-party login API. Keep false until reviewed apply; required for Identity /auth/login."
  type        = bool
  default     = false
}

variable "tags" {
  description = "Additional resource tags."
  type        = map(string)
  default     = {}
}

variable "deletion_protection" {
  description = "Cognito deletion protection. Set false only to retire the pool (GL-ADR-065), then disable the module."
  type        = bool
  default     = true
}
