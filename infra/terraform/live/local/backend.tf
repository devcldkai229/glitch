# LOCAL BACKEND ONLY — never use S3 / Terraform Cloud / remote for this root.
# State path is relative to this directory and must remain gitignored.
terraform {
  backend "local" {
    path = "terraform.tfstate"
  }
}
