jest.mock('../src/services/merchant.client', () => ({
  merchantClient: {
    ListMerchants: jest.fn((req: any, meta: any, cb: any) => {
      cb(null, { merchants: [{ id: 'm-1', name: 'Test Merchant' }] });
    }),
    GetMerchant: jest.fn(),
    SuspendMerchant: jest.fn(),
    ApproveMerchant: jest.fn(),
    UpdateMerchantLimit: jest.fn(),
  },
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';

describe('Admin Service — Authorization', () => {
  const superAdminToken = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
  const merchantToken = generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_ADMIN', merchantId: 'merchant-A' }] });

  it('GET /api/v1/admin/merchants — allows SUPER_ADMIN', async () => {
    const res = await request(app)
      .get('/api/v1/admin/merchants')
      .set('Authorization', `Bearer ${superAdminToken}`);

    expect(res.status).toBe(200);
  });

  it('GET /api/v1/admin/merchants — blocks MERCHANT_ADMIN (403)', async () => {
    const res = await request(app)
      .get('/api/v1/admin/merchants')
      .set('Authorization', `Bearer ${merchantToken}`);

    expect(res.status).toBe(403);
  });

  it('GET /api/v1/admin/merchants — blocks unauthenticated (401)', async () => {
    const res = await request(app).get('/api/v1/admin/merchants');
    expect(res.status).toBe(401);
  });

  describe('Priority 4: Admin Controls & Operations', () => {
    it('POST /api/v1/admin/merchants/:id/freeze — freezes merchant account and ledger', async () => {
      const { merchantClient } = require('../src/services/merchant.client');
      merchantClient.SuspendMerchant.mockImplementationOnce((req: any, meta: any, cb: any) => {
        cb(null, { success: true, status: 'SUSPENDED' });
      });

      const res = await request(app)
        .post('/api/v1/admin/merchants/m-1/freeze')
        .set('Authorization', `Bearer ${superAdminToken}`)
        .send({ reason: 'Compliance fraud spike detected' });

      expect(res.status).toBe(200);
      expect(res.body.status).toBe('FROZEN');
      expect(res.body.merchantId).toBe('m-1');
    });

    it('GET & PUT /api/v1/admin/merchants/:id/providers — provider routing overrides', async () => {
      const getRes = await request(app)
        .get('/api/v1/admin/merchants/m-1/providers')
        .set('Authorization', `Bearer ${superAdminToken}`);

      expect(getRes.status).toBe(200);
      expect(Array.isArray(getRes.body)).toBe(true);

      const putRes = await request(app)
        .put('/api/v1/admin/merchants/m-1/providers')
        .set('Authorization', `Bearer ${superAdminToken}`)
        .send([
          { provider: 'TELEBIRR', enabled: true, priority: 1 },
          { provider: 'CBEBIRR', enabled: true, priority: 2 },
          { provider: 'STRIPE', enabled: false, priority: 3 },
        ]);

      expect(putRes.status).toBe(200);
      expect(putRes.body.message).toContain('Provider routing overrides applied successfully');
    });

    it('GET & PUT /api/v1/admin/merchants/:id/fees — custom fee schedules', async () => {
      const getRes = await request(app)
        .get('/api/v1/admin/merchants/m-1/fees')
        .set('Authorization', `Bearer ${superAdminToken}`);

      expect(getRes.status).toBe(200);
      expect(getRes.body.feeType).toBe('PERCENTAGE_AND_FIXED');

      const putRes = await request(app)
        .put('/api/v1/admin/merchants/m-1/fees')
        .set('Authorization', `Bearer ${superAdminToken}`)
        .send({
          feeType: 'PERCENTAGE_AND_FIXED',
          percentageFee: 0.015,
          fixedFee: 50,
          minimumFee: 50,
          maximumFee: 25000,
        });

      expect(putRes.status).toBe(200);
      expect(putRes.body.percentageFee).toBe(0.015);
      expect(putRes.body.fixedFee).toBe(50);
      expect(putRes.body.message).toContain('Custom fee schedule updated successfully');
    });

    it('GET & POST /api/v1/admin/kyc — KYC review and approval', async () => {
      const listRes = await request(app)
        .get('/api/v1/admin/kyc')
        .set('Authorization', `Bearer ${superAdminToken}`);

      expect(listRes.status).toBe(200);

      const approveRes = await request(app)
        .post('/api/v1/admin/kyc/kyc-profile-1/approve')
        .set('Authorization', `Bearer ${superAdminToken}`);

      expect(approveRes.status).toBe(200);
      expect(approveRes.body.message).toContain('KYC profile approved');
    });
  });
});
