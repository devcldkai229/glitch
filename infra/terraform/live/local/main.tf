# LocalStack root: disposable SNS/SQS only. Object storage is real S3
# (live/dev modules/object-storage); LocalStack runs without S3.
# No identity provider here: Identity issues the tokens (GL-ADR-065).

module "messaging" {
  source = "../../modules/messaging"

  environment = "local"
  topic_name  = var.sns_topic_name
  queue_names = var.consumer_queues
}

