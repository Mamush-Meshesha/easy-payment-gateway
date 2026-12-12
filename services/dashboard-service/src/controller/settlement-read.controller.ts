import { Request, Response, NextFunction } from 'express';
import { replyGrpcError } from '../utils/grpc-errors';
import { buildRequestContext } from '../context/request-context.builder';
import { resolveTenantOrReply } from '../context/tenant';
import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import path from 'path';
import fs from 'fs';

import { getGrpcCredentials } from '../utils/grpc-credentials';

const PROTO_PATH = path.resolve(__dirname, '../../../../packages/protobuf/src/settlement_read.proto');
const packageDefinition = protoLoader.loadSync(PROTO_PATH, {
  keepCase: true,
  longs: String,
  enums: String,
  defaults: true,
  oneofs: true,
});
const protoDescriptor = grpc.loadPackageDefinition(packageDefinition) as any;
const credentials = getGrpcCredentials();

const client = new protoDescriptor.settlement_read.SettlementReadService(
  process.env.SETTLEMENT_SERVICE_ADDR || 'settlement-service:50057',
  credentials
);

const LEDGER_PROTO_PATH = path.resolve(__dirname, '../../../../packages/protobuf/src/ledger.proto');
const ledgerPackageDef = protoLoader.loadSync(LEDGER_PROTO_PATH, {
  keepCase: true,
  longs: String,
  enums: String,
  defaults: true,
  oneofs: true,
});
const ledgerProtoDesc = grpc.loadPackageDefinition(ledgerPackageDef) as any;
const ledgerClient = new ledgerProtoDesc.ledger.LedgerService(
  process.env.LEDGER_SERVICE_ADDR || 'ledger-service:50053',
  credentials
);

const MAX_PAGE_SIZE = 100;
const DEFAULT_PAGE_SIZE = 25;

/** A payout row as the dashboard shows it; proto-loader keeps snake_case and int64 as strings. */
function toPayout(p: any) {
  return {
    id: p.id,
    amount: Number(p.amount) || 0,
    currency: p.currency,
    status: p.status,
    destination: p.destination_account || null,
    createdAt: p.created_at,
    updatedAt: p.updated_at,
  };
}

export class SettlementReadController {
  async getSettlements(req: Request, res: Response, next: NextFunction): Promise<void> {
    try {
      const user = (req as any).user;
      const tenant = resolveTenantOrReply(req, res);
      if (!tenant) return;
      let merchantId = tenant.merchantId;
      const isSuperAdmin = tenant.isSuperAdmin;
      if (isSuperAdmin && !merchantId) {
        if (req.query.merchantId) {
          merchantId = req.query.merchantId as string;
        } else {
          res.json({
            data: [],
            total: 0,
            page: 1,
            limit: parseInt(req.query.limit as string) || 50,
            totalPages: 0
          });
          return;
        }
      }

      const limit = Math.min(Math.max(parseInt(req.query.limit as string, 10) || DEFAULT_PAGE_SIZE, 1), MAX_PAGE_SIZE);
      const page = Math.max(parseInt(req.query.page as string, 10) || 1, 1);
      const metadata = buildRequestContext(user, tenant.environment, merchantId);

      client.GetSettlements({ merchant_id: merchantId, limit, offset: (page - 1) * limit }, metadata, (err: any, response: any) => {
        if (err) return replyGrpcError(res, err, 'payouts');
        const total = Number(response?.total) || 0;
        res.json({
          data: (response?.settlements || []).map(toPayout),
          total,
          page,
          limit,
          totalPages: Math.ceil(total / limit),
        });
      });
    } catch (err) {
      next(err);
    }
  }

  async getSettlementBalance(req: Request, res: Response, next: NextFunction): Promise<void> {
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

      ledgerClient.GetLedgerBalances({ merchant_id: merchantId }, metadata, (err: any, response: any) => {
        try {
          if (err) return replyGrpcError(res, err, 'balances');

          let availableBalance = 0;
          let pendingSettlement = 0;
          let currency = 'ETB';

          const balances = response?.balances || [];
          for (const b of balances) {
            // proto-loader runs with keepCase, so fields are snake_case.
            if (b.account_group === 'MERCHANT_PAYABLE') {
              availableBalance = parseInt(b.balance_minor_units) || 0;
              if (b.currency) currency = b.currency;
            } else if (b.account_group === 'SETTLEMENT_RESERVE') {
              pendingSettlement = parseInt(b.balance_minor_units) || 0;
              if (b.currency) currency = b.currency;
            }
          }

          res.json({
            availableBalance,
            pendingSettlement,
            currency,
            balances: balances.map((b: any) => ({
              accountId: b.account_id,
              accountGroup: b.account_group,
              currency: b.currency,
              balanceMinorUnits: parseInt(b.balance_minor_units) || 0
            }))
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
