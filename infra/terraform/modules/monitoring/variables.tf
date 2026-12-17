variable "project_name" {
  description = "Project name identifier"
  type        = string
}

variable "environment" {
  description = "Target deployment environment"
  type        = string
}

variable "aws_region" {
  description = "AWS deployment region"
  type        = string
}

variable "alert_emails" {
  description = "Operator email addresses subscribed to the SNS alerts topic"
  type        = list(string)
  default     = []
}

variable "alert_sms_numbers" {
  description = "E.164 phone numbers (e.g. +251911000000) subscribed to SNS SMS alerts"
  type        = list(string)
  default     = []
}

variable "alert_https_webhooks" {
  description = "HTTPS webhook endpoints (PagerDuty, Opsgenie, Slack bridge) subscribed to SNS alerts"
  type        = list(string)
  default     = []
}

variable "rds_instance_id" {
  description = "RDS DB instance identifier for CloudWatch alarms"
  type        = string
  default     = ""
}

variable "rds_connection_alarm_threshold" {
  description = "DatabaseConnections threshold before alarming (~75% of max_connections; ~300 for db.t4g.medium)"
  type        = number
  default     = 300
}

variable "alb_arn_suffix" {
  description = "ALB ARN suffix for CloudWatch metrics"
  type        = string
  default     = ""
}

variable "redis_replication_group_id" {
  description = "ElastiCache replication group ID"
  type        = string
  default     = ""
}

variable "ecs_cluster_name" {
  description = "ECS cluster name"
  type        = string
  default     = ""
}

variable "alert_log_groups" {
  description = "Map of service name -> CloudWatch log group name monitored for ALERT: entries"
  type        = map(string)
  default     = {}
}

