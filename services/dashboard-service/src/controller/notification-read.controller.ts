import { Request, Response, NextFunction } from 'express';
import { logger } from '../utils/logger';
import { buildRequestContext } from '../context/request-context.builder';
import { resolveTenantOrReply } from '../context/tenant';
import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import path from 'path';
import fs from 'fs';

import { getGrpcCredentials } from '../utils/grpc-credentials';

const PROTO_PATH = path.resolve(__dirname, '../../../../packages/protobuf/src/notification_read.proto');
const packageDefinition = protoLoader.loadSync(PROTO_PATH, {
  keepCase: true,
  longs: String,
  enums: String,
  defaults: true,
  oneofs: true,
});
const protoDescriptor = grpc.loadPackageDefinition(packageDefinition) as any;
const credentials = getGrpcCredentials();

const client = new protoDescriptor.notification_read.NotificationReadService(
  process.env.NOTIFICATION_SERVICE_ADDR || 'notification-service:50058',
  credentials
);

export class NotificationReadController {
  async getNotifications(req: Request, res: Response, next: NextFunction): Promise<void> {
    try {
      const user = (req as any).user;
      const tenant = resolveTenantOrReply(req, res);
      if (!tenant) return;
      let merchantId = tenant.merchantId;
      const isSuperAdmin = tenant.isSuperAdmin;
      if (isSuperAdmin && !merchantId) {
        merchantId = '';
      }

      const requestedLimit = Number(req.query.limit ?? 25);
      const limit = Number.isInteger(requestedLimit) && requestedLimit > 0 ? Math.min(requestedLimit, 100) : 25;
      const requestedOffset = Number(req.query.offset ?? 0);
      const offset = Number.isInteger(requestedOffset) && requestedOffset >= 0 ? requestedOffset : 0;

      const environment = tenant.environment;
      const metadata = buildRequestContext(user, environment, merchantId);

      client.GetNotifications({ merchant_id: merchantId, limit, offset }, metadata, (err: any, response: any) => {
        try {
          if (err) {
            logger.error('gRPC GetNotifications error', { error: err.message });
            res.status(502).json({ error: 'Failed to fetch notifications' });
            return;
          }

          const data = (response?.notifications || []).map((n: any) => ({
            id: n.id,
            channel: n.type,
            recipient: n.recipient,
            subject: n.subject || null,
            status: n.status,
            error: n.error_details || null,
            createdAt: n.created_at,
          }));
          const total = response?.total || 0;
          const page = Math.floor(offset / limit) + 1;
          const totalPages = Math.ceil(total / limit);

          res.json({
            data,
            total,
            page,
            limit,
            totalPages
          });
        } catch (callbackErr) {
          next(callbackErr);
        }
      });
    } catch (err) {
      next(err);
    }
  }
}
