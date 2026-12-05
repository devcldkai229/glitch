output "aws_region" {
  description = "AWS region for live/dev."
  value       = var.aws_region
}

output "aws_account_id" {
  description = "AWS account ID (operational reference — treat as semi-sensitive)."
  value       = data.aws_caller_identity.current.account_id
  sensitive   = true
}

output "enable_messaging" {
  description = "Whether messaging (SNS/SQS) module was instantiated."
  value       = var.enable_messaging
}

output "enable_storage" {
  description = "Whether storage (S3) module was instantiated."
  value       = var.enable_storage
}

output "domain_events_topic_arn" {
  description = "SNS domain events topic ARN (null when messaging disabled)."
  value       = try(module.messaging[0].domain_events_topic_arn, null)
}

output "queue_urls" {
  description = "SQS queue URLs map (null when messaging disabled)."
  value       = try(module.messaging[0].queue_urls, null)
}

output "uploads_bucket_name" {
  description = "Uploads bucket name (null when storage disabled)."
  value       = try(module.storage[0].uploads_bucket_name, null)
}

output "assets_bucket_name" {
  description = "Assets bucket name (null when storage disabled)."
  value       = try(module.storage[0].assets_bucket_name, null)
}

output "object_storage_buckets" {
  description = "Object storage bucket names by role (null when disabled)."
  value       = try(module.object_storage[0].bucket_names, null)
}

output "public_cdn_domain" {
  description = "CloudFront domain for public assets (null when disabled)."
  value       = try(module.object_storage[0].public_cdn_domain, null)
}

output "protection_note" {
  description = "Deletion protection / apply-gate reminder."
  value       = "Destroy is blocked by tf-dev.ps1. Every module defaults off. Never commit tfvars or state."
}
