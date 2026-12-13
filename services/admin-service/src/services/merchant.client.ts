import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import path from 'path';
import { clientCredentialsFromEnv } from 'ts-grpc-auth';

const PROTO_PATH = path.resolve(__dirname, '../../../../packages/protobuf/src/merchant.proto');
const packageDefinition = protoLoader.loadSync(PROTO_PATH, {
  keepCase: true,
  longs: String,
  enums: String,
  defaults: true,
  oneofs: true,
});
const protoDescriptor = grpc.loadPackageDefinition(packageDefinition) as any;

// mTLS is mandatory; plaintext only with ALLOW_INSECURE_GRPC outside staging/production.
const credentials = clientCredentialsFromEnv();

export const merchantClient = new protoDescriptor.merchant.MerchantService(
  process.env.MERCHANT_SERVICE_ADDR || 'merchant-service:50052',
  credentials
);
