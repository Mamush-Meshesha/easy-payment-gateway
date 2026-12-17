#!/usr/bin/env bash
# Applies all reviewed, versioned database migrations across the gateway:
#   - 5 Node.js Prisma services via `prisma migrate deploy` (never `db push`)
#   - 15 Go services' embedded SQL migrations recorded in `schema_migrations`
#     with SHA-256 checksum verification and PostgreSQL advisory locking.
#
# Usage:
#   DATABASE_URL="postgresql://user:pass@host:5432/payment_gateway?sslmode=require" \
#     ./infra/scripts/run-migrations.sh
#
# Note: Never drops tables or data automatically. Safe to re-run idempotently.
set -euo pipefail

if [[ -z "${DATABASE_URL:-}" ]]; then
  echo "ERROR: DATABASE_URL is required" >&2
  exit 1
fi

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

append_schema() {
  local base="$1"
  local schema="$2"
  if [[ "$base" == *"?"* ]]; then
    echo "${base}&schema=${schema}"
  else
    echo "${base}?schema=${schema}"
  fi
}

echo "=== Applying Prisma versioned migrations (5 Node services) ==="
for pair in \
  "auth-service:auth" \
  "merchant-service:merchant" \
  "notification-service:notification" \
  "reporting-service:reporting" \
  "admin-service:admin"; do
  svc="${pair%%:*}"
  schema="${pair##*:}"
  echo "--- prisma migrate deploy: ${svc} (schema=${schema}) ---"
  (
    cd "${ROOT_DIR}/services/${svc}"
    DATABASE_URL="$(append_schema "$DATABASE_URL" "$schema")" npx prisma migrate deploy
  )
done

echo "=== Applying Go versioned SQL migrations (15 Go services) ==="
if ! command -v psql >/dev/null 2>&1; then
  echo "ERROR: psql is required to apply Go SQL migrations from shell" >&2
  exit 1
fi

apply_go_service() {
  local svc="$1"
  local schema="$2"
  local mig_dir="${ROOT_DIR}/services/${svc}/migrations"
  local tbl_ref="schema_migrations"
  local schema_sql=""
  if [[ -n "$schema" ]]; then
    tbl_ref="\"${schema}\".schema_migrations"
    schema_sql="CREATE SCHEMA IF NOT EXISTS \"${schema}\"; SET LOCAL search_path TO \"${schema}\", public;"
  fi

  for file in $(find "$mig_dir" -maxdepth 1 -name '*.sql' | sort); do
    local base version checksum
    base="$(basename "$file")"
    version="${base%.sql}"
    checksum="$(sha256sum "$file" | awk '{print $1}')"
    echo "--- go migrate: ${svc}/${version} ---"

    psql -v ON_ERROR_STOP=1 "$DATABASE_URL" <<SQL
BEGIN;
${schema_sql}
SELECT pg_advisory_xact_lock(hashtext('pg_migrate:${svc}'));
CREATE TABLE IF NOT EXISTS ${tbl_ref} (
  service TEXT NOT NULL,
  version TEXT NOT NULL,
  checksum TEXT NOT NULL,
  applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (service, version)
);
COMMIT;
SQL

    local existing
    existing="$(psql -At "$DATABASE_URL" -c "SELECT checksum FROM ${tbl_ref} WHERE service='${svc}' AND version='${version}' LIMIT 1;" || true)"
    if [[ -n "$existing" ]]; then
      if [[ "$existing" != "$checksum" ]]; then
        echo "ERROR: Checksum mismatch for ${svc}/${version}: db=${existing} file=${checksum}" >&2
        exit 1
      fi
      continue
    fi

    {
      echo "BEGIN;"
      [[ -n "$schema_sql" ]] && echo "$schema_sql"
      echo "SELECT pg_advisory_xact_lock(hashtext('pg_migrate:${svc}'));"
      cat "$file"
      echo ""
      echo "INSERT INTO ${tbl_ref} (service, version, checksum) VALUES ('${svc}', '${version}', '${checksum}');"
      echo "COMMIT;"
    } | psql -v ON_ERROR_STOP=1 "$DATABASE_URL" >/dev/null
  done
}

for svc in \
  billing-service compliance-service dispute-service fx-service \
  ledger-service liquidity-service payment-service pricing-service \
  provider-service reconciliation-service risk-service routing-service \
  settlement-service; do
  apply_go_service "$svc" ""
done

apply_go_service "transaction-service" "transaction"
apply_go_service "webhook-service" "webhook"

echo "=== ALL 20 SERVICES MIGRATED SUCCESSFULLY ==="

