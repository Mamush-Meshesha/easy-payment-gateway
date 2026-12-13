import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';

describe('Admin Service — Authorization', () => {
  const superAdminToken = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
  const merchantToken = generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_ADMIN', merchantId: 'merchant-A' }] });

  // A body-less status change gets past authorization and stops at validation.
  it('PUT /api/v1/admin/providers/:id/status — lets SUPER_ADMIN through', async () => {
    const res = await request(app).put('/api/v1/admin/providers/telebirr/status').set('Authorization', `Bearer ${superAdminToken}`).send({});
    expect(res.status).toBe(400);
  });

  it('PUT /api/v1/admin/providers/:id/status — blocks MERCHANT_ADMIN (403)', async () => {
    const res = await request(app).put('/api/v1/admin/providers/telebirr/status').set('Authorization', `Bearer ${merchantToken}`).send({});
    expect(res.status).toBe(403);
  });

  it('PUT /api/v1/admin/providers/:id/status — blocks unauthenticated (401)', async () => {
    const res = await request(app).put('/api/v1/admin/providers/telebirr/status').send({});
    expect(res.status).toBe(401);
  });
});
