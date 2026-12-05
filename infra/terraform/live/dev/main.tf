# GLITCH AWS live/dev root (GL-ADR-022/023).
# Every module is off by default; each one is enabled in the tfvars file after an
# owner-reviewed plan. Cognito was retired by GL-ADR-065 (pool deleted 2026-12-05).
# Do NOT terraform apply without a human-reviewed plan + explicit account confirmation.

data "aws_caller_identity" "current" {}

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
