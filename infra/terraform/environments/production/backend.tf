# ==============================================================================
# Remote Terraform State Backend (I7)
# Encrypted S3 bucket + DynamoDB state locking bootstrapped via
# infra/terraform/bootstrap/. Never store production tfstate in git or locally.
# ==============================================================================
terraform {
  backend "s3" {
    bucket         = "payment-gateway-tf-state-production"
    key            = "production/terraform.tfstate"
    region         = "eu-north-1"
    encrypt        = true
    dynamodb_table = "payment-gateway-tf-locks-production"
  }
}

