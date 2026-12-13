import { ComplianceServiceClient } from '@payment-gateway/protobuf/dist/generated/compliance';
import { Metadata } from '@grpc/grpc-js';
import { clientCredentialsFromEnv } from 'ts-grpc-auth';

const TIMEOUT_MS = 10_000;
let client: ComplianceServiceClient | undefined;

/** Whether nothing stands against verifying this business. Throws when that cannot be found out. */
export function merchantIsClear(merchantId: string): Promise<boolean> {
  const address = process.env.COMPLIANCE_SERVICE_ADDR;
  if (!address) return Promise.reject(new Error('COMPLIANCE_SERVICE_ADDR is not set'));
  client ??= new ComplianceServiceClient(address, clientCredentialsFromEnv());
  const deadline = new Date(Date.now() + TIMEOUT_MS);
  return new Promise((resolve, reject) => {
    client!.checkMerchant({ merchantId }, new Metadata(), { deadline }, (error, out) => (error ? reject(error) : resolve(out.clear)));
  });
}
