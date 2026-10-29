# Partial local backend — path is injected by tf-dev.ps1 outside the repo:
#   -backend-config=path=%USERPROFILE%\.glitch\tfstate\dev\terraform.tfstate
# Never commit state files. Do not point at LocalStack.
terraform {
  backend "local" {}
}
