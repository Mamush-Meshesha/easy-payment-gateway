#!/usr/bin/env bash
# Build the service images one at a time with a CPU cap, so a laptop stays usable.
#
#   scripts/build-images.sh                      # every service that has a build
#   scripts/build-images.sh payment-service ...  # only these
#   BUILD_CPUS=0-1 scripts/build-images.sh       # cores BuildKit may use (default: first half)
#
# BuildKit runs in its own container ("payment-gateway-limited" builder) limited
# to BUILD_CPUS; the default builder runs inside dockerd and cannot be limited.
# Uses docker-compose.yml only: docker-compose.override.yml tags the Go services
# as golang:alpine, so building with it overwrites the Go base image.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
BUILDER="${BUILD_BUILDER:-payment-gateway-limited}"
HALF=$(( $(nproc) / 2 )); [ "$HALF" -ge 1 ] || HALF=1
CPUS="${BUILD_CPUS:-0-$(( HALF - 1 ))}"
RETRIES="${BUILD_RETRIES:-3}"
COMPOSE=(docker compose -f docker-compose.yml)

if ! docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
  echo "Creating builder $BUILDER (cpus $CPUS)"
  docker buildx create --name "$BUILDER" --driver docker-container \
    --driver-opt "cpuset-cpus=$CPUS" --driver-opt default-load=true >/dev/null
fi
export BUILDX_BUILDER="$BUILDER"

if [ $# -gt 0 ]; then
  services=("$@")
else
  mapfile -t services < <("${COMPOSE[@]}" config --format json 2>/dev/null |
    python3 -c 'import json,sys; print("\n".join(n for n,s in json.load(sys.stdin)["services"].items() if "build" in s))')
fi

failed=()
for s in "${services[@]}"; do
  for try in $(seq 1 "$RETRIES"); do
    echo "== $s (attempt $try/$RETRIES)"
    if nice -n 10 "${COMPOSE[@]}" build "$s"; then continue 2; fi
    sleep 5
  done
  failed+=("$s")
done

if [ ${#failed[@]} -gt 0 ]; then
  echo "FAILED: ${failed[*]}" >&2
  exit 1
fi
echo "All ${#services[@]} images built."
