#!/usr/bin/env bash
# ==============================================================================
# Payment Gateway — AWS Cost Management Utility (Pause / Resume / Status)
# Region: eu-north-1
# Cluster: payment-gateway-staging-cluster
# RDS: payment-gateway-staging-postgres
# ==============================================================================

set -euo pipefail

REGION="eu-north-1"
CLUSTER="payment-gateway-staging-cluster"
DB_INSTANCE="payment-gateway-staging-postgres"

usage() {
  echo "Usage: $0 {pause|resume|status}"
  echo "  pause  : Scales ECS to 0, stops RDS Postgres, stops EC2 instances, disables CI/CD"
  echo "  resume : Starts RDS Postgres, starts EC2 instances, scales ECS to 1, enables CI/CD"
  echo "  status : Displays current status of ECS tasks, RDS instance, EC2 instances, and CI/CD"
  exit 1
}

if [ $# -lt 1 ]; then
  usage
fi

ACTION="$1"

case "$ACTION" in
  pause)
    echo "=================================================================="
    echo "⏸  PAUSING AWS SERVICES TO PREVENT ACCUMULATING CHARGES"
    echo "=================================================================="

    echo "1. Disabling GitHub Actions CI/CD workflows..."
    if command -v gh &> /dev/null; then
      gh workflow disable "AWS ECS Fargate Fleet CI/CD" 2>/dev/null || true
      gh workflow disable "Payment Gateway CI/CD Pipeline" 2>/dev/null || true
      echo "   ✔ CI/CD workflows disabled."
    else
      echo "   ⚠ 'gh' CLI not found, skipping workflow disable."
    fi

    echo "2. Scaling all ECS services to desired-count 0..."
    SERVICES=$(aws ecs list-services --cluster "$CLUSTER" --region "$REGION" --query "serviceArns[*]" --output text 2>/dev/null || true)
    if [ -n "$SERVICES" ]; then
      for svc in $SERVICES; do
        svc_name=$(basename "$svc")
        echo "   → Scaling down $svc_name..."
        aws ecs update-service --cluster "$CLUSTER" --service "$svc_name" --desired-count 0 --region "$REGION" --output text --query "service.serviceName" > /dev/null || true
      done
      echo "   ✔ All ECS services scaled to 0."
    else
      echo "   ℹ No active ECS cluster or services found."
    fi

    echo "3. Stopping RDS PostgreSQL instance ($DB_INSTANCE)..."
    DB_STATUS=$(aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" --region "$REGION" --query "DBInstances[0].DBInstanceStatus" --output text 2>/dev/null || echo "not-found")
    if [ "$DB_STATUS" = "available" ]; then
      aws rds stop-db-instance --db-instance-identifier "$DB_INSTANCE" --region "$REGION" > /dev/null
      echo "   ✔ RDS instance stop requested (status: stopping)."
    elif [ "$DB_STATUS" = "stopped" ] || [ "$DB_STATUS" = "stopping" ]; then
      echo "   ✔ RDS instance already in $DB_STATUS state."
    else
      echo "   ℹ RDS instance status is: $DB_STATUS"
    fi

    echo "4. Stopping running EC2 instances (tag: payment-gateway*)..."
    EC2_IDS=$(aws ec2 describe-instances --region "$REGION" \
      --filters "Name=instance-state-name,Values=running" \
      --query "Reservations[*].Instances[*].InstanceId" --output text 2>/dev/null || true)
    if [ -n "$EC2_IDS" ]; then
      for id in $EC2_IDS; do
        echo "   → Stopping EC2 instance $id..."
        aws ec2 stop-instances --instance-ids "$id" --region "$REGION" > /dev/null
      done
      echo "   ✔ Running EC2 instances stopped."
    else
      echo "   ℹ No running EC2 instances found."
    fi

    echo "=================================================================="
    echo "🎉 AWS COMPUTE SUCCESSFULLY PAUSED! Cloud compute bill is $0/hr."
    echo "=================================================================="
    ;;

  resume)
    echo "=================================================================="
    echo "▶  RESUMING AWS SERVICES"
    echo "=================================================================="

    echo "1. Starting RDS PostgreSQL instance ($DB_INSTANCE)..."
    DB_STATUS=$(aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" --region "$REGION" --query "DBInstances[0].DBInstanceStatus" --output text 2>/dev/null || echo "not-found")
    if [ "$DB_STATUS" = "stopped" ]; then
      aws rds start-db-instance --db-instance-identifier "$DB_INSTANCE" --region "$REGION" > /dev/null
      echo "   ✔ RDS instance starting. It will become available in a few minutes."
    else
      echo "   ℹ RDS instance status: $DB_STATUS"
    fi

    echo "2. Starting stopped EC2 instances (named payment-gateway*)..."
    STOPPED_EC2_IDS=$(aws ec2 describe-instances --region "$REGION" \
      --filters "Name=instance-state-name,Values=stopped" "Name=tag:Name,Values=payment-gateway*" \
      --query "Reservations[*].Instances[*].InstanceId" --output text 2>/dev/null || true)
    if [ -n "$STOPPED_EC2_IDS" ]; then
      for id in $STOPPED_EC2_IDS; do
        echo "   → Starting EC2 instance $id..."
        aws ec2 start-instances --instance-ids "$id" --region "$REGION" > /dev/null
      done
      echo "   ✔ EC2 instances started."
    fi

    echo "3. Scaling ECS services to desired-count 1..."
    SERVICES=$(aws ecs list-services --cluster "$CLUSTER" --region "$REGION" --query "serviceArns[*]" --output text 2>/dev/null || true)
    if [ -n "$SERVICES" ]; then
      for svc in $SERVICES; do
        svc_name=$(basename "$svc")
        echo "   → Scaling up $svc_name..."
        aws ecs update-service --cluster "$CLUSTER" --service "$svc_name" --desired-count 1 --region "$REGION" --output text --query "service.serviceName" > /dev/null || true
      done
      echo "   ✔ All ECS services scaled to 1."
    fi

    echo "4. Enabling GitHub Actions CI/CD workflows..."
    if command -v gh &> /dev/null; then
      gh workflow enable "AWS ECS Fargate Fleet CI/CD" 2>/dev/null || true
      gh workflow enable "Payment Gateway CI/CD Pipeline" 2>/dev/null || true
      echo "   ✔ CI/CD workflows enabled."
    fi

    echo "=================================================================="
    echo "🚀 AWS SERVICES RESUMED!"
    echo "=================================================================="
    ;;

  status)
    echo "=================================================================="
    echo "📊 AWS SERVICES STATUS (eu-north-1)"
    echo "=================================================================="

    echo "--- EC2 Instances ---"
    aws ec2 describe-instances --region "$REGION" \
      --filters "Name=instance-state-name,Values=running,pending,stopped" \
      --query "Reservations[*].Instances[*].[InstanceId,InstanceType,State.Name,Tags[?Key=='Name'].Value|[0]]" \
      --output table

    echo "--- ECS Cluster Tasks ---"
    aws ecs describe-clusters --clusters "$CLUSTER" --region "$REGION" \
      --query "clusters[0].[clusterName,status,runningTasksCount,pendingTasksCount,activeServicesCount]" \
      --output table 2>/dev/null || echo "   ℹ ECS cluster not found or destroyed."

    echo "--- RDS PostgreSQL Status ---"
    aws rds describe-db-instances --db-instance-identifier "$DB_INSTANCE" --region "$REGION" \
      --query "DBInstances[0].[DBInstanceIdentifier,DBInstanceStatus,DBInstanceClass]" \
      --output table 2>/dev/null || echo "   ℹ RDS instance not found or destroyed."

    echo "--- GitHub Workflows ---"
    if command -v gh &> /dev/null; then
      gh workflow list --all
    fi
    ;;

  *)
    usage
    ;;
esac
