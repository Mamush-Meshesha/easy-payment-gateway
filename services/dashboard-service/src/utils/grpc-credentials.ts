import * as grpc from '@grpc/grpc-js';
import { clientCredentialsFromEnv } from 'ts-grpc-auth';

// mTLS is mandatory; plaintext only with ALLOW_INSECURE_GRPC outside staging/production.
export function getGrpcCredentials(): grpc.ChannelCredentials {
  return clientCredentialsFromEnv();
}
