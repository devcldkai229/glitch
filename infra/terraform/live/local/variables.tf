variable "aws_region" {
  description = "Region label used by LocalStack and Commander. This does not select a real AWS region."
  type        = string
  default     = "ap-southeast-1"
}

variable "localstack_endpoint" {
  description = "LocalStack edge endpoint reachable from Terraform on the host."
  type        = string
  default     = "http://localhost:4566"

  validation {
    condition     = can(regex("^https?://(localhost|127\\.0\\.0\\.1)(:[0-9]+)?$", var.localstack_endpoint))
    error_message = "localstack_endpoint must target localhost or 127.0.0.1."
  }
}

variable "sns_topic_name" {
  description = "Local SNS topic for domain and integration events."
  type        = string
  default     = "glitch-local-domain-events"
}

variable "consumer_queues" {
  description = "Local consumer key to SQS queue name. A DLQ is created for every queue."
  type        = map(string)
  default = {
    realtime     = "glitch-local-realtime"
    search       = "glitch-local-search"
    moderation   = "glitch-local-moderation"
    notification = "glitch-local-notification"
    # Home & Discover read models (GL-ADR-033). The bootstrap script also sets
    # its event_type filter; without one the consumer ignores other events.
    community_discovery = "glitch-local-community-discovery"
  }
}

variable "uploads_bucket_name" {
  description = "Private local S3 bucket for attachments and media uploads."
  type        = string
  default     = "glitch-local-uploads"
}

variable "assets_bucket_name" {
  description = "Private local S3 bucket for avatars and application assets."
  type        = string
  default     = "glitch-local-assets"
}
