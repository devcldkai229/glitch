output "domain_events_topic_arn" {
  description = "SNS domain events topic ARN."
  value       = aws_sns_topic.domain_events.arn
}

output "domain_events_topic_name" {
  description = "SNS domain events topic name."
  value       = aws_sns_topic.domain_events.name
}

output "queue_urls" {
  description = "Map of consumer key => main SQS queue URL."
  value       = { for k, q in aws_sqs_queue.main : k => q.url }
}

output "queue_arns" {
  description = "Map of consumer key => main SQS queue ARN."
  value       = { for k, q in aws_sqs_queue.main : k => q.arn }
}

output "dlq_urls" {
  description = "Map of consumer key => DLQ URL."
  value       = { for k, q in aws_sqs_queue.dlq : k => q.url }
}

output "dlq_arns" {
  description = "Map of consumer key => DLQ ARN."
  value       = { for k, q in aws_sqs_queue.dlq : k => q.arn }
}
