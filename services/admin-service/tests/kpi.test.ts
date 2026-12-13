const grpcErr = (code: number, details: string) => Object.assign(new Error(details), { code, details });
const C1 = '11111111-1111-1111-1111-111111111111';

jest.mock('../src/services/network.clients', () => ({
  routingClient: {
    ListCorridors: jest.fn((_r: any, _md: any, cb: any) =>
      cb(null, { corridors: [{ id: C1, src_country: 'ET', dst_country: 'KE', src_currency: 'ETB', dst_currency: 'KES', min_amount: '0', max_amount: '0', daily_limit: '0', used_today: '0' }] }),
    ),
    ListKpiBaselines: jest.fn((_r: any, _md: any, cb: any) =>
      cb(null, {
        baselines: [
          { id: 'b-1', corridor_id: C1, min_amount: '0', max_amount: '2000000', route_name: 'Bank wire', settlement_time_minutes: '4320', total_cost_bps: '850', source: 'Survey', measured_on: '2026-12-01', updated_by: 'admin-1', updated_at: '2026-12-02T00:00:00Z' },
        ],
      }),
    ),
    UpsertKpiBaseline: jest.fn((req: any, _md: any, cb: any) => cb(null, { ...req, id: req.id || 'b-2', updated_at: '2026-12-11T00:00:00Z' })),
    DeleteKpiBaseline: jest.fn((_r: any, _md: any, cb: any) => cb(grpcErr(5, 'KPI baseline not found'))),
  },
  paymentReadClient: {
    GetCorridorPayments: jest.fn((_r: any, _md: any, cb: any) =>
      cb(null, {
        truncated: false,
        payments: [
          { corridor_id: C1, amount: '1000000', cost_known: true, cost_ppm: '28330', paid_out: true, settlement_seconds: '600', cost_basis: 'ACTUAL', margin_known: true, margin: '9000' },
          { corridor_id: C1, amount: '3000000', cost_known: true, cost_ppm: '20000', paid_out: false, settlement_seconds: '0', cost_basis: 'MODEL', margin_known: true, margin: '-1000' },
          { corridor_id: C1, amount: '1500000', cost_known: false, cost_ppm: '0', paid_out: true, settlement_seconds: '1800' },
          { corridor_id: 'gone', amount: '500', cost_known: true, cost_ppm: '1', paid_out: false, settlement_seconds: '0' },
        ],
      }),
    ),
  },
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';
import { percentile, sample } from '../src/kpi/summary';

describe('Corridor KPIs vs baseline', () => {
  const admin = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
  const merchant = generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm-1' }] });
  const clients = () => require('../src/services/network.clients');
  const range = '?from=2026-12-01T00:00:00Z&to=2026-12-11T00:00:00Z';

  it('takes nearest-rank percentiles and leaves unmeasured values out', () => {
    expect(percentile([1, 2, 3, 4, 5, 6, 7, 8, 9, 10], 0.5)).toBe(5);
    expect(percentile([1, 2, 3, 4, 5, 6, 7, 8, 9, 10], 0.9)).toBe(9);
    expect(percentile([7], 0.9)).toBe(7);
    expect(sample([])).toEqual({ payments: 0, paidOut: 0, costKnown: 0, costActual: 0, settlementSeconds: null, costPpm: null, margin: null });
  });

  it('compares each corridor and amount band with its baseline, in the admin environment', async () => {
    const res = await request(app).get(`/api/v1/admin/kpis/corridors${range}`).set('Authorization', `Bearer ${admin}`).set('X-Environment', 'test');
    expect(res.status).toBe(200);
    expect(res.body.environment).toBe('TEST');
    expect(res.body.unknownCorridorPayments).toBe(1);
    const row = res.body.corridors[0];
    expect(row.sample).toEqual({ payments: 3, paidOut: 2, costKnown: 2, costActual: 1, settlementSeconds: { median: 600, p90: 1800 }, costPpm: { median: 20000, p90: 28330 }, margin: { payments: 2, total: 8000, ppm: 2000 } });
    // Band [0, 20,000.00): the 10,000.00 and 15,000.00 payments.
    expect(row.baselines[0].baseline).toMatchObject({ id: 'b-1', routeName: 'Bank wire', settlementTimeMinutes: 4320, totalCostBps: 850 });
    expect(row.baselines[0].sample).toMatchObject({ payments: 2, paidOut: 2, costKnown: 1, costPpm: { median: 28330, p90: 28330 } });

    const md = clients().paymentReadClient.GetCorridorPayments.mock.calls[0][1];
    const ctx = JSON.parse(Buffer.from(md.get('x-request-context')[0], 'base64').toString());
    expect(ctx).toMatchObject({ environment: 'TEST', roles: ['SUPER_ADMIN'], subjectId: 'admin-1' });
  });

  it('refuses bad input and non-admins', async () => {
    const noRange = await request(app).get('/api/v1/admin/kpis/corridors').set('Authorization', `Bearer ${admin}`);
    expect(noRange.status).toBe(400);
    const badEnv = await request(app).get(`/api/v1/admin/kpis/corridors${range}`).set('Authorization', `Bearer ${admin}`).set('X-Environment', 'PROD');
    expect(badEnv.status).toBe(400);
    const notAdmin = await request(app).get(`/api/v1/admin/kpis/corridors${range}`).set('Authorization', `Bearer ${merchant}`);
    expect(notAdmin.status).toBe(403);
  });

  it('saves a baseline as the signed-in admin and rejects fractional numbers', async () => {
    const body = { corridorId: C1, minAmount: 0, maxAmount: 0, routeName: 'Hawala', settlementTimeMinutes: 1440, totalCostBps: 600, source: 'Survey', measuredOn: '2026-12-01', updatedBy: 'spoof' };
    const res = await request(app).post('/api/v1/admin/kpis/baselines').set('Authorization', `Bearer ${admin}`).send(body);
    expect(res.status).toBe(200);
    expect(clients().routingClient.UpsertKpiBaseline.mock.calls[0][0]).toMatchObject({ id: '', updated_by: 'admin-1', total_cost_bps: 600 });

    const frac = await request(app).post('/api/v1/admin/kpis/baselines').set('Authorization', `Bearer ${admin}`).send({ ...body, totalCostBps: 6.5 });
    expect(frac.status).toBe(400);

    const missing = await request(app).delete('/api/v1/admin/kpis/baselines/b-9').set('Authorization', `Bearer ${admin}`);
    expect(missing.status).toBe(404);
  });
});
