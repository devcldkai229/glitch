# LocalStack root: disposable SNS/SQS only. Object storage is real S3
# (live/dev modules/object-storage); LocalStack runs without S3.
# Cognito is intentionally absent and remains real-AWS-owned by live/dev.

module "messaging" {
  source = "../../modules/messaging"

  environment = "local"
  topic_name  = var.sns_topic_name
  queue_names = var.consumer_queues
}

