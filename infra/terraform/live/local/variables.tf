variable "environment" {
  description = "Must be \"local\" for this Terraform root."
  type        = string
  default     = "local"

  validation {
    condition     = var.environment == "local"
    error_message = "live/local only accepts environment = \"local\"."
  }
}

variable "aws_region" {
  description = "Region label sent to LocalStack (not a real AWS region call)."
  type        = string
  default     = "ap-southeast-1"
}

variable "localstack_endpoint" {
  description = "Host-reachable LocalStack edge URL (Terraform runs on the host)."
  type        = string
  default     = "http://localhost:4566"

  validation {
    condition = anytrue([
      startswith(var.localstack_endpoint, "http://localhost:"),
      startswith(var.localstack_endpoint, "http://127.0.0.1:"),
    ])
    error_message = "localstack_endpoint must be http://localhost:<port> or http://127.0.0.1:<port>."
  }
}

variable "cognito_user_pool_name" {
  description = "LocalStack Cognito User Pool name."
  type        = string
  default     = "glitch-local"
}

variable "cognito_client_name" {
  description = "LocalStack Cognito App Client name."
  type        = string
  default     = "glitch-local-web"
}

variable "sns_topic_name" {
  description = "SNS topic for domain/integration events."
  type        = string
  default     = "glitch-domain-events"
}

variable "uploads_bucket_name" {
  description = "S3 bucket for attachments / media."
  type        = string
  default     = "glitch-local-uploads"
}

variable "assets_bucket_name" {
  description = "S3 bucket for avatars / assets."
  type        = string
  default     = "glitch-local-assets"
}

variable "consumer_queues" {
  description = "Map of consumer key => SQS queue name."
  type        = map(string)
  default = {
    realtime     = "glitch-realtime"
    search       = "glitch-search"
    moderation   = "glitch-moderation"
    notification = "glitch-notification"
  }
}
