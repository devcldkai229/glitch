# LocalStack root: disposable SNS/SQS/S3 only.
# Cognito is intentionally absent and remains real-AWS-owned by live/dev.

module "messaging" {
  source = "../../modules/messaging"

  environment = "local"
  topic_name  = var.sns_topic_name
  queue_names = var.consumer_queues
}

module "storage" {
  source = "../../modules/storage"

  environment         = "local"
  uploads_bucket_name = var.uploads_bucket_name
  assets_bucket_name  = var.assets_bucket_name

  # LocalStack 4.3 returns an inconsistent lifecycle read-after-write response,
  # which causes a perpetual Terraform diff. Real AWS keeps the module default.
  enable_incomplete_multipart_lifecycle = false
}
