output "alerts_topic_arn" {
  description = "SNS topic ARN for operational alerts (publish a test message here to verify phone/email delivery)"
  value       = aws_sns_topic.alerts.arn
}

output "alerts_kms_key_arn" {
  description = "KMS key ARN encrypting the operational alerts SNS topic"
  value       = aws_kms_key.alerts.arn
}

output "dashboard_name" {
  description = "CloudWatch operations dashboard name"
  value       = aws_cloudwatch_dashboard.gateway.dashboard_name
}

