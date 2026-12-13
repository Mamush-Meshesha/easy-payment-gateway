// What the admin console checks. Each target can be overridden by env, so a
// deployment with other hosts or ports needs no code change.

export type HealthGroup = 'infrastructure' | 'service' | 'worker';

export type HealthCheck =
  | { kind: 'postgres' }
  | { kind: 'redis'; url: string }
  | { kind: 'http'; url: string }
  | { kind: 'tcp'; address: string }
  | { kind: 'none'; why: string };

export interface HealthTarget {
  id: string;
  name: string;
  group: HealthGroup;
  /** On the path of a payment: if it is down, payments fail. */
  critical: boolean;
  check: HealthCheck;
}

const env = (key: string, fallback: string) => process.env[key] || fallback;
const http = (id: string, host: string) => ({ kind: 'http' as const, url: env(`${id.toUpperCase().replace(/-/g, '_')}_HEALTH_URL`, `http://${host}/health`) });

export function healthTargets(): HealthTarget[] {
  return [
    { id: 'postgres', name: 'Database (Postgres)', group: 'infrastructure', critical: true, check: { kind: 'postgres' } },
    { id: 'redis', name: 'Cache (Redis)', group: 'infrastructure', critical: true, check: { kind: 'redis', url: env('REDIS_URL', 'redis://redis:6379') } },
    { id: 'kafka', name: 'Event bus (Kafka)', group: 'infrastructure', critical: true, check: { kind: 'tcp', address: env('KAFKA_BROKERS', 'kafka:9092').split(',')[0] } },

    { id: 'auth-service', name: 'Auth', group: 'service', critical: true, check: http('auth-service', 'auth-service:3001') },
    { id: 'merchant-service', name: 'Merchants', group: 'service', critical: true, check: http('merchant-service', 'merchant-service:3002') },
    { id: 'payment-service', name: 'Payments', group: 'service', critical: true, check: http('payment-service', 'payment-service:8084') },
    { id: 'ledger-service', name: 'Ledger', group: 'service', critical: true, check: { kind: 'tcp', address: env('LEDGER_SERVICE_ADDR', 'ledger-service:50053') } },
    { id: 'provider-service', name: 'Providers', group: 'service', critical: true, check: { kind: 'tcp', address: env('PROVIDER_SERVICE_ADDR', 'provider-service:50055') } },
    { id: 'risk-service', name: 'Risk', group: 'service', critical: true, check: { kind: 'tcp', address: env('RISK_SERVICE_ADDR', 'risk-service:50054') } },
    { id: 'routing-service', name: 'Routing', group: 'service', critical: true, check: { kind: 'tcp', address: env('ROUTING_SERVICE_ADDR', 'routing-service:50066') } },
    // Every payment is checked by it before it is collected.
    { id: 'compliance-service', name: 'Compliance', group: 'service', critical: true, check: { kind: 'tcp', address: env('COMPLIANCE_SERVICE_ADDR', 'compliance-service:50070') } },
    // Without it collected cross-border payments wait and nobody is paid out.
    { id: 'liquidity-service', name: 'Liquidity', group: 'service', critical: false, check: { kind: 'tcp', address: env('LIQUIDITY_SERVICE_ADDR', 'liquidity-service:50069') } },
    { id: 'fx-service', name: 'FX', group: 'service', critical: false, check: { kind: 'tcp', address: env('FX_SERVICE_ADDR', 'fx-service:50067') } },
    { id: 'pricing-service', name: 'Pricing', group: 'service', critical: true, check: { kind: 'tcp', address: env('PRICING_SERVICE_ADDR', 'pricing-service:50064') } },
    { id: 'webhook-service', name: 'Webhooks', group: 'service', critical: false, check: { kind: 'tcp', address: env('WEBHOOK_SERVICE_ADDR', 'webhook-service:50056') } },
    { id: 'settlement-service', name: 'Settlements', group: 'service', critical: false, check: http('settlement-service', 'settlement-service:3010') },
    { id: 'reconciliation-service', name: 'Reconciliation', group: 'service', critical: false, check: { kind: 'tcp', address: env('RECONCILIATION_SERVICE_ADDR', 'reconciliation-service:50071') } },
    { id: 'dispute-service', name: 'Disputes', group: 'service', critical: false, check: http('dispute-service', 'dispute-service:3017') },
    { id: 'billing-service', name: 'Billing', group: 'service', critical: false, check: http('billing-service', 'billing-service:3016') },
    { id: 'notification-service', name: 'Notifications', group: 'service', critical: false, check: http('notification-service', 'notification-service:3007') },
    { id: 'reporting-service', name: 'Reporting', group: 'service', critical: false, check: http('reporting-service', 'reporting-service:3008') },
    { id: 'dashboard-service', name: 'Dashboard API', group: 'service', critical: false, check: http('dashboard-service', 'dashboard-service:3009') },

    { id: 'transaction-service', name: 'Transaction worker', group: 'worker', critical: false, check: { kind: 'none', why: 'A Kafka consumer with no health endpoint' } },
  ];
}

/** How long one check may take before it counts as down. */
export const timeoutMs = () => Number(process.env.HEALTH_CHECK_TIMEOUT_MS) || 2000;
/** Slower than this is reported as slow. */
export const slowMs = () => Number(process.env.HEALTH_SLOW_MS) || 500;
