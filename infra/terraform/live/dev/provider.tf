# Real AWS live/dev root (GL-ADR-022/023).
# Must not point at LocalStack. Must not disable credential/account checks.
# Credentials come from a dedicated AWS shared-credentials profile.

provider "aws" {
  region              = var.aws_region
  profile             = var.aws_profile
  allowed_account_ids = [var.expected_account_id]
}
