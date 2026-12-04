# Real AWS Cognito User Pool (GL-ADR-019/023).
# Email/password (SRP) + optional Google federation via Hosted UI.
# deletion_protection refuses deleting the pool while ACTIVE. GL-ADR-071 retires
# Cognito in two applies: cognito_deletion_protection = false, then
# enable_cognito = false (live/dev). prevent_destroy was removed so the second
# step can be planned; tf-dev.ps1 still refuses the destroy subcommand.
# Do not create users or passwords in Terraform.

locals {
  common_tags = merge(
    {
      Project     = "glitch"
      Environment = var.environment
      ManagedBy   = "terraform"
      Module      = "cognito"
    },
    var.tags,
  )

  explicit_auth_flows = concat(
    [
      "ALLOW_USER_SRP_AUTH",
      "ALLOW_REFRESH_TOKEN_AUTH",
    ],
    var.enable_user_password_auth ? ["ALLOW_USER_PASSWORD_AUTH"] : [],
  )

  identity_providers = concat(
    var.enable_hosted_ui_domain ? ["COGNITO"] : [],
    var.enable_google_idp ? ["Google"] : [],
  )
}

resource "aws_cognito_user_pool" "main" {
  name                = var.user_pool_name
  user_pool_tier      = var.user_pool_tier
  deletion_protection = var.deletion_protection ? "ACTIVE" : "INACTIVE"
  mfa_configuration   = "OFF"

  username_attributes      = ["email"]
  auto_verified_attributes = ["email"]

  admin_create_user_config {
    allow_admin_create_user_only = false
  }

  password_policy {
    minimum_length                   = 12
    require_lowercase                = true
    require_numbers                  = true
    require_symbols                  = false
    require_uppercase                = true
    temporary_password_validity_days = 7
  }

  account_recovery_setting {
    recovery_mechanism {
      name     = "verified_email"
      priority = 1
    }
  }

  email_configuration {
    email_sending_account = "COGNITO_DEFAULT"
  }

  schema {
    name                = "email"
    attribute_data_type = "String"
    mutable             = true
    required            = true

    string_attribute_constraints {
      min_length = 1
      max_length = 256
    }
  }

  tags = local.common_tags

}

resource "aws_cognito_identity_provider" "google" {
  count = var.enable_google_idp ? 1 : 0

  user_pool_id  = aws_cognito_user_pool.main.id
  provider_name = "Google"
  provider_type = "Google"

  provider_details = {
    client_id        = var.google_client_id
    client_secret    = var.google_client_secret
    authorize_scopes = "openid email profile"
  }

  attribute_mapping = {
    email    = "email"
    username = "sub"
    name     = "name"
  }

  lifecycle {
    # Cognito fills extra OIDC URLs into provider_details after create.
    ignore_changes = [
      provider_details["attributes_url"],
      provider_details["attributes_url_add_attributes"],
      provider_details["authorize_url"],
      provider_details["oidc_issuer"],
      provider_details["token_request_method"],
      provider_details["token_url"],
      provider_details["jwks_uri"],
    ]
  }
}

resource "aws_cognito_user_pool_domain" "main" {
  count = var.enable_hosted_ui_domain ? 1 : 0

  domain       = var.domain_prefix
  user_pool_id = aws_cognito_user_pool.main.id

}

resource "aws_cognito_user_pool_client" "main" {
  name         = var.client_name
  user_pool_id = aws_cognito_user_pool.main.id

  generate_secret                               = false
  prevent_user_existence_errors                 = "ENABLED"
  enable_token_revocation                       = true
  enable_propagate_additional_user_context_data = false

  explicit_auth_flows = local.explicit_auth_flows

  allowed_oauth_flows_user_pool_client = var.enable_hosted_ui_domain
  allowed_oauth_flows                  = var.enable_hosted_ui_domain ? ["code"] : []
  allowed_oauth_scopes                 = var.enable_hosted_ui_domain ? ["openid", "email", "profile"] : []
  callback_urls                        = var.enable_hosted_ui_domain ? var.callback_urls : []
  logout_urls                          = var.enable_hosted_ui_domain ? var.logout_urls : []
  supported_identity_providers         = local.identity_providers

  access_token_validity  = 60
  id_token_validity      = 60
  refresh_token_validity = 7

  token_validity_units {
    access_token  = "minutes"
    id_token      = "minutes"
    refresh_token = "days"
  }

  # App client must wait for Google IdP when enabled (supported_identity_providers reference).
  depends_on = [aws_cognito_identity_provider.google]

}
