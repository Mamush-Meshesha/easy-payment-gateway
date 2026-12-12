import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import path from 'path';
import { clientCredentialsFromEnv } from 'ts-grpc-auth';

// gRPC clients for the payment-network configuration owned by other services:
// providers (provider-service), corridors (routing-service) and exchange rates
// (fx-service). Their admin methods are restricted to admin-service by the gRPC
// policy, so they go through here.

function load(file: string): any {
  const def = protoLoader.loadSync(path.resolve(__dirname, '../../../../packages/protobuf/src', file), {
    keepCase: true,
    longs: String,
    enums: String,
    defaults: true,
    oneofs: true,
  });
  return grpc.loadPackageDefinition(def) as any;
}

// mTLS is mandatory; plaintext only with ALLOW_INSECURE_GRPC outside staging/production.
const creds = clientCredentialsFromEnv();

// Unset address = feature not configured: the endpoints answer 503.
export const routingClient = process.env.ROUTING_SERVICE_ADDR
  ? new (load('routing.proto').routing.RoutingService)(process.env.ROUTING_SERVICE_ADDR, creds)
  : null;

export const providerClient = process.env.PROVIDER_SERVICE_ADDR
  ? new (load('provider.proto').provider.ProviderService)(process.env.PROVIDER_SERVICE_ADDR, creds)
  : null;

export const fxClient = process.env.FX_SERVICE_ADDR
  ? new (load('fx.proto').fx.FxService)(process.env.FX_SERVICE_ADDR, creds)
  : null;

// Measured cross-border payments for the corridor KPIs (payment-service).
export const paymentReadClient = process.env.PAYMENT_SERVICE_ADDR
  ? new (load('payment_read.proto').payment_read.PaymentReadService)(process.env.PAYMENT_SERVICE_ADDR, creds)
  : null;

// Pools and settlement instructions (liquidity-service).
export const liquidityClient = process.env.LIQUIDITY_SERVICE_ADDR
  ? new (load('liquidity.proto').liquidity.LiquidityService)(process.env.LIQUIDITY_SERVICE_ADDR, creds)
  : null;

// Treasury trades are booked in the ledger (ledger-service).
export const ledgerClient = process.env.LEDGER_SERVICE_ADDR
  ? new (load('ledger.proto').ledger.LedgerService)(process.env.LEDGER_SERVICE_ADDR, creds)
  : null;

// The price list (pricing-service); its admin methods admit admin-service only.
export const pricingClient = process.env.PRICING_SERVICE_ADDR
  ? new (load('pricing.proto').pricing.v1.PricingService)(process.env.PRICING_SERVICE_ADDR, creds)
  : null;
