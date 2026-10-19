# GLITCH LocalStack Terraform root (GL-ADR-022).
# Ownership: Terraform manages Cognito / SNS / SQS / S3 inside LocalStack.
# Docker Compose owns LocalStack container lifecycle.
# Do NOT terraform apply without human-reviewed plan + explicit approval.

module "cognito" {
  source = "../../modules/cognito"

  environment    = var.environment
  user_pool_name = var.cognito_user_pool_name
  client_name    = var.cognito_client_name
}

module "messaging" {
  source = "../../modules/messaging"

  environment = var.environment
  topic_name  = var.sns_topic_name
  queue_names = var.consumer_queues
}

module "storage" {
  source = "../../modules/storage"

  environment         = var.environment
  uploads_bucket_name = var.uploads_bucket_name
  assets_bucket_name  = var.assets_bucket_name
}
