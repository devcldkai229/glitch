# Disposable LocalStack state. The default local backend writes terraform.tfstate,
# which is ignored by Git. This state never contains or manages real AWS resources.
terraform {
  backend "local" {}
}
