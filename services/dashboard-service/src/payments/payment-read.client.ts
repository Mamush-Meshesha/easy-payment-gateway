import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import path from 'path';
import { getGrpcCredentials } from '../utils/grpc-credentials';

const PROTO_PATH = path.resolve(__dirname, '../../../../packages/protobuf/src/payment_read.proto');
const definition = protoLoader.loadSync(PROTO_PATH, { keepCase: true, longs: String, enums: String, defaults: true, oneofs: true });
const descriptor = grpc.loadPackageDefinition(definition) as any;

const client = new descriptor.payment_read.PaymentReadService(
  process.env.PAYMENT_SERVICE_ADDR || 'payment-service:50051',
  getGrpcCredentials(),
);

/** Calls a unary PaymentReadService method and resolves with its response. */
export function callPaymentRead<T = any>(method: string, request: object, metadata: grpc.Metadata): Promise<T> {
  return new Promise((resolve, reject) => {
    client[method](request, metadata, (err: grpc.ServiceError | null, res: T) => (err ? reject(err) : resolve(res)));
  });
}
