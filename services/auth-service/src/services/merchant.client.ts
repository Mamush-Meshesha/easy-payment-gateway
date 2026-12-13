import * as grpc from '@grpc/grpc-js';
import path from 'path';
import { readPem } from '../utils/pem';
import { MerchantProto } from '@payment-gateway/protobuf';

let client: MerchantProto.MerchantServiceClient | null = null;

export function getMerchantClient() {
  if (client) return client;

  const certDir = process.env.CERTS_DIR || '/app/certs';
  const caPath = process.env.MTLS_CA_CERT || path.join(certDir, 'ca.crt');
  // The service's own certificate is its client identity too (compose mounts it as server.crt/key).
  const certPath = process.env.MTLS_CLIENT_CERT || process.env.MTLS_SERVER_CERT || path.join(certDir, 'auth-service.crt');
  const keyPath = process.env.MTLS_CLIENT_KEY || process.env.MTLS_SERVER_KEY || path.join(certDir, 'auth-service.key');

  // mTLS is mandatory: a missing or unreadable certificate is an error, never plaintext.
  const credentials = grpc.credentials.createSsl(
    readPem(caPath),
    readPem(keyPath),
    readPem(certPath),
  );

  let target = process.env.MERCHANT_SERVICE_ADDR;
  if (!target) {
    const host = process.env.MERCHANT_SERVICE_HOST || 'merchant-service.payment-gateway.internal';
    const port = process.env.MERCHANT_GRPC_PORT || '50052';
    target = `${host}:${port}`;
  }
  
  client = new MerchantProto.MerchantServiceClient(
    target,
    credentials
  );

  return client;
}

export function provisionMerchantViaGrpc(merchantId: string, email: string, businessName: string): Promise<boolean> {
  return new Promise((resolve, reject) => {
    const c = getMerchantClient();
    // @ts-ignore
    c.provisionMerchant({ merchantId, email, businessName }, (error: any, response: any) => {
      if (error) {
        return reject(error);
      }
      if (!response.success) {
        return reject(new Error(response.error));
      }
      resolve(true);
    });
  });
}

export interface MerchantSummary {
  name: string;
  status: string;
}

/** How long login waits for a merchant's name before showing the id instead. */
const MERCHANT_LOOKUP_TIMEOUT_MS = Number(process.env.MERCHANT_LOOKUP_TIMEOUT_MS) || 1500;

/**
 * Name and status of a merchant, for display only (the workspace list).
 * Resolves null when merchant-service is slow or down: login must not depend on it.
 */
export function getMerchantSummary(merchantId: string): Promise<MerchantSummary | null> {
  return new Promise((resolve) => {
    const deadline = new Date(Date.now() + MERCHANT_LOOKUP_TIMEOUT_MS);
    getMerchantClient().getMerchant({ merchantId }, new grpc.Metadata(), { deadline }, (error, response) => {
      if (error || !response) {
        console.warn(`merchant lookup ${merchantId} failed: ${error?.message ?? 'empty response'}`);
        return resolve(null);
      }
      resolve({ name: response.legalName, status: response.status });
    });
  });
}
