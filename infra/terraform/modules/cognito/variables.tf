variable "user_pool_name" {
  description = "Name of the Cognito User Pool (LocalStack emulator)."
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
  description = "Deployment environment label (must be local for this stack)."
  type        = string

  validation {
    condition     = var.environment == "local"
    error_message = "cognito module for LocalStack must use environment = \"local\"."
  }
}

variable "tags" {
  description = "Additional resource tags."
  type        = map(string)
  default     = {}
}
