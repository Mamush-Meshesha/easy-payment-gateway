# ==============================================================================
# AWS ECS Fargate Microservice Fleet & AWS Cloud Map Service Discovery
# ==============================================================================

locals {
  services = {
    # --------------------------------------------------------------------------
    # Tier 1: Public APIs (Port mapped to ALB)
    # --------------------------------------------------------------------------
    "auth-service" = {
      tier         = "tier1_public"
      port         = 3001
      grpc_port    = 50051
      path_pattern = ["/api/v1/auth*"]
      priority     = 10
      health_path  = "/health"
      is_public    = true
    }
    "payment-service" = {
      tier         = "tier1_public"
      port         = 8084
      grpc_port    = 50051
      path_pattern = ["/api/v1/payments*", "/api/v1/checkout*", "/api/v1/quotes", "/api/v1/fx/quote"]
      priority     = 20
      health_path  = "/health"
      is_public    = true
    }
    "merchant-service" = {
      tier         = "tier1_public"
      port         = 3002
      grpc_port    = 50052
      path_pattern = ["/api/v1/merchants*"]
      priority     = 30
      health_path  = "/health"
      is_public    = true
    }
    "billing-service" = {
      tier         = "tier1_public"
      port         = 3016
      grpc_port    = 0
      path_pattern = ["/api/v1/billing*"]
      priority     = 40
      health_path  = "/health"
      is_public    = true
    }

    # --------------------------------------------------------------------------
    # Tier 2: Authenticated Portals & BFFs (Port mapped to ALB)
    # --------------------------------------------------------------------------
    "admin-service" = {
      tier         = "tier2_admin"
      port         = 3003
      grpc_port    = 0
      path_pattern = ["/api/v1/admin*"]
      priority     = 50
      health_path  = "/health"
      is_public    = true
    }
    "dashboard-service" = {
      tier         = "tier2_admin"
      port         = 3009
      grpc_port    = 0
      path_pattern = ["/api/v1/dashboard*"]
      priority     = 60
      health_path  = "/health"
      is_public    = true
    }
    "reporting-service" = {
      tier         = "tier2_admin"
      port         = 3008
      grpc_port    = 0
      path_pattern = ["/api/v1/reporting*"]
      priority     = 70
      health_path  = "/health"
      is_public    = true
    }
    "dispute-service" = {
      tier         = "tier2_admin"
      port         = 3017
      grpc_port    = 0
      path_pattern = [] # no auth of its own: merchants reach disputes through dashboard-service
      priority     = 0
      health_path  = "/health"
      is_public    = false
    }

    # --------------------------------------------------------------------------
    # Tier 3: Core Private Banking Services (Internal gRPC over mTLS / Cloud Map DNS)
    # --------------------------------------------------------------------------
    "ledger-service" = {
      tier         = "tier3_private"
      port         = 0
      grpc_port    = 50053
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    "risk-service" = {
      tier         = "tier3_private"
      port         = 8086
      grpc_port    = 50054
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    "provider-service" = {
      tier         = "tier3_private"
      port         = 8087
      grpc_port    = 50055
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    "settlement-service" = {
      tier         = "tier3_private"
      port         = 3010
      grpc_port    = 50057
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    "reconciliation-service" = {
      tier         = "tier3_private"
      port         = 0
      grpc_port    = 50071
      path_pattern = [] # admins reach it through admin-service
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    "notification-service" = {
      tier         = "tier3_private"
      port         = 3007
      grpc_port    = 50058
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }

    # --------------------------------------------------------------------------
    # Tier 4: Asynchronous Workers & Webhooks
    # --------------------------------------------------------------------------
    # Fees for every payment (payment-service). No price, no completion.
    "pricing-service" = {
      tier         = "tier3_private"
      port         = 0
      grpc_port    = 50064
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    # Cross-border: exchange rates and rate locks (fx), corridors (routing).
    "fx-service" = {
      tier         = "tier3_private"
      port         = 0
      grpc_port    = 50067
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    "routing-service" = {
      tier         = "tier3_private"
      port         = 0
      grpc_port    = 50066
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    "liquidity-service" = {
      tier         = "tier3_private"
      port         = 0
      grpc_port    = 50069
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    "compliance-service" = {
      tier         = "tier3_private"
      port         = 0
      grpc_port    = 50070
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }

    "transaction-service" = {
      tier         = "tier4_workers"
      port         = 0
      grpc_port    = 0
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
    "webhook-service" = {
      tier         = "webhook"
      port         = 0
      grpc_port    = 50056
      path_pattern = []
      priority     = 0
      health_path  = ""
      is_public    = false
    }
  }

  public_services = { for k, v in local.services : k => v if v.is_public }
}

# ==============================================================================
# 1. ECS Cluster
# ==============================================================================

resource "aws_ecs_cluster" "main" {
  name = "${var.project_name}-${var.environment}-cluster"

  setting {
    name  = "containerInsights"
    value = "disabled" # Lean staging profile
  }

  tags = {
    Name        = "${var.project_name}-${var.environment}-cluster"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

# ==============================================================================
# 2. AWS Cloud Map Private DNS Service Discovery (payment-gateway.internal)
# ==============================================================================

resource "aws_service_discovery_private_dns_namespace" "main" {
  name        = "payment-gateway.internal"
  description = "Private DNS namespace for Payment Gateway microservice gRPC mesh"
  vpc         = var.vpc_id

  tags = {
    Name        = "${var.project_name}-${var.environment}-cloudmap"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

resource "aws_service_discovery_service" "services" {
  for_each = local.services

  name = each.key

  dns_config {
    namespace_id = aws_service_discovery_private_dns_namespace.main.id

    dns_records {
      ttl  = 10
      type = "A"
    }

    routing_policy = "MULTIVALUE"
  }

  health_check_custom_config {
    failure_threshold = 1
  }

  tags = {
    Name        = "${var.project_name}-${var.environment}-${each.key}-discovery"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

# ==============================================================================
# 3. ECS IAM Roles (Task Execution & Application Task Roles)
# ==============================================================================

# A. Task Execution Role (Pull from ECR, publish logs, pull secrets)
# ------------------------------------------------------------------------------
# JWT signing secret: generated here, stored in Secrets Manager, injected into
# every task. Never a literal in code or task definitions.
# ------------------------------------------------------------------------------
resource "random_password" "jwt" {
  length  = 64
  special = false
}

resource "aws_secretsmanager_secret" "jwt" {
  name                    = "${var.project_name}/${var.environment}/jwt-secret"
  description             = "JWT signing secret shared by the gateway services"
  recovery_window_in_days = 7
}

resource "aws_secretsmanager_secret_version" "jwt" {
  secret_id     = aws_secretsmanager_secret.jwt.id
  secret_string = random_password.jwt.result
}

# Seals payers' personal data in the database. Data sealed with a lost key
# cannot be read again, so the secret can be recovered for the longest time.
resource "random_bytes" "pii" {
  length = 32
}

resource "aws_secretsmanager_secret" "pii" {
  name                    = "${var.project_name}/${var.environment}/pii-encryption-key"
  description             = "Encrypts personal data of payers (payment- and compliance-service)"
  recovery_window_in_days = 30
}

resource "aws_secretsmanager_secret_version" "pii" {
  secret_id     = aws_secretsmanager_secret.pii.id
  secret_string = random_bytes.pii.base64
}

# Seals merchants' webhook signing secrets at rest (AES-256-GCM). Data sealed
# with a lost key cannot be decrypted for webhook delivery, so use the maximum
# 30-day Secrets Manager recovery window.
resource "random_bytes" "webhook_secret_key" {
  length = 32
}

resource "aws_secretsmanager_secret" "webhook_secret_key" {
  name                    = "${var.project_name}/${var.environment}/webhook-secret-encryption-key"
  description             = "AES-256-GCM key encrypting merchants' webhook signing secrets (merchant-service)"
  recovery_window_in_days = 30
}

resource "aws_secretsmanager_secret_version" "webhook_secret_key" {
  secret_id     = aws_secretsmanager_secret.webhook_secret_key.id
  secret_string = random_bytes.webhook_secret_key.hex
}

resource "aws_iam_role" "ecs_execution" {
  name = "${var.project_name}-${var.environment}-ecs-execution-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Action = "sts:AssumeRole"
        Effect = "Allow"
        Principal = {
          Service = "ecs-tasks.amazonaws.com"
        }
      }
    ]
  })

  tags = {
    Name        = "${var.project_name}-${var.environment}-ecs-execution-role"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

resource "aws_iam_role_policy_attachment" "ecs_execution_base" {
  role       = aws_iam_role.ecs_execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

resource "aws_iam_role_policy" "ecs_execution_secrets" {
  name = "${var.project_name}-${var.environment}-ecs-secrets-policy"
  role = aws_iam_role.ecs_execution.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "secretsmanager:GetSecretValue"
        ]
        Resource = concat([
          var.database_credentials_secret_arn,
          "${var.database_credentials_secret_arn}*",
          var.redis_auth_secret_arn,
          "${var.redis_auth_secret_arn}*",
          aws_secretsmanager_secret.jwt.arn,
          aws_secretsmanager_secret.pii.arn,
          aws_secretsmanager_secret.webhook_secret_key.arn
          ], [for s in aws_secretsmanager_secret.mtls : s.arn], values(var.service_secret_arns),
        var.kafka_sasl_secret_arn != "" ? [var.kafka_sasl_secret_arn] : [])
      },
      {
        Effect = "Allow"
        Action = [
          "kms:Decrypt"
        ]
        Resource = length(var.kms_key_arns) > 0 ? var.kms_key_arns : ["*"]
      }
    ]
  })
}

# B. Task Application Role (Access S3 buckets & KMS)
resource "aws_iam_role" "ecs_task" {
  name = "${var.project_name}-${var.environment}-ecs-task-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Action = "sts:AssumeRole"
        Effect = "Allow"
        Principal = {
          Service = "ecs-tasks.amazonaws.com"
        }
      }
    ]
  })

  tags = {
    Name        = "${var.project_name}-${var.environment}-ecs-task-role"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

resource "aws_iam_role_policy" "ecs_task_s3" {
  count = length(var.s3_bucket_arns) > 0 ? 1 : 0
  name  = "${var.project_name}-${var.environment}-ecs-s3-policy"
  role  = aws_iam_role.ecs_task.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = [
          "s3:GetObject",
          "s3:PutObject",
          "s3:ListBucket"
        ]
        Resource = concat(
          var.s3_bucket_arns,
          [for arn in var.s3_bucket_arns : "${arn}/*"]
        )
      },
      {
        Effect = "Allow"
        Action = [
          "kms:GenerateDataKey",
          "kms:Decrypt"
        ]
        Resource = length(var.kms_key_arns) > 0 ? var.kms_key_arns : ["*"]
      }
    ]
  })
}

# ==============================================================================
# 4. CloudWatch Log Groups
# ==============================================================================

resource "aws_cloudwatch_log_group" "services" {
  for_each = local.services

  name              = "/ecs/${var.project_name}-${var.environment}/${each.key}"
  retention_in_days = var.log_retention_in_days

  tags = {
    Name        = "${var.project_name}-${var.environment}-${each.key}-logs"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

# ==============================================================================
# 5. Application Load Balancer Target Groups & Routing Rules
# ==============================================================================

resource "aws_lb_target_group" "services" {
  for_each = local.public_services

  name                 = "pg-stg-${substr(each.key, 0, 25)}"
  port                 = each.value.port
  protocol             = "HTTP"
  vpc_id               = var.vpc_id
  target_type          = "ip"
  deregistration_delay = 15

  health_check {
    enabled             = true
    path                = each.value.health_path != "" ? each.value.health_path : "/"
    matcher             = "200-399"
    interval            = 30
    timeout             = 5
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }

  tags = {
    Name        = "${var.project_name}-${var.environment}-${each.key}-tg"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

resource "aws_lb_listener_rule" "services" {
  for_each = local.public_services

  listener_arn = var.alb_listener_arn
  priority     = each.value.priority

  action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.services[each.key].arn
  }

  condition {
    path_pattern {
      values = each.value.path_pattern
    }
  }
}

# ==============================================================================
# 6. ECS Task Definitions & Services
# ==============================================================================

resource "aws_ecs_task_definition" "services" {
  for_each = local.services

  family                   = "${var.project_name}-${var.environment}-${each.key}"
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = tostring(var.default_cpu)
  memory                   = tostring(var.default_memory)
  execution_role_arn       = aws_iam_role.ecs_execution.arn
  task_role_arn            = aws_iam_role.ecs_task.arn

  container_definitions = jsonencode([
    merge(
      {
        name      = each.key
        image     = "${lookup(var.ecr_repository_urls, each.key, "")}:${var.image_tag}"
        essential = true

        portMappings = concat(
          each.value.port > 0 ? [
            {
              containerPort = each.value.port
              hostPort      = each.value.port
              protocol      = "tcp"
            }
          ] : [],
          each.value.grpc_port > 0 ? [
            {
              containerPort = each.value.grpc_port
              hostPort      = each.value.grpc_port
              protocol      = "tcp"
            }
          ] : []
        )

        environment = concat([
          { name = "ENVIRONMENT", value = var.environment },
          { name = "DB_MIGRATE_MODE", value = var.db_migrate_mode },
          { name = "PORT", value = tostring(each.value.port) },
          { name = "GRPC_PORT", value = tostring(each.value.grpc_port) },
          { name = "DB_HOST", value = var.database_address },
          { name = "DB_PORT", value = tostring(var.database_port) },
          { name = "DB_NAME", value = var.database_name },
          { name = "REDIS_HOST", value = var.redis_endpoint },
          { name = "REDIS_PORT", value = tostring(var.redis_port) },
          { name = "NODE_PATH", value = "/app/node_modules:/app/services/${each.key}/node_modules" },
          { name = "LEDGER_SERVICE_ADDR", value = "ledger-service.payment-gateway.internal:50053" },
          { name = "MERCHANT_SERVICE_ADDR", value = "merchant-service.payment-gateway.internal:50052" },
          { name = "RISK_SERVICE_ADDR", value = "risk-service.payment-gateway.internal:50054" },
          { name = "PROVIDER_SERVICE_ADDR", value = "provider-service.payment-gateway.internal:50055" },
          { name = "AUTH_SERVICE_HOST", value = "auth-service.payment-gateway.internal" },
          { name = "AUTH_GRPC_PORT", value = "50051" },
          { name = "PAYMENT_SERVICE_ADDR", value = "payment-service.payment-gateway.internal:50051" },
          { name = "SETTLEMENT_SERVICE_ADDR", value = "settlement-service.payment-gateway.internal:50057" },
          { name = "NOTIFICATION_SERVICE_ADDR", value = "notification-service.payment-gateway.internal:50058" },
          { name = "WEBHOOK_SERVICE_ADDR", value = "webhook-service.payment-gateway.internal:50056" },
          { name = "PRICING_SERVICE_ADDR", value = "pricing-service.payment-gateway.internal:50064" },
          { name = "FX_SERVICE_ADDR", value = "fx-service.payment-gateway.internal:50067" },
          { name = "ROUTING_SERVICE_ADDR", value = "routing-service.payment-gateway.internal:50066" },
          { name = "LIQUIDITY_SERVICE_ADDR", value = "liquidity-service.payment-gateway.internal:50069" },
          { name = "COMPLIANCE_SERVICE_ADDR", value = "compliance-service.payment-gateway.internal:50070" },
          { name = "RECONCILIATION_SERVICE_ADDR", value = "reconciliation-service.payment-gateway.internal:50071" }
          ],
          # These read their gRPC port from SERVICE_PORT.
          contains(["fx-service", "routing-service", "liquidity-service", "compliance-service", "reconciliation-service"], each.key) ? [
            { name = "SERVICE_PORT", value = tostring(each.value.grpc_port) }
          ] : [],
          var.kafka_bootstrap_brokers != "" ? [
            { name = "KAFKA_BROKERS", value = var.kafka_bootstrap_brokers }
          ] : [],
          var.kafka_sasl_secret_arn != "" ? [
            { name = "KAFKA_SASL_MECHANISM", value = "SCRAM-SHA-512" }
          ] : [],
          # Shared settings, then this service's own (which win on the same name).
          [for name, value in merge(var.service_settings, lookup(var.service_settings_by_service, each.key, {})) : { name = name, value = value }]
        )

        secrets = concat([
          {
            name      = "JWT_SECRET"
            valueFrom = aws_secretsmanager_secret.jwt.arn
          },
          {
            name      = "DATABASE_CREDENTIALS"
            valueFrom = var.database_credentials_secret_arn
          },
          {
            name      = "DATABASE_URL"
            valueFrom = "${var.database_credentials_secret_arn}:database_url::"
          },
          {
            name      = "REDIS_AUTH"
            valueFrom = var.redis_auth_secret_arn
          },
          {
            name      = "REDIS_URL"
            valueFrom = "${var.redis_auth_secret_arn}:redis_url::"
          },
          # mTLS identity for gRPC (service-to-service). The loaders accept the
          # PEM itself in these variables, as well as a file path.
          { name = "MTLS_CA_CERT", valueFrom = "${aws_secretsmanager_secret.mtls[each.key].arn}:ca::" },
          { name = "MTLS_SERVER_CERT", valueFrom = "${aws_secretsmanager_secret.mtls[each.key].arn}:cert::" },
          { name = "MTLS_SERVER_KEY", valueFrom = "${aws_secretsmanager_secret.mtls[each.key].arn}:key::" }
          ],
          contains(["payment-service", "compliance-service"], each.key) ? [
            { name = "PII_ENCRYPTION_KEY", valueFrom = aws_secretsmanager_secret.pii.arn }
          ] : [],
          each.key == "merchant-service" ? [
            { name = "WEBHOOK_SECRET_ENCRYPTION_KEY", valueFrom = aws_secretsmanager_secret.webhook_secret_key.arn }
          ] : [],
          var.kafka_sasl_secret_arn != "" ? [
            { name = "KAFKA_SASL_USERNAME", valueFrom = "${var.kafka_sasl_secret_arn}:username::" },
            { name = "KAFKA_SASL_PASSWORD", valueFrom = "${var.kafka_sasl_secret_arn}:password::" }
          ] : [],
          [for name, arn in var.service_secret_arns : { name = name, valueFrom = arn }]
        )

        logConfiguration = {
          logDriver = "awslogs"
          options = {
            "awslogs-group"         = aws_cloudwatch_log_group.services[each.key].name
            "awslogs-region"        = var.aws_region
            "awslogs-stream-prefix" = "ecs"
          }
        }
      },
      each.key == "auth-service" ? { command = ["node", "dist/app.js"] } : {}
  )])

  tags = {
    Name        = "${var.project_name}-${var.environment}-${each.key}-taskdef"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

resource "aws_ecs_service" "services" {
  for_each = local.services

  name                               = each.key
  cluster                            = aws_ecs_cluster.main.id
  task_definition                    = aws_ecs_task_definition.services[each.key].arn
  desired_count                      = var.service_desired_count
  launch_type                        = "FARGATE"
  deployment_minimum_healthy_percent = var.deployment_minimum_healthy_percent
  deployment_maximum_percent         = var.deployment_maximum_percent
  health_check_grace_period_seconds  = contains(keys(local.public_services), each.key) ? 60 : 0

  # A rollout whose tasks keep failing stops and returns to the last good revision.
  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  network_configuration {
    subnets          = var.private_app_subnet_ids
    security_groups  = [lookup(var.security_group_ids, each.value.tier, "")]
    assign_public_ip = false
  }

  service_registries {
    registry_arn = aws_service_discovery_service.services[each.key].arn
  }

  dynamic "load_balancer" {
    for_each = contains(keys(local.public_services), each.key) ? [1] : []
    content {
      target_group_arn = aws_lb_target_group.services[each.key].arn
      container_name   = each.key
      container_port   = each.value.port
    }
  }

  depends_on = [
    aws_lb_listener_rule.services
  ]

  # The deploy workflows choose the running revision (and so the image);
  # Terraform must not roll a service back to the revision it last registered.
  lifecycle {
    ignore_changes = [task_definition]
  }

  tags = {
    Name        = "${var.project_name}-${var.environment}-${each.key}-service"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

# ==============================================================================
# 7. mTLS: a private CA and one certificate per service
# ==============================================================================
# Every service gets a certificate carrying its SPIFFE identity
# (spiffe://payment-gateway/ns/<environment>/sa/<service>) and its Cloud Map
# name, signed by this environment's CA. gRPC refuses to run without it.
# The private keys are in the Terraform state: keep the state encrypted and
# access-controlled (the S3 backend in bootstrap/ does both).

resource "tls_private_key" "mtls_ca" {
  algorithm   = "ECDSA"
  ecdsa_curve = "P256"
}

resource "tls_self_signed_cert" "mtls_ca" {
  private_key_pem       = tls_private_key.mtls_ca.private_key_pem
  is_ca_certificate     = true
  validity_period_hours = var.mtls_ca_validity_hours
  allowed_uses          = ["cert_signing", "crl_signing", "digital_signature"]

  subject {
    common_name  = "${var.project_name}-${var.environment}-mtls-ca"
    organization = var.project_name
  }
}

resource "tls_private_key" "mtls" {
  for_each    = local.services
  algorithm   = "ECDSA"
  ecdsa_curve = "P256"
}

resource "tls_cert_request" "mtls" {
  for_each        = local.services
  private_key_pem = tls_private_key.mtls[each.key].private_key_pem
  dns_names       = [each.key, "${each.key}.payment-gateway.internal"]
  uris            = ["spiffe://payment-gateway/ns/${var.environment}/sa/${each.key}"]

  subject {
    common_name  = each.key
    organization = var.project_name
  }
}

resource "tls_locally_signed_cert" "mtls" {
  for_each              = local.services
  cert_request_pem      = tls_cert_request.mtls[each.key].cert_request_pem
  ca_private_key_pem    = tls_private_key.mtls_ca.private_key_pem
  ca_cert_pem           = tls_self_signed_cert.mtls_ca.cert_pem
  validity_period_hours = var.mtls_cert_validity_hours
  early_renewal_hours   = var.mtls_cert_early_renewal_hours
  allowed_uses          = ["digital_signature", "key_encipherment", "server_auth", "client_auth"]
}

resource "aws_secretsmanager_secret" "mtls" {
  for_each                = local.services
  name                    = "${var.project_name}/${var.environment}/mtls/${each.key}"
  recovery_window_in_days = 7
}

resource "aws_secretsmanager_secret_version" "mtls" {
  for_each  = local.services
  secret_id = aws_secretsmanager_secret.mtls[each.key].id
  secret_string = jsonencode({
    ca   = tls_self_signed_cert.mtls_ca.cert_pem
    cert = tls_locally_signed_cert.mtls[each.key].cert_pem
    key  = tls_private_key.mtls[each.key].private_key_pem
  })
}

# ==============================================================================
# Release task: database migrations (one-off, never a service)
# Created when an ECR repository named "migrator" exists. The deploy workflow
# registers a revision with the release image and runs it before the services
# roll; service copies only verify (DB_MIGRATE_MODE=verify in production).
# ==============================================================================
locals {
  migrator_enabled = contains(keys(var.ecr_repository_urls), "migrator")
}

resource "aws_cloudwatch_log_group" "migrator" {
  count             = local.migrator_enabled ? 1 : 0
  name              = "/ecs/${var.project_name}-${var.environment}/migrator"
  retention_in_days = var.log_retention_in_days
}

resource "aws_ecs_task_definition" "migrator" {
  count                    = local.migrator_enabled ? 1 : 0
  family                   = "${var.project_name}-${var.environment}-migrator"
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = "512"
  memory                   = "1024"
  execution_role_arn       = aws_iam_role.ecs_execution.arn

  container_definitions = jsonencode([{
    name      = "migrator"
    image     = "${var.ecr_repository_urls["migrator"]}:${var.image_tag}"
    essential = true
    secrets = [{
      name      = "DATABASE_URL"
      valueFrom = "${var.database_credentials_secret_arn}:database_url::"
    }]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        "awslogs-group"         = aws_cloudwatch_log_group.migrator[0].name
        "awslogs-region"        = var.aws_region
        "awslogs-stream-prefix" = "ecs"
      }
    }
  }])
}
