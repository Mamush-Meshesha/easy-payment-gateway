-- The exporter's database user. It reads only the columns the queries need: no
-- names, phone numbers, references or message contents. Run as an administrator:
--   psql "$ADMIN_DATABASE_URL" -v password="$(cat monitoring-password)" -f role.sql
\set ON_ERROR_STOP on
SELECT 'CREATE ROLE monitoring LOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'monitoring') \gexec
ALTER ROLE monitoring PASSWORD :'password';
ALTER ROLE monitoring SET default_transaction_read_only = on;
ALTER ROLE monitoring SET statement_timeout = '10s';
GRANT pg_monitor TO monitoring;
GRANT USAGE ON SCHEMA public, webhook TO monitoring;
GRANT SELECT (id, environment, corridor_id, settlement_status, status, updated_at) ON payments TO monitoring;
GRANT SELECT (payment_id, leg, status, provider_code, started_at, completed_at, expected_at) ON payment_legs TO monitoring;
GRANT SELECT (id, src_country, dst_country, src_currency, dst_currency, enabled) ON corridors TO monitoring;
GRANT SELECT (status, created_at) ON payment_outbox_events TO monitoring;
GRANT SELECT (environment, netting, covered_at, netted_at, ended_at, expected_at) ON liquidity_payments TO monitoring;
GRANT SELECT (environment, route, status, created_at, settle_at, resolved_at) ON liquidity_instructions TO monitoring;
GRANT SELECT (environment, country, currency, partner, min_balance, balance, balance_at, enabled) ON liquidity_pools TO monitoring;
GRANT SELECT (pair, source, observed_at) ON fx_rate_readings TO monitoring;
GRANT SELECT (code, enabled, max_age_hours, checked_at) ON compliance_lists TO monitoring;
GRANT SELECT (environment, status, held, created_at, closed_at) ON compliance_cases TO monitoring;
GRANT SELECT (environment, partner, currency, late_after_hours, covered_to) ON recon_accounts TO monitoring;
GRANT SELECT (environment, partner, kind, status, created_at) ON recon_breaks TO monitoring;
GRANT SELECT (rail, direction, environment, minute, calls, failures) ON rail_healths TO monitoring;
GRANT SELECT (environment, status, updated_at) ON webhook.deliveries TO monitoring;
