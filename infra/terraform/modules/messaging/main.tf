# Reusable SNS + SQS + DLQ module (GL-ADR-011/022).
# live/local uses it against LocalStack; live/dev keeps it disabled until an
# independently approved real-AWS plan needs messaging resources.
# Delivery is at-least-once. Consumers must be idempotent. SQS is not Kafka replay.
# Queues are disposable — no prevent_destroy (unlike Cognito/S3).

locals {
  common_tags = merge(
    {
      Project     = "glitch"
      Environment = var.environment
      ManagedBy   = "terraform"
      Module      = "messaging"
    },
    var.tags,
  )
}

resource "aws_sns_topic" "domain_events" {
  name = var.topic_name
  tags = local.common_tags
}

resource "aws_sqs_queue" "dlq" {
  for_each = var.queue_names

  name                      = "${each.value}-dlq"
  message_retention_seconds = 1209600 # 14 days
  tags                      = merge(local.common_tags, { Consumer = each.key, Role = "dlq" })
}

resource "aws_sqs_queue" "main" {
  for_each = var.queue_names

  name                       = each.value
  visibility_timeout_seconds = var.visibility_timeout_seconds
  message_retention_seconds  = var.message_retention_seconds

  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.dlq[each.key].arn
    maxReceiveCount     = var.max_receive_count
  })

  tags = merge(local.common_tags, { Consumer = each.key, Role = "main" })
}

# Allow SNS to publish to each queue (LocalStack-compatible policy).
data "aws_iam_policy_document" "queue_policy" {
  for_each = var.queue_names

  statement {
    sid    = "AllowSNSPublish"
    effect = "Allow"

    principals {
      type        = "Service"
      identifiers = ["sns.amazonaws.com"]
    }

    actions   = ["sqs:SendMessage"]
    resources = [aws_sqs_queue.main[each.key].arn]

    condition {
      test     = "ArnEquals"
      variable = "aws:SourceArn"
      values   = [aws_sns_topic.domain_events.arn]
    }
  }
}

resource "aws_sqs_queue_policy" "main" {
  for_each = var.queue_names

  queue_url = aws_sqs_queue.main[each.key].id
  policy    = data.aws_iam_policy_document.queue_policy[each.key].json
}

resource "aws_sns_topic_subscription" "queue" {
  for_each = var.queue_names

  topic_arn = aws_sns_topic.domain_events.arn
  protocol  = "sqs"
  endpoint  = aws_sqs_queue.main[each.key].arn

  raw_message_delivery = true
}
