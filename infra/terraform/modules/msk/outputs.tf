output "bootstrap_brokers" {
  description = "SASL/SCRAM over TLS broker list (port 9096)"
  value       = aws_msk_cluster.main.bootstrap_brokers_sasl_scram
}

output "scram_secret_arn" {
  description = "Secret holding the services' SCRAM username and password"
  value       = aws_secretsmanager_secret.scram.arn
}

output "kms_key_arn" {
  value = aws_kms_key.msk.arn
}

output "cluster_arn" {
  value = aws_msk_cluster.main.arn
}
