variable "aws_region" {
  description = "AWS deployment region"
  type        = string
  default     = "eu-north-1"
}

variable "project_name" {
  description = "Project name identifier"
  type        = string
  default     = "payment-gateway"
}

variable "environment" {
  description = "Target deployment environment (locked to production)"
  type        = string
  default     = "production"

  validation {
    condition     = var.environment == "production"
    error_message = "environments/production must only be applied with environment = \"production\"."
  }
}

variable "vpc_cidr" {
  description = "CIDR block for production VPC (non-overlapping with staging 10.20.0.0/16)"
  type        = string
  default     = "10.30.0.0/16"
}

variable "availability_zones" {
  description = "Availability zone names for Multi-AZ production subnets"
  type        = list(string)
  default     = ["eu-north-1a", "eu-north-1b"]
}

variable "availability_zone_ids" {
  description = "Optional explicit AZ IDs"
  type        = list(string)
  default     = []
}

variable "public_subnet_cidrs" {
  description = "CIDR blocks for public subnets across 2 AZs"
  type        = list(string)
  default     = ["10.30.0.0/24", "10.30.1.0/24"]
}

variable "private_app_subnet_cidrs" {
  description = "CIDR blocks for private application subnets across 2 AZs"
  type        = list(string)
  default     = ["10.30.10.0/24", "10.30.11.0/24"]
}

variable "private_data_subnet_cidrs" {
  description = "CIDR blocks for private data subnets across 2 AZs"
  type        = list(string)
  default     = ["10.30.20.0/24", "10.30.21.0/24"]
}

variable "allow_direct_rds_connection" {
  description = "Keep false in production so application traffic flows through RDS Proxy"
  type        = bool
  default     = false
}

variable "service_names" {
  description = "List of microservices to provision private immutable ECR repositories for"
  type        = list(string)
  default = [
    "auth-service",
    "merchant-service",
    "admin-service",
    "dashboard-service",
    "notification-service",
    "reporting-service",
    "payment-service",
    "transaction-service",
    "provider-service",
    "webhook-service",
    "ledger-service",
    "reconciliation-service",
    "settlement-service",
    "risk-service",
    "billing-service",
    "dispute-service",
    "pricing-service",
    "fx-service",
    "routing-service",
    "liquidity-service",
    "compliance-service",
    "migrator"
  ]
}

variable "ecr_keep_last_n_images" {
  description = "Number of immutable tagged images to retain in ECR"
  type        = number
  default     = 50
}

variable "enable_custom_domain" {
  description = "Provision Route 53 + ACM HTTPS TLS termination on ALB"
  type        = bool
  default     = true

  # Without it the ALB serves the API over plain HTTP.
  validation {
    condition     = var.enable_custom_domain
    error_message = "Production must serve HTTPS only: enable_custom_domain must be true."
  }
}

variable "domain_name" {
  description = "Production public API custom domain name (e.g. api.easypay.africa)"
  type        = string

  # An empty domain silently drops the HTTPS listener and certificate.
  validation {
    condition     = can(regex("^([a-z0-9]([a-z0-9-]*[a-z0-9])?\\.)+[a-z]{2,}$", var.domain_name))
    error_message = "domain_name must be a real domain name such as api.example.com."
  }
}

variable "route53_zone_id" {
  description = "Route 53 hosted zone ID for ACM validation and alias records"
  type        = string

  validation {
    condition     = can(regex("^Z[A-Z0-9]+$", var.route53_zone_id))
    error_message = "route53_zone_id must be the hosted zone ID (it starts with Z); the certificate cannot be validated without it."
  }
}

variable "waf_rate_limit" {
  description = "Max requests per 5-minute window per IP in AWS WAFv2"
  type        = number
  default     = 5000
}

# --- I3 & I4: Production Database Guardrails ---
variable "rds_instance_class" {
  description = "Production RDS PostgreSQL instance class (must be >= db.t4g.medium to support 2x fleet connections)"
  type        = string
  default     = "db.t4g.medium"

  validation {
    condition     = !contains(["db.t4g.micro", "db.t4g.small", "db.t3.micro", "db.t3.small"], var.rds_instance_class)
    error_message = "Production RDS instance class must be db.t4g.medium or larger (I3)."
  }
}

variable "rds_allocated_storage" {
  description = "Initial allocated gp3 storage in GiB"
  type        = number
  default     = 100
}

variable "rds_max_allocated_storage" {
  description = "Maximum autoscaling storage in GiB"
  type        = number
  default     = 1000
}

variable "rds_backup_retention_period" {
  description = "Automated RDS backup retention in days (must be >= 30 in LIVE per I4)"
  type        = number
  default     = 30

  validation {
    condition     = var.rds_backup_retention_period >= 30 && var.rds_backup_retention_period <= 35
    error_message = "Production RDS backup retention must be between 30 and 35 days (I4)."
  }
}

variable "rds_connection_alarm_threshold" {
  description = "CloudWatch DatabaseConnections alarm threshold (~75% of db.t4g.medium capacity)"
  type        = number
  default     = 300
}

variable "redis_node_type" {
  description = "Instance class for Multi-AZ ElastiCache Redis 7"
  type        = string
  default     = "cache.t4g.small"
}

variable "redis_num_cache_clusters" {
  description = "Number of Redis nodes in the Multi-AZ replication group (must be >= 2)"
  type        = number
  default     = 2

  validation {
    condition     = var.redis_num_cache_clusters >= 2
    error_message = "Production Redis requires at least 2 nodes across AZs."
  }
}

# --- I5: Multi-Replica ECS Guardrails ---
variable "service_desired_count" {
  description = "Desired number of Fargate replicas per microservice (must be >= 2 in LIVE per I5)"
  type        = number
  default     = 2

  validation {
    condition     = var.service_desired_count >= 2
    error_message = "Production requires at least 2 running replicas of every service (I5)."
  }
}

variable "ecs_default_cpu" {
  description = "Fargate CPU units per task"
  type        = number
  default     = 512
}

variable "ecs_default_memory" {
  description = "Fargate memory in MiB per task"
  type        = number
  default     = 1024
}

variable "log_retention_in_days" {
  description = "CloudWatch Logs retention in days for production audit compliance"
  type        = number
  default     = 90
}

variable "service_settings" {
  description = "Non-secret business configuration injected into services (e.g. DATA_STORED_IN, INVOICE_SELLER_NAME)"
  type        = map(string)
  default     = {}
}

variable "service_secret_arns" {
  description = "AWS Secrets Manager ARNs for external partner/FX credentials (never plaintext values)"
  type        = map(string)
  default     = {}
}

# --- I6: Real Alert Receivers ---
variable "alert_emails" {
  description = "On-call operator email addresses subscribed to the SNS alerts topic"
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for e in var.alert_emails : can(regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", e))])
    error_message = "Each alert_emails entry must be an email address."
  }
}

variable "alert_sms_numbers" {
  description = "On-call operator E.164 phone numbers subscribed to SNS SMS alerts"
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for n in var.alert_sms_numbers : can(regex("^\\+[1-9][0-9]{7,14}$", n))])
    error_message = "Each alert_sms_numbers entry must be an E.164 number such as +251911000000."
  }
}

variable "alert_https_webhooks" {
  description = "On-call HTTPS webhook receivers (PagerDuty/Opsgenie/Slack) subscribed to SNS alerts"
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for u in var.alert_https_webhooks : startswith(u, "https://")])
    error_message = "Each alert_https_webhooks entry must start with https://."
  }
}


variable "msk_broker_count" {
  description = "Kafka brokers; a multiple of the number of availability zones"
  type        = number
  default     = 2
}

variable "msk_instance_type" {
  type    = string
  default = "kafka.m5.large"
}

variable "msk_volume_size_gb" {
  type    = number
  default = 100
}

variable "image_tag" {
  description = "Release (commit SHA) that Terraform puts in new task definitions. Image tags are immutable here, so 'latest' is never used."
  type        = string

  validation {
    condition     = can(regex("^[0-9a-f]{40}$", var.image_tag))
    error_message = "image_tag must be a full 40-character commit SHA that has been built by the production deploy workflow."
  }
}

variable "service_settings_by_service" {
  description = "Plain settings for single services (override service_settings). Database connections: each copy opens up to DB_MAX_CONNS (default 5); see docs/operations/capacity.md"
  type        = map(map(string))
  default = {
    # Every payment passes here.
    "payment-service" = { DB_MAX_CONNS = "15" }
    # Two of its connections are held by the payout job locks.
    "settlement-service" = { DB_MAX_CONNS = "10" }
  }

  validation {
    condition = alltrue(flatten([
      for svc, settings in var.service_settings_by_service : [
        for name, value in settings : name != "DB_MAX_CONNS" || can(regex("^[1-9][0-9]?$", value))
      ]
    ]))
    error_message = "DB_MAX_CONNS must be a whole number from 1 to 99."
  }
}
