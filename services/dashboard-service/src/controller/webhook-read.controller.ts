import { Request, Response } from 'express';
import { replyGrpcError } from '../utils/grpc-errors';
import { buildRequestContext } from '../context/request-context.builder';
import { resolveTenantOrReply } from '../context/tenant';
import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import path from 'path';

import { getGrpcCredentials } from '../utils/grpc-credentials';

const PROTO_PATH = path.resolve(__dirname, '../../../../packages/protobuf/src/webhook_read.proto');
const packageDefinition = protoLoader.loadSync(PROTO_PATH, {
  keepCase: true,
  longs: String,
  enums: String,
  defaults: true,
  oneofs: true,
});
const protoDescriptor = grpc.loadPackageDefinition(packageDefinition) as any;
const credentials = getGrpcCredentials();

const client = new protoDescriptor.webhook_read.WebhookReadService(
  process.env.WEBHOOK_SERVICE_ADDR || 'webhook-service:50056',
  credentials
);

const MAX_PAGE_SIZE = 100;
const DEFAULT_PAGE_SIZE = 25;

function call<T = any>(method: string, request: object, metadata: grpc.Metadata): Promise<T> {
  return new Promise((resolve, reject) => client[method](request, metadata, (err: any, res: T) => (err ? reject(err) : resolve(res))));
}

function scope(req: Request, res: Response) {
  const tenant = resolveTenantOrReply(req, res);
  if (!tenant) return null;
  if (!tenant.merchantId) {
    res.status(400).json({ error: 'Choose a merchant to see its webhook deliveries' });
    return null;
  }
  return { merchantId: tenant.merchantId, metadata: buildRequestContext((req as any).user, tenant.environment, tenant.merchantId) };
}

export function toDelivery(d: any) {
  return {
    id: d.id,
    eventType: d.event_type,
    status: d.status,
    attemptCount: Number(d.attempt_count) || 0,
    createdAt: d.created_at,
    nextRetryAt: d.next_retry_at || null,
    lastError: d.last_error || null,
    payload: d.payload,
  };
}

export class WebhookReadController {
  /** GET ?page&limit → deliveries in the caller's environment, newest first. */
  async getDeliveries(req: Request, res: Response): Promise<void> {
    const s = scope(req, res);
    if (!s) return;
    const limit = Math.min(Math.max(parseInt(String(req.query.limit), 10) || DEFAULT_PAGE_SIZE, 1), MAX_PAGE_SIZE);
    const page = Math.max(parseInt(String(req.query.page), 10) || 1, 1);
    try {
      const r = await call('GetWebhookDeliveries', { merchant_id: s.merchantId, limit, offset: (page - 1) * limit }, s.metadata);
      const total = Number(r.total) || 0;
      res.json({ data: (r.deliveries || []).map(toDelivery), total, page, limit, totalPages: Math.ceil(total / limit) });
    } catch (err) {
      replyGrpcError(res, err, 'webhook deliveries');
    }
  }

  /** POST /:id/replay → queues the delivery to be sent again. */
  async replayDelivery(req: Request, res: Response): Promise<void> {
    const s = scope(req, res);
    if (!s) return;
    try {
      await call('ReplayWebhookDelivery', { merchant_id: s.merchantId, delivery_id: String(req.params.id) }, s.metadata);
      res.status(202).json({ status: 'QUEUED' });
    } catch (err) {
      replyGrpcError(res, err, 'webhook delivery');
    }
  }
}
