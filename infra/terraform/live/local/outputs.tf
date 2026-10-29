output "localstack_endpoint" {
  description = "Endpoint for Commander/AWS CLI connections."
  value       = var.localstack_endpoint
}

output "domain_events_topic_arn" {
  description = "Local SNS domain-events topic ARN."
  value       = module.messaging.domain_events_topic_arn
}

output "queue_urls" {
  description = "Local main SQS queue URLs by consumer."
  value       = module.messaging.queue_urls
}

output "dlq_urls" {
  description = "Local SQS dead-letter queue URLs by consumer."
  value       = module.messaging.dlq_urls
}

output "uploads_bucket_name" {
  description = "Local private uploads bucket."
  value       = module.storage.uploads_bucket_name
}

output "assets_bucket_name" {
  description = "Local private assets bucket."
  value       = module.storage.assets_bucket_name
}
