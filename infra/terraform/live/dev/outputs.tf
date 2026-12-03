output "aws_region" {
  description = "AWS region for live/dev."
  value       = var.aws_region
}

output "aws_account_id" {
  description = "AWS account ID (operational reference — treat as semi-sensitive)."
  value       = data.aws_caller_identity.current.account_id
  sensitive   = true
}

output "enable_cognito" {
  description = "Whether Cognito module was instantiated."
  value       = var.enable_cognito
}

output "enable_messaging" {
  description = "Whether messaging (SNS/SQS) module was instantiated."
  value       = var.enable_messaging
}

output "enable_storage" {
  description = "Whether storage (S3) module was instantiated."
  value       = var.enable_storage
}

output "user_pool_id" {
  description = "Cognito User Pool ID (null when Cognito disabled)."
  value       = try(module.cognito[0].user_pool_id, null)
}

output "user_pool_arn" {
  description = "Cognito User Pool ARN (null when Cognito disabled)."
  value       = try(module.cognito[0].user_pool_arn, null)
}

output "user_pool_client_id" {
  description = "Cognito App Client ID (null when Cognito disabled)."
  value       = try(module.cognito[0].client_id, null)
}

output "issuer_url" {
  description = "OIDC issuer URL for JWT validation (null when Cognito disabled)."
  value = var.enable_cognito ? (
    "https://cognito-idp.${var.aws_region}.amazonaws.com/${module.cognito[0].user_pool_id}"
  ) : null
}

output "jwks_url" {
  description = "JWKS URL for access-token signature verification (null when Cognito disabled)."
  value = var.enable_cognito ? (
    "https://cognito-idp.${var.aws_region}.amazonaws.com/${module.cognito[0].user_pool_id}/.well-known/jwks.json"
  ) : null
}

output "cognito_domain" {
  description = "Cognito prefix domain (null when Hosted UI / Cognito disabled)."
  value       = try(module.cognito[0].domain, null)
}

output "google_idp_enabled" {
  description = "Whether Google federated IdP is configured (null when Cognito disabled)."
  value       = try(module.cognito[0].google_idp_enabled, null)
}

output "authorization_endpoint" {
  description = "Hosted UI authorize endpoint (null when domain is disabled)."
  value = try(
    module.cognito[0].domain != null
    ? "https://${module.cognito[0].domain}.auth.${var.aws_region}.amazoncognito.com/oauth2/authorize"
    : null,
    null,
  )
}

output "token_endpoint" {
  description = "Hosted UI token endpoint (null when domain is disabled)."
  value = try(
    module.cognito[0].domain != null
    ? "https://${module.cognito[0].domain}.auth.${var.aws_region}.amazoncognito.com/oauth2/token"
    : null,
    null,
  )
}

output "logout_endpoint" {
  description = "Hosted UI logout endpoint (null when domain is disabled)."
  value = try(
    module.cognito[0].domain != null
    ? "https://${module.cognito[0].domain}.auth.${var.aws_region}.amazoncognito.com/logout"
    : null,
    null,
  )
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
  value       = "Cognito has deletion_protection=ACTIVE and prevent_destroy. Destroy is blocked by tf-dev.ps1. Messaging/storage default off. Google client secret lives in Terraform state when Google IdP is enabled — do not commit tfvars with real secrets."
}
