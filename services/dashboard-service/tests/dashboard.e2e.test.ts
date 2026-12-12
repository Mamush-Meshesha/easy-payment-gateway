import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';
import { callPaymentRead } from '../src/payments/payment-read.client';

// Downstream gRPC calls are faked: these tests check what the BFF sends and
// that the merchant always comes from the verified token, never the request.
jest.mock('../src/payments/payment-read.client', () => ({ callPaymentRead: jest.fn() }));

const ledgerCalls: any[] = [];
jest.mock('@grpc/grpc-js', () => {
  const actual = jest.requireActual('@grpc/grpc-js');
  return {
    ...actual,
    loadPackageDefinition: (def: any) => {
      const loaded = actual.loadPackageDefinition(def);
      if (loaded.ledger) {
        loaded.ledger.LedgerService = class {
          GetLedgerEntriesPaginated(req: any, _md: any, cb: any) {
            ledgerCalls.push(req);
            cb(null, { entries: [], next_cursor: '' });
          }
        };
      }
      return loaded;
    },
  };
});

describe('Dashboard Service — Tenant Isolation', () => {
  const merchantAToken = generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_ADMIN', merchantId: 'merchant-A' }] });
  const noMerchantToken = generateAccessToken({ userId: 'user-2', roles: [{ role: 'MERCHANT_MEMBER' }] });

  it('GET /api/v1/dashboard/payments — allows authenticated merchant user', async () => {
    (callPaymentRead as jest.Mock).mockResolvedValueOnce({ payments: [], next_cursor: '', has_more: false });

    const res = await request(app)
      .get('/api/v1/dashboard/payments?merchantId=merchant-B')
      .set('Authorization', `Bearer ${merchantAToken}`);

    expect(res.status).toBe(200);
    expect(res.body).toEqual({ data: [], nextCursor: null, hasMore: false });
    const [method, req] = (callPaymentRead as jest.Mock).mock.calls[0];
    expect(method).toBe('GetPayments');
    expect(req.merchant_id).toBe('merchant-A');
  });

  it('GET /api/v1/dashboard/payments — rejects unauthenticated request', async () => {
    const res = await request(app).get('/api/v1/dashboard/payments');
    expect(res.status).toBe(401);
  });

  it('GET /api/v1/dashboard/balances — rejects user with no merchantId in token', async () => {
    const res = await request(app)
      .get('/api/v1/dashboard/balances')
      .set('Authorization', `Bearer ${noMerchantToken}`);

    // Authenticated but with no merchant: forbidden, not unauthenticated.
    expect(res.status).toBe(403);
  });

  it('GET /api/v1/dashboard/transactions — allows merchant user', async () => {
    const res = await request(app)
      .get('/api/v1/dashboard/transactions?merchantId=merchant-B')
      .set('Authorization', `Bearer ${merchantAToken}`);

    expect(res.status).toBe(200);
    expect(res.body.entries).toEqual([]);
    expect(ledgerCalls).toHaveLength(1);
    expect(ledgerCalls[0].merchant_id).toBe('merchant-A');
  });
});
