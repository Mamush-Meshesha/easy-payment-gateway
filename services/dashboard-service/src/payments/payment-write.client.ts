import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import path from 'path';
import { getGrpcCredentials } from '../utils/grpc-credentials';

const PROTO_PATH = path.resolve(__dirname, '../../../../packages/protobuf/src/payment_write.proto');
const definition = protoLoader.loadSync(PROTO_PATH, { keepCase: true, longs: String, enums: String, defaults: true, oneofs: true });
const descriptor = grpc.loadPackageDefinition(definition) as any;

const client = new descriptor.payment_write.PaymentWriteService(
  process.env.PAYMENT_SERVICE_ADDR || 'payment-service:50051',
  getGrpcCredentials(),
);

export function quoteRefund(request: object, metadata: grpc.Metadata): Promise<any> {
  return new Promise((resolve, reject) => {
    client.QuoteRefund(request, metadata, (err: grpc.ServiceError | null, res: any) => (err ? reject(err) : resolve(res)));
  });
}

export function refundPayment(request: object, metadata: grpc.Metadata): Promise<any> {
  return new Promise((resolve, reject) => {
    client.RefundPayment(request, metadata, (err: grpc.ServiceError | null, res: any) => (err ? reject(err) : resolve(res)));
  });
}
