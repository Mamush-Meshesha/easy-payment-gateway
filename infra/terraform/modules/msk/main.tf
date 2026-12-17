# ==============================================================================
# Amazon MSK (Kafka) for service events: outbox relays, ledger postings,
# webhooks, notifications and reporting projections.
# Clients log in with SASL/SCRAM-SHA-512 over TLS; data is encrypted at rest.
# ==============================================================================

resource "aws_kms_key" "msk" {
  description             = "${var.project_name}-${var.environment} MSK data and SCRAM secret"
  deletion_window_in_days = 30
  enable_key_rotation     = true
}

resource "aws_kms_alias" "msk" {
  name          = "alias/${var.project_name}-${var.environment}-msk"
  target_key_id = aws_kms_key.msk.key_id
}

resource "aws_cloudwatch_log_group" "msk" {
  name              = "/aws/msk/${var.project_name}-${var.environment}"
  retention_in_days = var.log_retention_in_days
}

resource "aws_msk_configuration" "main" {
  name           = "${var.project_name}-${var.environment}-kafka"
  kafka_versions = [var.kafka_version]

  # Services create their topics on first use, as in the local stack.
  # Events are kept 14 days, like KAFKA_LOG_RETENTION_HOURS in docker-compose.
  server_properties = <<-PROPS
    auto.create.topics.enable=true
    default.replication.factor=${var.broker_count >= 3 ? 3 : var.broker_count}
    min.insync.replicas=${var.broker_count >= 3 ? 2 : 1}
    num.partitions=6
    log.retention.hours=336
    unclean.leader.election.enable=false
  PROPS
}

resource "aws_msk_cluster" "main" {
  cluster_name           = "${var.project_name}-${var.environment}-kafka"
  kafka_version          = var.kafka_version
  number_of_broker_nodes = var.broker_count

  broker_node_group_info {
    instance_type   = var.instance_type
    client_subnets  = var.subnet_ids
    security_groups = [var.security_group_id]

    storage_info {
      ebs_storage_info {
        volume_size = var.volume_size_gb
      }
    }
  }

  configuration_info {
    arn      = aws_msk_configuration.main.arn
    revision = aws_msk_configuration.main.latest_revision
  }

  client_authentication {
    sasl {
      scram = true
    }
  }

  encryption_info {
    encryption_at_rest_kms_key_arn = aws_kms_key.msk.arn
    encryption_in_transit {
      client_broker = "TLS"
      in_cluster    = true
    }
  }

  logging_info {
    broker_logs {
      cloudwatch_logs {
        enabled   = true
        log_group = aws_cloudwatch_log_group.msk.name
      }
    }
  }
}

# SCRAM login shared by the services. MSK requires the AmazonMSK_ name prefix
# and a customer-managed KMS key on the secret.
resource "random_password" "scram" {
  length  = 40
  special = false
}

resource "aws_secretsmanager_secret" "scram" {
  name                    = "AmazonMSK_${var.project_name}-${var.environment}-services"
  description             = "SASL/SCRAM login of the services to MSK"
  kms_key_id              = aws_kms_key.msk.key_id
  recovery_window_in_days = 7
}

resource "aws_secretsmanager_secret_version" "scram" {
  secret_id = aws_secretsmanager_secret.scram.id
  secret_string = jsonencode({
    username = "services"
    password = random_password.scram.result
  })
}

resource "aws_msk_scram_secret_association" "main" {
  cluster_arn     = aws_msk_cluster.main.arn
  secret_arn_list = [aws_secretsmanager_secret.scram.arn]

  depends_on = [aws_secretsmanager_secret_version.scram]
}
