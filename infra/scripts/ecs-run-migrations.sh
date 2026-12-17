#!/usr/bin/env bash
# Runs the migration release task once on ECS and waits for it, before any
# service rolls. Fails (exit 1) unless the migrator container exits 0.
#
# Usage: ecs-run-migrations.sh <cluster> <task-family> <image>
#   cluster      e.g. payment-gateway-staging-cluster
#   task-family  e.g. payment-gateway-staging-migrator (Terraform output migrator_task_family)
#   image        the migrator image built for this release, e.g. <registry>/payment-gateway/migrator:<sha>
#
# The task uses the network settings of NETWORK_FROM_SERVICE (default
# transaction-service: private subnets, worker security group with database access).
set -euo pipefail

cluster="${1:?cluster is required}"
family="${2:?task family is required}"
image="${3:?image is required}"
from_service="${NETWORK_FROM_SERVICE:-transaction-service}"

echo "Registering ${family} with ${image}"
new_def="$(aws ecs describe-task-definition --task-definition "$family" --query taskDefinition --output json |
  jq --arg image "$image" '.containerDefinitions[0].image = $image
    | del(.taskDefinitionArn, .revision, .status, .requiresAttributes, .compatibilities, .registeredAt, .registeredBy)')"
task_def_arn="$(aws ecs register-task-definition --cli-input-json "$new_def" \
  --query taskDefinition.taskDefinitionArn --output text)"

network="$(aws ecs describe-services --cluster "$cluster" --services "$from_service" \
  --query 'services[0].networkConfiguration' --output json)"
if [[ -z "$network" || "$network" == "null" ]]; then
  echo "ERROR: no network settings found on service ${from_service} in ${cluster}" >&2
  exit 1
fi

echo "Running migrations (${task_def_arn})"
task_arn="$(aws ecs run-task --cluster "$cluster" --launch-type FARGATE \
  --task-definition "$task_def_arn" --network-configuration "$network" \
  --started-by "release-migrations" --query 'tasks[0].taskArn' --output text)"
if [[ -z "$task_arn" || "$task_arn" == "None" ]]; then
  echo "ERROR: the migration task did not start" >&2
  exit 1
fi

# tasks-stopped polls for up to 10 minutes; a long migration gets a second wait.
aws ecs wait tasks-stopped --cluster "$cluster" --tasks "$task_arn" ||
  aws ecs wait tasks-stopped --cluster "$cluster" --tasks "$task_arn"

read -r exit_code reason < <(aws ecs describe-tasks --cluster "$cluster" --tasks "$task_arn" \
  --query 'tasks[0].[containers[0].exitCode, stoppedReason]' --output text)
echo "Migration task stopped: exit=${exit_code} (${reason})"
echo "Logs: CloudWatch group /ecs/${family%-migrator}/migrator, task ${task_arn##*/}"
if [[ "$exit_code" != "0" ]]; then
  echo "ERROR: migrations failed; no service is deployed" >&2
  exit 1
fi
