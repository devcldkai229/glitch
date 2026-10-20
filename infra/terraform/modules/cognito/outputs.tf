output "user_pool_id" {
  description = "Cognito User Pool ID."
  value       = aws_cognito_user_pool.main.id
}

output "user_pool_arn" {
  description = "Cognito User Pool ARN."
  value       = aws_cognito_user_pool.main.arn
}

output "user_pool_endpoint" {
  description = "Cognito User Pool endpoint hostname."
  value       = aws_cognito_user_pool.main.endpoint
}

output "client_id" {
  description = "Cognito App Client ID (public identifier when generate_secret=false)."
  value       = aws_cognito_user_pool_client.main.id
}

output "client_name" {
  description = "Cognito App Client name."
  value       = aws_cognito_user_pool_client.main.name
}

output "domain" {
  description = "Cognito prefix domain (null when Hosted UI domain is disabled)."
  value       = try(aws_cognito_user_pool_domain.main[0].domain, null)
}

output "google_idp_enabled" {
  description = "Whether Google federated IdP is configured."
  value       = var.enable_google_idp
}
