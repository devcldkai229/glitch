# GLITCH AWS live/dev root (GL-ADR-022/023).
# Default flags: Cognito on; messaging/storage off → first approved apply is Cognito-only.
# Do NOT terraform apply without a human-reviewed plan + explicit account confirmation.

data "aws_caller_identity" "current" {}

module "cognito" {
  count  = var.enable_cognito ? 1 : 0
  source = "../../modules/cognito"

  environment               = var.environment
  user_pool_name            = var.user_pool_name
  client_name               = var.client_name
  enable_hosted_ui_domain   = var.enable_hosted_ui_domain
  domain_prefix             = var.domain_prefix
  enable_google_idp         = var.enable_google_idp
  google_client_id          = var.google_client_id
  google_client_secret      = var.google_client_secret
  callback_urls             = var.callback_urls
  logout_urls               = var.logout_urls
  enable_user_password_auth = var.enable_user_password_auth
  deletion_protection       = var.cognito_deletion_protection
}

module "messaging" {
  count  = var.enable_messaging ? 1 : 0
  source = "../../modules/messaging"

  environment = var.environment
  topic_name  = var.sns_topic_name
  queue_names = var.consumer_queues
}

module "storage" {
  count  = var.enable_storage ? 1 : 0
  source = "../../modules/storage"

  environment         = var.environment
  uploads_bucket_name = var.uploads_bucket_name
  assets_bucket_name  = var.assets_bucket_name
}

# Three-bucket object storage (ingest / private / public + CloudFront), replacing
# the two-bucket `storage` module for real S3. Off by default; the owner enables
# it in the tfvars file after reviewing the plan.
module "object_storage" {
  count  = var.enable_object_storage ? 1 : 0
  source = "../../modules/object-storage"

  environment          = var.environment
  ingest_bucket_name   = var.ingest_bucket_name
  private_bucket_name  = var.private_bucket_name
  public_bucket_name   = var.public_bucket_name
  cors_allowed_origins = var.storage_cors_allowed_origins
}
