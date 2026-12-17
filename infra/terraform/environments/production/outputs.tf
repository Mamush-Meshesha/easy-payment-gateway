output "vpc_id" {
  value = module.vpc.vpc_id
}

output "alb_dns_name" {
  value = module.ingress.alb_dns_name
}

output "cloudfront_domain_name" {
  value = module.cloudfront.cloudfront_domain_name
}

output "frontend_spa_bucket_name" {
  value = module.cloudfront.frontend_bucket_name
}

output "rds_proxy_endpoint" {
  value = module.rds.rds_proxy_endpoint
}

output "rds_instance_id" {
  value = module.rds.db_instance_id
}

output "redis_primary_endpoint_address" {
  value = module.elasticache.primary_endpoint_address
}

output "ecs_cluster_name" {
  value = module.ecs.cluster_name
}

output "alerts_sns_topic_arn" {
  description = "SNS topic ARN for operational alerts; publish a test alert here to verify I6 delivery"
  value       = module.monitoring.alerts_topic_arn
}

output "cloudwatch_dashboard_name" {
  value = module.monitoring.dashboard_name
}

