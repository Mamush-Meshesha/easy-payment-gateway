jest.mock('../src/dal/prisma', () => jest.requireActual('./prisma-mock'));
const grpcErr = (code: number, details: string) => Object.assign(new Error(details), { code, details });

jest.mock('../src/services/network.clients', () => ({
  routingClient: {
    ListCorridors: jest.fn((req: any, cb: any) => cb(null, { corridors: [{ id: 'c-1', src_country: 'ET', src_currency: 'ETB', dst_currency: 'KES' }] })),
    UpsertCorridor: jest.fn((req: any, cb: any) => cb(null, { ...req, id: 'c-1' })),
    SetMerchantCorridor: jest.fn((req: any, cb: any) => cb(null, {})),
  },
  fxClient: {
    SetCorridorSpread: jest.fn((req: any, cb: any) => cb(null, { ...req, updated_at: '1765000000000' })),
    SetExchangeRate: jest.fn((req: any, cb: any) => cb(null, { updated_at: '1765000000' })),
    ListExchangeRates: jest.fn((req: any, cb: any) =>
      cb(null, {
        spreads: [{ corridor_id: 'c1', source_currency: 'ETB', target_currency: 'KES', spread_bps: '180', min_margin: '0', max_margin: '500', updated_by: 'admin-1', updated_at: '1765000000000' }],
        max_rate_age_seconds: '86400',
        min_sources: 2,
        outlier_band_bps: '200',
        pivot: 'USD',
        rates: [{ source_currency: 'ETB', target_currency: 'KES', rate: '2.25', source: 'demo', updated_at: '1765000000000', stale: true, reason: 'too few sources', sources: [{ source: 'demo', rate: '2.25', observed_at: '1765000000000', updated_by: 'admin-1', state: 'USED' }], updated_by: 'admin-1' }],
      }),
    ),
  },
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';

describe('Admin network config (FX rates, corridors)', () => {
  const admin = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
  const merchant = generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm-1' }] });
  const clients = () => require('../src/services/network.clients');

  it('sets an exchange rate, upper-casing the pair', async () => {
    const res = await request(app).put('/api/v1/admin/fx/rates/etb/kes')
      .set('Authorization', `Bearer ${admin}`).send({ rate: '2.25', source: 'demo' });
    expect(res.status).toBe(202); // waits for a second administrator (approvals.test.ts)
    expect(clients().fxClient.SetExchangeRate).not.toHaveBeenCalled();
  });

  it('lists rates with their effective rate, age and who set them', async () => {
    const res = await request(app).get('/api/v1/admin/fx/rates').set('Authorization', `Bearer ${admin}`);
    expect(res.status).toBe(200);
    expect(res.body).toEqual({
      spreads: [{ corridorId: 'c1', sourceCurrency: 'ETB', targetCurrency: 'KES', spreadBps: 180, minMargin: 0, maxMargin: 500, updatedBy: 'admin-1', updatedAt: new Date(1765000000000).toISOString() }],
      maxRateAgeSeconds: 86400,
      minSources: 2,
      outlierBandBps: 200,
      pivot: 'USD',
      rates: [{ sourceCurrency: 'ETB', targetCurrency: 'KES', rate: '2.25', source: 'demo', updatedAt: new Date(1765000000000).toISOString(), stale: true, reason: 'too few sources', updatedBy: 'admin-1',
        sources: [{ source: 'demo', rate: '2.25', observedAt: new Date(1765000000000).toISOString(), updatedBy: 'admin-1', state: 'USED' }] }],
    });
  });

  it('sets a spread in the currencies of the corridor itself', async () => {
    const put = (id: string, body: object) => request(app).put(`/api/v1/admin/corridors/${id}/fx-spread`).set('Authorization', `Bearer ${admin}`).send(body);
    const res = await put('c-1', { spreadBps: 180, maxMargin: 500, sourceCurrency: 'USD' });
    expect(res.status).toBe(200);
    expect(res.body).toMatchObject({ corridorId: 'c-1', sourceCurrency: 'ETB', targetCurrency: 'KES', spreadBps: 180, minMargin: 0, maxMargin: 500, updatedBy: 'admin-1' });
    expect((await put('c-2', { spreadBps: 180 })).status).toBe(404);
    for (const body of [{}, { spreadBps: -1 }, { spreadBps: 1.5 }, { spreadBps: '180' }]) expect((await put('c-1', body)).status).toBe(400);
    expect(clients().fxClient.SetCorridorSpread).toHaveBeenCalledTimes(1);
  });

  it('accepts camelCase corridors, answers in camelCase and refuses fractional amounts', async () => {
    const body = { srcCountry: 'ET', dstCountry: 'KE', srcCurrency: 'ETB', dstCurrency: 'KES', collectProvider: 'sandbox_et', payoutProvider: 'sandbox_ke', enabled: true, maxAmount: 500000 };
    const up = await request(app).put('/api/v1/admin/corridors').set('Authorization', `Bearer ${admin}`).send(body);
    expect(up.status).toBe(200);
    expect(up.body).toMatchObject({ id: 'c-1', srcCountry: 'ET', collectProvider: 'sandbox_et', maxAmount: 500000, minAmount: 0, usedToday: 0 });

    const bad = await request(app).put('/api/v1/admin/corridors').set('Authorization', `Bearer ${admin}`).send({ ...body, maxAmount: 12.5 });
    expect(bad.status).toBe(400);
  });

  it('requires rate and source', async () => {
    const res = await request(app).put('/api/v1/admin/fx/rates/ETB/KES')
      .set('Authorization', `Bearer ${admin}`).send({ rate: 2.25 });
    expect(res.status).toBe(400);
  });

  it('maps a rejected corridor to 400 with the reason', async () => {
    clients().routingClient.UpsertCorridor.mockImplementationOnce((req: any, cb: any) => cb(grpcErr(3, 'invalid corridor: src_country')));
    const res = await request(app).put('/api/v1/admin/corridors')
      .set('Authorization', `Bearer ${admin}`).send({ src_country: 'X' });
    expect(res.status).toBe(400);
    expect(res.body.message).toContain('src_country');
  });

  it('upserts a corridor and enables a merchant on it', async () => {
    const up = await request(app).put('/api/v1/admin/corridors').set('Authorization', `Bearer ${admin}`).send({
      src_country: 'ET', dst_country: 'KE', src_currency: 'ETB', dst_currency: 'KES',
      collect_provider: 'sandbox_et', payout_provider: 'sandbox_ke', enabled: true, daily_limit: 1000000,
    });
    expect(up.status).toBe(200);
    expect(up.body.id).toBe('c-1');
    expect(clients().routingClient.UpsertCorridor.mock.calls.at(-1)[0].daily_limit).toBe('1000000');

    const en = await request(app).put('/api/v1/admin/corridors/c-1/merchants/m-1')
      .set('Authorization', `Bearer ${admin}`).send({ enabled: true });
    expect(en.status).toBe(200);
    expect(clients().routingClient.SetMerchantCorridor).toHaveBeenCalledWith({ merchant_id: 'm-1', corridor_id: 'c-1', enabled: true }, expect.any(Function));
  });

  it('is SUPER_ADMIN only', async () => {
    const res = await request(app).put('/api/v1/admin/corridors').set('Authorization', `Bearer ${merchant}`).send({});
    expect(res.status).toBe(403);
    const list = await request(app).get('/api/v1/admin/corridors');
    expect(list.status).toBe(401);
  });
});
