output "environment" {
  description = "Confirmed environment label."
  value       = var.environment
}

output "localstack_endpoint_host" {
  description = "LocalStack endpoint for host processes (Terraform, Commander, browser)."
  value       = var.localstack_endpoint
}

output "localstack_endpoint_docker" {
  description = "LocalStack endpoint for containers on the glitch Compose network."
  value       = "http://localstack:4566"
}

output "cognito_user_pool_id" {
  description = "LocalStack Cognito User Pool ID."
  value       = module.cognito.user_pool_id
}

output "cognito_client_id" {
  description = "LocalStack Cognito App Client ID."
  value       = module.cognito.client_id
}

output "cognito_issuer_host" {
  description = "Issuer URL using localhost (host / gateway-auth on host)."
  value       = "${var.localstack_endpoint}/${module.cognito.user_pool_id}"
}

output "cognito_jwks_url_host" {
  description = "JWKS URL via localhost (LocalStack Cognito support is partial)."
  value       = "${var.localstack_endpoint}/${module.cognito.user_pool_id}/.well-known/jwks.json"
}

output "sns_domain_events_arn" {
  description = "SNS domain events topic ARN."
  value       = module.messaging.domain_events_topic_arn
}

output "sqs_queue_urls" {
  description = "Consumer SQS queue URLs (main)."
  value       = module.messaging.queue_urls
}

output "sqs_dlq_urls" {
  description = "Consumer DLQ URLs."
  value       = module.messaging.dlq_urls
}

output "s3_uploads_bucket" {
  description = "Private uploads bucket name."
  value       = module.storage.uploads_bucket_name
}

output "s3_assets_bucket" {
  description = "Private assets / avatars bucket name."
  value       = module.storage.assets_bucket_name
}

output "lifecycle_protection_note" {
  description = "Reminder: Cognito and S3 have prevent_destroy = true."
  value       = "Cognito User Pool/Client and S3 buckets refuse terraform destroy until lifecycle.prevent_destroy is removed intentionally."
}
