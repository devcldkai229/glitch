output "bucket_names" {
  description = "Bucket names by role (ingest, private, public)."
  value       = { for k, b in aws_s3_bucket.this : k => b.bucket }
}

output "bucket_arns" {
  description = "Bucket ARNs by role."
  value       = { for k, b in aws_s3_bucket.this : k => b.arn }
}

output "public_cdn_domain" {
  description = "CloudFront domain for the public bucket (null when the CDN is off)."
  value       = try(aws_cloudfront_distribution.public[0].domain_name, null)
}
