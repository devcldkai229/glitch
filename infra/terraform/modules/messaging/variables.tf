variable "topic_name" {
  description = "SNS topic name for domain/integration events."
  type        = string

  validation {
    condition     = can(regex("^[a-zA-Z0-9_-]+$", var.topic_name))
    error_message = "topic_name must be alphanumeric, underscore, or hyphen."
  }
}

variable "environment" {
  description = "Deployment environment label (local emulator or AWS dev)."
  type        = string

  validation {
    condition     = contains(["local", "dev"], var.environment)
    error_message = "messaging module environment must be \"local\" or \"dev\"."
  }
}

variable "queue_names" {
  description = "Map of consumer key => SQS queue name (main queues; DLQs are derived)."
  type        = map(string)

  validation {
    condition     = length(var.queue_names) > 0
    error_message = "At least one consumer queue is required."
  }
}

variable "visibility_timeout_seconds" {
  description = "SQS visibility timeout for main queues."
  type        = number
  default     = 30

  validation {
    condition     = var.visibility_timeout_seconds >= 0 && var.visibility_timeout_seconds <= 43200
    error_message = "visibility_timeout_seconds must be between 0 and 43200."
  }
}

variable "message_retention_seconds" {
  description = "SQS message retention for main queues."
  type        = number
  default     = 345600 # 4 days

  validation {
    condition     = var.message_retention_seconds >= 60 && var.message_retention_seconds <= 1209600
    error_message = "message_retention_seconds must be between 60 and 1209600."
  }
}

variable "max_receive_count" {
  description = "Redrive maxReceiveCount before messages go to the DLQ."
  type        = number
  default     = 5

  validation {
    condition     = var.max_receive_count >= 1 && var.max_receive_count <= 1000
    error_message = "max_receive_count must be between 1 and 1000."
  }
}

variable "tags" {
  description = "Additional resource tags."
  type        = map(string)
  default     = {}
}
