import { Request, Response, NextFunction } from 'express';
import { logger } from '../utils/logger';
import { buildRequestContext } from '../context/request-context.builder';
import { resolveTenantOrReply } from '../context/tenant';
import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import path from 'path';
import fs from 'fs';
import { serializeRequestContext } from 'ts-grpc-auth';

import { getGrpcCredentials } from '../utils/grpc-credentials';

const credentials = getGrpcCredentials();

const PROTO_PATH_LEDGER = path.resolve(__dirname, '../../../../packages/protobuf/src/ledger.proto');
const ledgerPackageDef = protoLoader.loadSync(PROTO_PATH_LEDGER, {
  keepCase: true, longs: String, enums: String, defaults: true, oneofs: true
});
const ledgerProtoDesc = grpc.loadPackageDefinition(ledgerPackageDef) as any;
const ledgerClient = new ledgerProtoDesc.ledger.LedgerService(
  process.env.LEDGER_SERVICE_ADDR || 'ledger-service:50053',
  credentials
);

/**
 * DashboardController — BFF aggregation layer for merchant UI.
 *
 * Each handler:
 *   1. Extracts the authenticated merchant from the verified JWT (req.user)
 *   2. Builds a RequestContext from the JWT — not from client-supplied headers
 *   3. Calls downstream services via gRPC with the context in metadata
 *   4. Downstream services independently enforce tenant isolation
 *
 * NOTE: gRPC clients would be injected via DI in a fuller implementation.
 * Here they are resolved at handler-time from environment config.
 */
export class DashboardController {
  /**
   * GET /api/v1/dashboard/payments
   * Retrieves payment summary for the authenticated merchant.
   * The merchant_id is taken from the JWT — NOT from the query string.
   */
  async getBalances(req: Request, res: Response, next: NextFunction): Promise<void> {
    try {
      const user = (req as any).user;
      const tenant = resolveTenantOrReply(req, res);
      if (!tenant) return;
      let merchantId = tenant.merchantId;
      const isSuperAdmin = tenant.isSuperAdmin;
      if (isSuperAdmin && !merchantId) {
        merchantId = '';
      }

      const environment = tenant.environment;
      const metadata = buildRequestContext(user, environment, merchantId);

      logger.info('Dashboard balance query', {
        merchantId,
        userId: user.userId,
      });

      ledgerClient.GetLedgerBalances({ 
        merchant_id: merchantId,
        currency: req.query.currency as string || ''
      }, metadata, (err: any, response: any) => {
        if (err) {
          logger.error('gRPC GetLedgerBalances error', { error: err.message });
          res.status(500).json({ error: 'Failed to fetch ledger balances' });
          return;
        }
        res.json(response || {});
      });
    } catch (err) {
      next(err);
    }
  }

  /**
   * GET /api/v1/dashboard/transactions
   */
  async getTransactions(req: Request, res: Response, next: NextFunction): Promise<void> {
    try {
      const user = (req as any).user;
      const tenant = resolveTenantOrReply(req, res);
      if (!tenant) return;
      let merchantId = tenant.merchantId;
      const isSuperAdmin = tenant.isSuperAdmin;
      if (isSuperAdmin && !merchantId) {
        merchantId = '';
      }

      const environment = tenant.environment;
      const metadata = buildRequestContext(user, environment, merchantId);

      const requested = Number(req.query.limit ?? 50);
      const limit = Number.isInteger(requested) && requested > 0 ? Math.min(requested, 100) : 50;

      ledgerClient.GetLedgerEntriesPaginated({
        merchant_id: merchantId,
        currency: typeof req.query.currency === 'string' ? req.query.currency : '',
        after_cursor: typeof req.query.cursor === 'string' ? req.query.cursor : '',
        limit,
      }, metadata, (err: any, response: any) => {
        if (err) {
          if (err.code === grpc.status.INVALID_ARGUMENT) { res.status(400).json({ error: 'Invalid cursor' }); return; }
          if (err.code === grpc.status.PERMISSION_DENIED) { res.status(403).json({ error: 'Forbidden' }); return; }
          logger.error('gRPC GetLedgerEntriesPaginated error', { error: err.message });
          res.status(502).json({ error: 'Failed to fetch ledger entries' });
          return;
        }
        try {
          res.json({
            entries: (response?.entries ?? []).map((e: any) => ({
              id: e.journal_entry_id,
              type: e.reference_type,
              referenceId: e.reference_id,
              providerTransactionId: e.provider_transaction_id || null,
              currency: e.currency,
              /** Total size of the entry, minor units. */
              amount: minorUnits(e.amount),
              /** What the entry did to this merchant's balances, minor units, signed. */
              changes: (e.changes ?? []).map((c: any) => ({ accountGroup: c.account_group, amount: minorUnits(c.amount) })),
              effectiveAt: e.effective_at,
            })),
            nextCursor: response?.next_cursor || null,
            hasMore: Boolean(response?.has_more),
          });
        } catch (mapErr: any) {
          logger.error('Ledger entry could not be represented', { error: mapErr.message });
          res.status(502).json({ error: 'Failed to fetch ledger entries' });
        }
      });
    } catch (err) {
      next(err);
    }
  }
}

/** int64 from the ledger (a string over gRPC) as a number; refuses values a JS number cannot hold exactly. */
function minorUnits(v: unknown): number {
  const n = Number(v);
  if (!Number.isSafeInteger(n)) throw new Error(`amount out of range: ${String(v)}`);
  return n;
}
