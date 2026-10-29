output "uploads_bucket_name" {
  description = "Private uploads / attachments bucket name."
  value       = aws_s3_bucket.uploads.bucket
}

output "uploads_bucket_arn" {
  description = "Uploads bucket ARN."
  value       = aws_s3_bucket.uploads.arn
}

output "assets_bucket_name" {
  description = "Private avatars / assets bucket name."
  value       = aws_s3_bucket.assets.bucket
}

output "assets_bucket_arn" {
  description = "Assets bucket ARN."
  value       = aws_s3_bucket.assets.arn
}
