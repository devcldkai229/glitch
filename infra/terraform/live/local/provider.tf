# LocalStack-only AWS provider. FAIL-CLOSED: all service endpoints point at LocalStack.
# Dummy credentials only. Never set AWS_PROFILE or real keys for this root.
# Verify against hashicorp/aws ~> 5.x docs before changing skip_* / endpoints args.

provider "aws" {
  access_key = "test"
  secret_key = "test"
  region     = var.aws_region

  # Prevent real AWS credential / account discovery.
  skip_credentials_validation = true
  skip_metadata_api_check     = true
  skip_requesting_account_id  = true
  skip_region_validation      = true

  # LocalStack path-style S3 addressing.
  s3_use_path_style = true

  endpoints {
    apigateway     = var.localstack_endpoint
    cloudformation = var.localstack_endpoint
    cloudwatch     = var.localstack_endpoint
    dynamodb       = var.localstack_endpoint
    ec2            = var.localstack_endpoint
    iam            = var.localstack_endpoint
    kinesis        = var.localstack_endpoint
    lambda         = var.localstack_endpoint
    sts            = var.localstack_endpoint
    sns            = var.localstack_endpoint
    sqs            = var.localstack_endpoint
    s3             = var.localstack_endpoint
    cognitoidp     = var.localstack_endpoint
  }
}
