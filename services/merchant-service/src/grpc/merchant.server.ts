import * as grpc from '@grpc/grpc-js';
import path from 'path';
import { MerchantServiceService, MerchantServiceServer } from '@payment-gateway/protobuf/dist/generated/merchant';
import { logger } from '../utils/logger';
import { applyAuthInterceptor, createServerCredentials, insecureGrpcAllowed, pemAvailable } from 'ts-grpc-auth';
import { ValidateApiKeyRequest, ValidateApiKeyResponse, GetMerchantConfigRequest, GetMerchantConfigResponse, GetWebhookConfigRequest, GetWebhookConfigResponse, GetPayoutDestinationRequest, GetPayoutDestinationResponse, ListMerchantsRequest, ListMerchantsResponse, SuspendMerchantRequest, SuspendMerchantResponse, UpdateMerchantLimitRequest, UpdateMerchantLimitResponse } from '@payment-gateway/protobuf/dist/generated/merchant';
import { prisma } from '../dal/prisma';
import { PayoutDestinationService } from '../services/payout-destination.service';
import { enabledMethodCodes } from '../services/payment-methods';
import { KYC_STATUS, ValidationError, kycTier } from '../services/kyc.service';
import { countryCode } from '../services/kyc-requirements';
import { MerchantAdminService } from '../services/merchant-admin.service';
import { ConflictError, NotFoundError } from '../services/errors';
import { decryptWebhookSecret } from '../utils/webhook-secret-crypto';

// The Authorization Matrix Policy
const S2S_POLICY: Record<string, string[]> = {
  '/merchant.MerchantService/ValidateApiKey': ['payment-service', 'settlement-service'],
  '/merchant.MerchantService/GetMerchantConfig': ['payment-service'],
  '/merchant.MerchantService/GetMerchant': ['payment-service', 'admin-service', 'auth-service', 'settlement-service', 'compliance-service'], // auth-service: merchant names for the login workspace list; settlement-service: country for statement VAT
  '/merchant.MerchantService/GetWebhookConfig': ['webhook-service'],
  '/merchant.MerchantService/GetPayoutDestination': ['settlement-service', 'compliance-service'],
  '/merchant.MerchantService/ListMerchants': ['admin-service', 'compliance-service'],
  '/merchant.MerchantService/SuspendMerchant': ['admin-service', 'compliance-service'],
  '/merchant.MerchantService/ApproveMerchant': ['admin-service'],
  '/merchant.MerchantService/UpdateMerchantLimit': ['admin-service'],
  '/merchant.MerchantService/ProvisionMerchant': ['auth-service'],
};

/** Who stands for the business, for screening. */
const representative = (p: { representativeName: string | null; representativeDob: string | null } | null) => ({
  representativeName: p?.representativeName ?? '',
  representativeBirthDate: p?.representativeDob ?? '',
});

function authPolicy(identity: { environment: string; serviceName: string }, fullMethod: string): boolean {
  const allowed = S2S_POLICY[fullMethod];
  if (!allowed) return false;
  return allowed.includes(identity.serviceName);
}

const merchantServiceHandler: MerchantServiceServer = {
  provisionMerchant: applyAuthInterceptor<any, any>(async (call: any, callback: any) => {
    try {
      const { merchantId, email, businessName } = call.request;
      
      const merchant = await prisma.merchant.upsert({
        where: { id: merchantId },
        update: {},
        create: {
          id: merchantId,
          legalName: businessName || 'Auto-Provisioned Merchant',
          displayName: businessName || 'Auto-Provisioned Merchant',
          country: 'ET', // Default for now
          defaultCurrency: 'ETB',
          status: 'ACTIVE' // Explicitly make active for self-serve signups
        }
      });
      
      logger.info('Provisioned merchant via gRPC from auth-service', { merchantId });
      callback(null, { success: true, error: '' });
    } catch (error: any) {
      logger.error(`[gRPC] Failed to provision merchant: ${error.message}`);
      callback(null, { success: false, error: error.message });
    }
  }, authPolicy, '/merchant.MerchantService/ProvisionMerchant'),

  getMerchantStatus: (call: any, callback: any) => {
    callback(null, { status: "ACTIVE", exists: true });
  },

  getMerchant: applyAuthInterceptor<any, any>(async (call: any, callback: any) => {
    try {
      const merchantId = call.request.merchantId;
      const merchant = await prisma.merchant.findUnique({
        where: { id: merchantId },
        include: { kycProfile: { select: { status: true, tier: true, taxId: true, representativeName: true, representativeDob: true } } }
      });
      if (!merchant) {
        callback({ code: grpc.status.NOT_FOUND, message: 'Merchant not found' }, null);
        return;
      }
      callback(null, { 
        id: merchant.id, 
        legalName: merchant.legalName, 
        status: merchant.status,
        displayName: merchant.displayName,
        liveEnabled: merchant.kycProfile?.status === KYC_STATUS.VERIFIED,
        kycTier: kycTier(merchant.kycProfile),
        // ISO alpha-2; stored values may be alpha-3. Empty when unknown.
        country: countryCode(merchant.country) ?? '',
        taxId: merchant.kycProfile?.taxId ?? '',
        defaultCurrency: merchant.defaultCurrency,
        ...representative(merchant.kycProfile),
      });
    } catch (error) {
      callback({ code: grpc.status.INTERNAL, message: 'Internal error' }, null);
    }
  }, authPolicy, '/merchant.MerchantService/GetMerchant'),

  validateApiKey: applyAuthInterceptor<ValidateApiKeyRequest, ValidateApiKeyResponse>(async (call: any, callback: any) => {
    try {
      const apiKeyRaw = call.request.apiKey;
      const crypto = require('crypto');
      const keyHash = crypto.createHash('sha256').update(apiKeyRaw).digest('hex');

      const apiKey = await prisma.apiKey.findUnique({
        where: { keyHash },
        include: { merchant: { include: { kycProfile: { select: { status: true } } } } }
      });

      // A LIVE key only works for a verified business (fail closed).
      const liveAllowed = apiKey?.environment.toUpperCase() !== 'LIVE' || apiKey.merchant.kycProfile?.status === KYC_STATUS.VERIFIED;
      if (apiKey && apiKey.status === 'ACTIVE' && apiKey.merchant.status === 'ACTIVE' && liveAllowed) {
        callback(null, { 
          isValid: true, 
          merchantId: apiKey.merchantId, 
          environment: apiKey.environment.toUpperCase()
        });
        return;
      }

      callback(null, { isValid: false, merchantId: '', environment: '' });
    } catch (error) {
      callback({ code: grpc.status.INTERNAL, message: 'Internal error' }, null);
    }
  }, authPolicy, '/merchant.MerchantService/ValidateApiKey'),

  getMerchantConfig: applyAuthInterceptor<GetMerchantConfigRequest, GetMerchantConfigResponse>(async (call: any, callback: any) => {
    try {
      const merchantId = call.request.merchantId;
      const merchant = await prisma.merchant.findUnique({
        where: { id: merchantId },
        include: { preferences: true, paymentMethods: true }
      });

      if (!merchant) {
        callback({ code: grpc.status.NOT_FOUND, message: 'Merchant not found' }, null);
        return;
      }

      const feeRouting = merchant.preferences?.transactionFeePayer || 'MERCHANT';
      const enabledMethods = enabledMethodCodes(merchant.paymentMethods);
      const version = merchant.preferences?.version || 1;

      callback(null, { 
        merchantId, 
        version,
        feeRouting,
        enabledPaymentMethods: enabledMethods
      });
    } catch (error) {
      callback({ code: grpc.status.INTERNAL, message: 'Internal error' }, null);
    }
  }, authPolicy, '/merchant.MerchantService/GetMerchantConfig'),

  getWebhookConfig: applyAuthInterceptor<GetWebhookConfigRequest, GetWebhookConfigResponse>(async (call: any, callback: any) => {
    try {
      const { merchantId, environment } = call.request;
      const envFilter = environment ? environment.toUpperCase() : 'LIVE';

      const config = await prisma.webhookConfig.findFirst({
        where: {
          merchantId,
          environment: envFilter,
          isActive: true,
        },
      });
      if (!config) {
        callback({ code: grpc.status.NOT_FOUND, message: `Webhook config not found for environment: ${envFilter}` }, null);
        return;
      }

      const resolved = resolveWebhookSigningSecrets(config, merchantId, envFilter);
      if (!resolved.ok) {
        callback({ code: grpc.status.FAILED_PRECONDITION, message: resolved.message }, null);
        return;
      }

      callback(null, {
        webhookUrl: config.url,
        hmacSecret: resolved.primarySecret,
        secondaryHmacSecret: resolved.secondarySecret,
        secondaryHmacExpiresAt: config.secondaryExpiresAt ? config.secondaryExpiresAt.toISOString() : '',
      });
    } catch (error) {
      logger.error('Failed to serve GetWebhookConfig', { error });
      callback({ code: grpc.status.INTERNAL, message: 'Internal error' }, null);
    }
  }, authPolicy, '/merchant.MerchantService/GetWebhookConfig'),

  getPayoutDestination: applyAuthInterceptor<GetPayoutDestinationRequest, GetPayoutDestinationResponse>(async (call: any, callback: any) => {
    try {
      const dest = await PayoutDestinationService.get(call.request.merchantId, call.request.currency);
      if (!dest) {
        return callback({ code: grpc.status.NOT_FOUND, message: 'no payout destination for this currency' }, null);
      }
      callback(null, {
        destinationToken: dest.accountRef, destinationBank: dest.bankCode || '', providerId: dest.providerCode,
        method: dest.method, country: dest.country, accountName: dest.accountName || '',
      });
    } catch (error) {
      callback({ code: grpc.status.INTERNAL, message: 'Internal error' }, null);
    }
  }, authPolicy, '/merchant.MerchantService/GetPayoutDestination'),

  listMerchants: applyAuthInterceptor<ListMerchantsRequest, ListMerchantsResponse>(async (call: any, callback: any) => {
    try {
      const limit = call.request.limit || 10;
      const offset = call.request.offset || 0;
      const merchants = await prisma.merchant.findMany({
        take: limit,
        skip: offset,
        orderBy: [{ createdAt: 'desc' }, { id: 'asc' }], // pages never overlap
        include: { kycProfile: { select: { representativeName: true, representativeDob: true } } }
      });
      const total = await prisma.merchant.count();
      
      const response: ListMerchantsResponse = {
        merchants: merchants.map((m: any) => ({
          id: m.id,
          legalName: m.legalName,
          status: m.status,
          createdAt: m.createdAt.toISOString(),
          displayName: m.displayName,
          country: countryCode(m.country) ?? '',
          ...representative(m.kycProfile),
        })),
        total
      };
      callback(null, response);
    } catch (error) {
      callback({ code: grpc.status.INTERNAL, message: 'Internal error' }, null);
    }
  }, authPolicy, '/merchant.MerchantService/ListMerchants'),

  // Same path as the admin HTTP routes: reason recorded, event published, transition checked.
  suspendMerchant: applyAuthInterceptor<SuspendMerchantRequest, SuspendMerchantResponse>(async (call: any, callback: any) => {
    await grpcStatusChange(call, callback, 'SUSPENDED', call.request.reason);
  }, authPolicy, '/merchant.MerchantService/SuspendMerchant'),

  approveMerchant: applyAuthInterceptor<any, any>(async (call: any, callback: any) => {
    await grpcStatusChange(call, callback, 'ACTIVE', 'Approved through the admin API');
  }, authPolicy, '/merchant.MerchantService/ApproveMerchant'),

  updateMerchantLimit: applyAuthInterceptor<UpdateMerchantLimitRequest, UpdateMerchantLimitResponse>(async (call: any, callback: any) => {
    try {
      const { merchantId, currency, minAmount, maxAmount } = call.request;
      
      await prisma.merchantLimit.upsert({
        where: { merchantId_currency: { merchantId, currency } },
        update: { minAmount: BigInt(minAmount), maxAmount: BigInt(maxAmount) },
        create: { merchantId, currency, minAmount: BigInt(minAmount), maxAmount: BigInt(maxAmount) }
      });
      
      logger.info('Merchant limits updated', { merchantId, currency, minAmount: minAmount.toString(), maxAmount: maxAmount.toString() });
      callback(null, { success: true });
    } catch (error) {
      callback({ code: grpc.status.INTERNAL, message: 'Internal error' }, null);
    }
  }, authPolicy, '/merchant.MerchantService/UpdateMerchantLimit')
};

export function resolveWebhookSigningSecrets(
  config: { id: string; secretHash?: string | null; secondarySecret?: string | null },
  merchantId: string,
  environment: string
): { ok: true; primarySecret: string; secondarySecret: string } | { ok: false; message: string } {
  if (!config.secretHash || !config.secretHash.trim()) {
    logger.error('ALERT: webhook config is missing a signing secret; delivery halted (fail-closed)', {
      alert: 'WEBHOOK_SIGNING_SECRET_MISSING',
      merchantId,
      environment,
      webhookConfigId: config.id,
    });
    return { ok: false, message: 'Webhook signing secret is missing; delivery halted' };
  }

  let primarySecret: string;
  try {
    primarySecret = decryptWebhookSecret(config.secretHash);
  } catch (err: unknown) {
    const reason = err instanceof Error ? err.message : 'decryption error';
    logger.error('ALERT: failed to decrypt primary webhook signing secret; delivery halted', {
      alert: 'WEBHOOK_SIGNING_SECRET_DECRYPT_FAILED',
      merchantId,
      environment,
      webhookConfigId: config.id,
      reason,
    });
    return { ok: false, message: 'Webhook signing secret could not be decrypted; delivery halted' };
  }

  let secondarySecret = '';
  if (config.secondarySecret && config.secondarySecret.trim()) {
    try {
      secondarySecret = decryptWebhookSecret(config.secondarySecret);
    } catch (err: unknown) {
      const reason = err instanceof Error ? err.message : 'decryption error';
      logger.error('ALERT: failed to decrypt secondary webhook signing secret; delivery halted', {
        alert: 'WEBHOOK_SECONDARY_SECRET_DECRYPT_FAILED',
        merchantId,
        environment,
        webhookConfigId: config.id,
        reason,
      });
      return { ok: false, message: 'Secondary webhook signing secret could not be decrypted; delivery halted' };
    }
  }

  return { ok: true, primarySecret, secondarySecret };
}

async function grpcStatusChange(call: any, callback: any, to: string, reason: string) {
  try {
    const caller = call.metadata?.get?.('x-caller-service')?.[0] ?? 'grpc';
    const m = await MerchantAdminService.changeStatus(call.request.merchantId, to, reason, String(caller));
    callback(null, { success: true, status: m.status });
  } catch (err: any) {
    if (err instanceof NotFoundError) return callback({ code: grpc.status.NOT_FOUND, message: err.message }, null);
    if (err instanceof ConflictError) return callback({ code: grpc.status.FAILED_PRECONDITION, message: err.message }, null);
    if (err instanceof ValidationError) return callback({ code: grpc.status.INVALID_ARGUMENT, message: err.message }, null);
    callback({ code: grpc.status.INTERNAL, message: 'Internal error' }, null);
  }
}

export function startGrpcServer() {
  const server = new grpc.Server();

  // Apply the generated TS service
  server.addService(MerchantServiceService, merchantServiceHandler as any);

  const certDir = process.env.CERT_DIR || path.resolve(__dirname, '../../../../infra/certs');
  const caPath = process.env.MTLS_CA_CERT || path.join(certDir, 'ca.crt');
  const certPath = process.env.MTLS_SERVER_CERT || path.join(certDir, 'merchant-service.crt');
  const keyPath = process.env.MTLS_SERVER_KEY || path.join(certDir, 'merchant-service.key');

  // mTLS is mandatory; plaintext only with ALLOW_INSECURE_GRPC outside staging/production.
  let credentials;
  if (pemAvailable(caPath) && pemAvailable(certPath) && pemAvailable(keyPath)) {
    credentials = createServerCredentials(caPath, certPath, keyPath);
    logger.info('Starting gRPC server with strict mTLS enabled.');
  } else if (insecureGrpcAllowed()) {
    logger.warn('mTLS certs not found; ALLOW_INSECURE_GRPC set, starting plaintext gRPC (development only).');
    credentials = grpc.ServerCredentials.createInsecure();
  } else {
    throw new Error('gRPC mTLS certificates not found (MTLS_CA_CERT, MTLS_SERVER_CERT, MTLS_SERVER_KEY or CERT_DIR)');
  }

  const port = process.env.GRPC_PORT || '50052';
  server.bindAsync(`0.0.0.0:${port}`, credentials, (err, boundPort) => {
    if (err) {
      logger.error('Failed to bind gRPC server:', err);
      return;
    }
    server.start();
    logger.info(`Merchant gRPC server listening on port ${boundPort}`);
  });
}
