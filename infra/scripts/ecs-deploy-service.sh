#!/usr/bin/env bash
# Rolls one ECS service to a release image and waits until it is stable.
# Takes the newest task definition of the service's family (so settings that
# Terraform registered are kept), swaps in the image, and updates the service.
# A rollout that keeps failing is rolled back by ECS (deployment circuit
# breaker); this script then exits 1.
#
# Usage: ecs-deploy-service.sh <cluster> <service> <image>
set -euo pipefail

cluster="${1:?cluster is required}"
service="${2:?service is required}"
image="${3:?image is required}"

current="$(aws ecs describe-services --cluster "$cluster" --services "$service" \
  --query 'services[0].taskDefinition' --output text)"
if [[ -z "$current" || "$current" == "None" ]]; then
  echo "ERROR: service ${service} not found in ${cluster}" >&2
  exit 1
fi
family="$(aws ecs describe-task-definition --task-definition "$current" \
  --query taskDefinition.family --output text)"

new_def="$(aws ecs describe-task-definition --task-definition "$family" --query taskDefinition --output json |
  jq --arg name "$service" --arg image "$image" '
    (.containerDefinitions[] | select(.name == $name) | .image) = $image
    | del(.taskDefinitionArn, .revision, .status, .requiresAttributes, .compatibilities, .registeredAt, .registeredBy)')"
if ! jq -e --arg name "$service" '.containerDefinitions | any(.name == $name)' <<<"$new_def" >/dev/null; then
  echo "ERROR: task family ${family} has no container named ${service}" >&2
  exit 1
fi
task_def_arn="$(aws ecs register-task-definition --cli-input-json "$new_def" \
  --query taskDefinition.taskDefinitionArn --output text)"

echo "Deploying ${service}: ${task_def_arn##*/} (${image##*/})"
aws ecs update-service --cluster "$cluster" --service "$service" \
  --task-definition "$task_def_arn" >/dev/null

# services-stable polls for up to 10 minutes; a slow rollout gets a second wait.
aws ecs wait services-stable --cluster "$cluster" --services "$service" ||
  aws ecs wait services-stable --cluster "$cluster" --services "$service"

running="$(aws ecs describe-services --cluster "$cluster" --services "$service" \
  --query 'services[0].deployments[?status==`PRIMARY`].taskDefinition | [0]' --output text)"
if [[ "$running" != "$task_def_arn" ]]; then
  echo "ERROR: ${service} did not settle on the new release (running ${running##*/}); ECS rolled it back" >&2
  exit 1
fi
echo "${service} is running ${task_def_arn##*/}"
