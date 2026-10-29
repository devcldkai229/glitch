# LocalStack-only AWS provider. There is intentionally no Cognito endpoint and no
# Cognito module in this root. Never add a real AWS profile or account ID here.
provider "aws" {
  region                      = var.aws_region
  access_key                  = "test"
  secret_key                  = "test"
  s3_use_path_style           = true
  skip_credentials_validation = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
  skip_requesting_account_id  = true

  endpoints {
    s3  = var.localstack_endpoint
    sns = var.localstack_endpoint
    sqs = var.localstack_endpoint
  }
}
