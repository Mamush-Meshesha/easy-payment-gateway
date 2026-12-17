variable "project_name" {
  type = string
}

variable "environment" {
  type = string
}

variable "subnet_ids" {
  description = "Private subnets for the brokers; broker_count must be a multiple of their number"
  type        = list(string)
}

variable "security_group_id" {
  description = "Security group that admits the application tiers on the Kafka ports"
  type        = string
}

variable "kafka_version" {
  type    = string
  default = "3.6.0"
}

variable "broker_count" {
  type    = number
  default = 2

  validation {
    condition     = var.broker_count >= 2
    error_message = "Use at least two brokers so one can fail."
  }
}

variable "instance_type" {
  type    = string
  default = "kafka.m5.large"
}

variable "volume_size_gb" {
  type    = number
  default = 100
}

variable "log_retention_in_days" {
  type    = number
  default = 90
}
