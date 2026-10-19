output "user_pool_id" {
  description = "Cognito User Pool ID (LocalStack)."
  value       = aws_cognito_user_pool.main.id
}

output "user_pool_arn" {
  description = "Cognito User Pool ARN (LocalStack)."
  value       = aws_cognito_user_pool.main.arn
}

output "user_pool_endpoint" {
  description = "Cognito User Pool endpoint hostname (LocalStack)."
  value       = aws_cognito_user_pool.main.endpoint
}

output "client_id" {
  description = "Cognito App Client ID (not a secret when generate_secret=false)."
  value       = aws_cognito_user_pool_client.main.id
}

output "client_name" {
  description = "Cognito App Client name."
  value       = aws_cognito_user_pool_client.main.name
}
