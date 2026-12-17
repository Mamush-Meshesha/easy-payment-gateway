# ==============================================================================
# Payment Gateway — Production (LIVE) Environment (I1, I3, I4, I5, I6, I7)
#
# Guardrails enforced by variable validation:
#   - Multi-AZ RDS PostgreSQL >= db.t4g.medium with RDS Proxy & 30-day backups
#   - Deletion protection enabled and final snapshot required
#   - >= 2 ECS Fargate replicas per service with 100%/200% zero-downtime deploys
#   - DB_MIGRATE_MODE=verify on ECS replicas (DDL runs only in release jobs)
#   - Immutable ECR image tags and KMS-encrypted S3/RDS/SNS/Secrets Manager
#   - Real CloudWatch alarms routed to SNS (email, SMS phone, HTTPS webhook)
# ==============================================================================

terraform {
  required_version = ">= 1.5.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.5"
    }
    tls = {
      source  = "hashicorp/tls"
      version = "~> 4.0"
    }
  }
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      Project     = var.project_name
      Environment = var.environment
      ManagedBy   = "Terraform"
    }
  }
}

# ------------------------------------------------------------------------------
# 1. VPC Networking (Multi-AZ Subnets + Dedicated NAT Gateway per AZ)
# ------------------------------------------------------------------------------
module "vpc" {
  source = "../../modules/vpc"

  project_name              = var.project_name
  environment               = var.environment
  vpc_cidr                  = var.vpc_cidr
  availability_zones        = var.availability_zones
  availability_zone_ids     = var.availability_zone_ids
  public_subnet_cidrs       = var.public_subnet_cidrs
  private_app_subnet_cidrs  = var.private_app_subnet_cidrs
  private_data_subnet_cidrs = var.private_data_subnet_cidrs
  enable_nat_gateway_per_az = true
}

# ------------------------------------------------------------------------------
# 2. 4-Tier Security Groups
# ------------------------------------------------------------------------------
module "security" {
  source = "../../modules/security"

  project_name                = var.project_name
  environment                 = var.environment
  vpc_id                      = module.vpc.vpc_id
  allow_direct_rds_connection = var.allow_direct_rds_connection
}

# ------------------------------------------------------------------------------
# 3. Private ECR Repositories (IMMUTABLE tags + Scan-on-Push)
# ------------------------------------------------------------------------------
module "ecr" {
  source = "../../modules/ecr"

  project_name         = var.project_name
  environment          = var.environment
  service_names        = var.service_names
  image_tag_mutability = "IMMUTABLE"
  scan_on_push         = true
  keep_last_n_images   = var.ecr_keep_last_n_images
}

# ------------------------------------------------------------------------------
# 4. Private KMS-Encrypted S3 Storage (KYC, Disputes, Statements, Reports)
# ------------------------------------------------------------------------------
module "s3_storage" {
  source = "../../modules/s3_storage"

  project_name      = var.project_name
  environment       = var.environment
  aws_region        = var.aws_region
  enable_versioning = true
}

# ------------------------------------------------------------------------------
# 5. VPC Interface Endpoints (ECR, Secrets Manager, CloudWatch Logs)
# ------------------------------------------------------------------------------
module "vpc_endpoints" {
  source = "../../modules/vpc_endpoints"

  project_name = var.project_name
  environment  = var.environment
  aws_region   = var.aws_region
  vpc_id       = module.vpc.vpc_id
  subnet_ids   = module.vpc.private_app_subnet_ids
  authorized_security_group_ids = [
    module.security.tier1_public_security_group_id,
    module.security.tier2_admin_security_group_id,
    module.security.tier3_private_security_group_id,
    module.security.tier4_workers_security_group_id,
    module.security.webhook_security_group_id
  ]
}

# ------------------------------------------------------------------------------
# 6. Public Ingress (ALB, ACM TLS, Route 53, WAFv2)
# ------------------------------------------------------------------------------
module "ingress" {
  source = "../../modules/ingress"

  project_name          = var.project_name
  environment           = var.environment
  vpc_id                = module.vpc.vpc_id
  public_subnet_ids     = module.vpc.public_subnet_ids
  alb_security_group_id = module.security.alb_security_group_id
  domain_name           = var.domain_name
  enable_custom_domain  = var.enable_custom_domain
  route53_zone_id       = var.route53_zone_id
  waf_rate_limit        = var.waf_rate_limit
}

# ------------------------------------------------------------------------------
# 7. CloudFront CDN with Origin Access Control (Merchant & Checkout SPA)
# ------------------------------------------------------------------------------
module "cloudfront" {
  source = "../../modules/cloudfront"

  project_name = var.project_name
  environment  = var.environment
}

# ------------------------------------------------------------------------------
# 8. Multi-AZ PostgreSQL RDS >= db.t4g.medium + 30-Day Backups + RDS Proxy (I3, I4)
# ------------------------------------------------------------------------------
module "rds" {
  source = "../../modules/rds"

  project_name                = var.project_name
  environment                 = var.environment
  aws_region                  = var.aws_region
  vpc_id                      = module.vpc.vpc_id
  database_subnet_ids         = module.vpc.private_data_subnet_ids
  rds_security_group_id       = module.security.rds_security_group_id
  rds_proxy_security_group_id = module.security.rds_proxy_security_group_id

  db_instance_class          = var.rds_instance_class
  allocated_storage          = var.rds_allocated_storage
  max_allocated_storage      = var.rds_max_allocated_storage
  multi_az                   = true
  enable_rds_proxy           = true
  backup_retention_period    = var.rds_backup_retention_period
  enable_deletion_protection = true
}

# ------------------------------------------------------------------------------
# 9. Multi-AZ ElastiCache Redis 7 with Automatic Failover
# ------------------------------------------------------------------------------
module "elasticache" {
  source = "../../modules/elasticache"

  project_name            = var.project_name
  environment             = var.environment
  database_subnet_ids     = module.vpc.private_data_subnet_ids
  redis_security_group_id = module.security.redis_security_group_id

  node_type                  = var.redis_node_type
  num_cache_clusters         = var.redis_num_cache_clusters
  multi_az_enabled           = true
  automatic_failover_enabled = true
}

# ------------------------------------------------------------------------------
# 9b. Amazon MSK (Kafka) with SASL/SCRAM over TLS for service events
# ------------------------------------------------------------------------------
module "msk" {
  source = "../../modules/msk"

  project_name          = var.project_name
  environment           = var.environment
  subnet_ids            = module.vpc.private_data_subnet_ids
  security_group_id     = module.security.msk_security_group_id
  broker_count          = var.msk_broker_count
  instance_type         = var.msk_instance_type
  volume_size_gb        = var.msk_volume_size_gb
  log_retention_in_days = var.log_retention_in_days
}

# ------------------------------------------------------------------------------
# 10. Multi-Replica ECS Fargate Fleet (>= 2 Tasks/Service, Verify-Only Migrations) (I5)
# ------------------------------------------------------------------------------
module "ecs" {
  source = "../../modules/ecs"

  project_name           = var.project_name
  environment            = var.environment
  aws_region             = var.aws_region
  vpc_id                 = module.vpc.vpc_id
  private_app_subnet_ids = module.vpc.private_app_subnet_ids
  alb_listener_arn       = coalesce(module.ingress.https_listener_arn, module.ingress.http_listener_arn)

  security_group_ids = {
    "tier1_public"  = module.security.tier1_public_security_group_id
    "tier2_admin"   = module.security.tier2_admin_security_group_id
    "tier3_private" = module.security.tier3_private_security_group_id
    "tier4_workers" = module.security.tier4_workers_security_group_id
    "webhook"       = module.security.webhook_security_group_id
  }

  ecr_repository_urls = module.ecr.repository_urls
  image_tag           = var.image_tag

  database_address                = coalesce(module.rds.rds_proxy_endpoint, module.rds.db_instance_address)
  database_port                   = module.rds.db_instance_port
  database_name                   = "payment_gateway"
  database_credentials_secret_arn = module.rds.db_credentials_secret_arn

  redis_endpoint        = module.elasticache.primary_endpoint_address
  redis_port            = module.elasticache.port
  redis_auth_secret_arn = module.elasticache.redis_auth_secret_arn

  service_settings            = var.service_settings
  service_settings_by_service = var.service_settings_by_service
  service_secret_arns         = var.service_secret_arns

  kafka_bootstrap_brokers = module.msk.bootstrap_brokers
  kafka_sasl_secret_arn   = module.msk.scram_secret_arn

  kms_key_arns = [
    module.s3_storage.storage_kms_key_arn,
    module.rds.db_kms_key_arn,
    module.msk.kms_key_arn
  ]

  s3_bucket_arns = [
    module.s3_storage.kyc_bucket_arn,
    module.s3_storage.dispute_bucket_arn,
    module.s3_storage.settlement_bucket_arn,
    module.s3_storage.reports_bucket_arn
  ]

  default_cpu                        = var.ecs_default_cpu
  default_memory                     = var.ecs_default_memory
  service_desired_count              = var.service_desired_count
  deployment_minimum_healthy_percent = 100
  deployment_maximum_percent         = 200
  log_retention_in_days              = var.log_retention_in_days
  db_migrate_mode                    = "verify"
}

# ------------------------------------------------------------------------------
# 11. CloudWatch Monitoring & Real SNS Alert Receiver (I6)
# ------------------------------------------------------------------------------
module "monitoring" {
  source = "../../modules/monitoring"

  project_name = var.project_name
  environment  = var.environment
  aws_region   = var.aws_region

  alert_emails         = var.alert_emails
  alert_sms_numbers    = var.alert_sms_numbers
  alert_https_webhooks = var.alert_https_webhooks

  rds_instance_id                = module.rds.db_instance_id
  rds_connection_alarm_threshold = var.rds_connection_alarm_threshold
  alb_arn_suffix                 = module.ingress.alb_arn_suffix
  redis_replication_group_id     = module.elasticache.replication_group_id
  ecs_cluster_name               = module.ecs.cluster_name

  alert_log_groups = {
    for svc in [
      "payment-service",
      "ledger-service",
      "merchant-service",
      "settlement-service",
      "fx-service",
      "reconciliation-service",
      "compliance-service",
      "liquidity-service"
    ] : svc => "/ecs/${var.project_name}-${var.environment}/${svc}"
  }
}


# ------------------------------------------------------------------------------
# 12. Guardrails that need more than one variable (plan fails if broken)
# ------------------------------------------------------------------------------
resource "terraform_data" "guardrails" {
  lifecycle {
    precondition {
      condition     = length(var.alert_emails) + length(var.alert_sms_numbers) + length(var.alert_https_webhooks) > 0
      error_message = "Production needs at least one alert receiver: set alert_emails, alert_sms_numbers or alert_https_webhooks. Otherwise alarms reach nobody."
    }
    precondition {
      condition     = alltrue([for svc in keys(var.service_settings_by_service) : contains(var.service_names, svc)])
      error_message = "service_settings_by_service names a service that does not exist (check the spelling against service_names)."
    }
  }
}
