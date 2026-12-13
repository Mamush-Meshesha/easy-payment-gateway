const grpcErr = (code: number, details: string) => Object.assign(new Error(details), { code, details });

const row = {
  id: 'p-1', merchant_id: '', currency: 'KES', payment_method: 'MPESA', min_volume: '0',
  rate_bps: '250', fixed_fee: '1000', updated_at: '1765000000000', updated_by: 'admin-1',
};
const price = {
  id: 'p-1', merchantId: null, currency: 'KES', paymentMethod: 'MPESA', minVolume: 0,
  rateBps: 250, fixedFee: 1000, updatedAt: new Date(1765000000000).toISOString(), updatedBy: 'admin-1',
  corridorId: null, minFee: null, maxFee: null, allowBelowCost: false,
};

jest.mock('../src/services/network.clients', () => ({
  pricingClient: {
    ListPrices: jest.fn(),
    CreatePrice: jest.fn(),
    UpdatePrice: jest.fn(),
    DeletePrice: jest.fn(),
    ListPriceChanges: jest.fn(),
    ListSettings: jest.fn(),
    SaveSetting: jest.fn(),
  },
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';
import { pricingClient } from '../src/services/network.clients';

const client = pricingClient as unknown as Record<string, jest.Mock>;
const answer = (method: string, out: object) => client[method].mockImplementation((_req, cb) => cb(null, out));

describe('Admin price list', () => {
  const admin = `Bearer ${generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] })}`;
  const merchant = `Bearer ${generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm-1' }] })}`;
  const url = '/api/v1/admin/prices';

  it.each([
    ['get', url],
    ['get', `${url}/history`],
    ['post', url],
    ['put', `${url}/p-1`],
    ['delete', `${url}/p-1`],
  ] as const)('refuses a merchant: %s %s', async (method, path) => {
    const res = await request(app)[method](path).set('Authorization', merchant).send({ rateBps: 1, fixedFee: 0, reason: 'cheaper please' });
    expect(res.status).toBe(403);
    for (const fn of Object.values(client)) expect(fn).not.toHaveBeenCalled();
  });

  it('lists prices as numbers, with null for "every merchant"', async () => {
    answer('ListPrices', { prices: [row] });
    const res = await request(app).get(`${url}?currency=KES`).set('Authorization', admin);
    expect(res.status).toBe(200);
    expect(res.body).toEqual({ data: [price] });
    expect(client.ListPrices.mock.calls[0][0]).toEqual({ currency: 'KES', merchant_id: '' });
  });

  it('creates a price as the signed-in admin, never as one named in the body', async () => {
    answer('CreatePrice', row);
    const res = await request(app).post(url).set('Authorization', admin)
      .send({ currency: 'KES', paymentMethod: 'MPESA', rateBps: 250, fixedFee: 1000, reason: 'Kenya launch', actorId: 'someone-else' });
    expect(res.status).toBe(200);
    expect(client.CreatePrice.mock.calls[0][0]).toEqual({
      currency: 'KES', merchant_id: '', payment_method: 'MPESA', corridor_id: '', allow_below_cost: false, min_volume: '0', rate_bps: '250', fixed_fee: '1000', min_fee: '0', max_fee: '0', actor_id: 'admin-1', reason: 'Kenya launch',
    });
  });

  it.each([
    ['a fractional rate', { rateBps: 2.5, fixedFee: 0, reason: 'valid reason' }],
    ['a missing rate', { fixedFee: 0, reason: 'valid reason' }],
    ['a missing fixed fee', { rateBps: 250, reason: 'valid reason' }],
    ['no reason', { rateBps: 250, fixedFee: 0 }],
  ])('refuses a change with %s', async (_label, body) => {
    const res = await request(app).put(`${url}/p-1`).set('Authorization', admin).send(body);
    expect(res.status).toBe(400);
    expect(client.UpdatePrice).not.toHaveBeenCalled();
  });

  it('answers 409 for a scope that already has a price', async () => {
    client.CreatePrice.mockImplementation((_req, cb) => cb(grpcErr(6, 'a price already exists for this scope')));
    const res = await request(app).post(url).set('Authorization', admin).send({ currency: 'KES', rateBps: 250, fixedFee: 0, reason: 'valid reason' });
    expect(res.status).toBe(409);
  });

  it('deletes with a reason and shows the change in the history', async () => {
    answer('DeletePrice', {});
    const del = await request(app).delete(`${url}/p-1`).set('Authorization', admin).send({ reason: 'retired' });
    expect(del.status).toBe(204);
    expect(client.DeletePrice.mock.calls[0][0]).toEqual({ id: 'p-1', actor_id: 'admin-1', reason: 'retired' });

    answer('ListPriceChanges', { changes: [{ id: 'c-1', price_id: 'p-1', action: 'DELETE', before: row, after: null, actor_id: 'admin-1', reason: 'retired', changed_at: '1765000000000' }] });
    const res = await request(app).get(`${url}/history?currency=KES`).set('Authorization', admin);
    expect(res.body.data).toEqual([
      { id: 'c-1', priceId: 'p-1', action: 'DELETE', before: price, after: null, actorId: 'admin-1', reason: 'retired', changedAt: new Date(1765000000000).toISOString() },
    ]);
  });

  describe('partner costs, revenue shares and taxes', () => {
    const settings = '/api/v1/admin/pricing/settings';
    const meta = { id: '7', removed: false, changed_at: '1765000000000', actor_id: 'admin-1', reason: 'new contract' };

    it('lists each kind with its own value', async () => {
      answer('ListSettings', { settings: [{ ...meta, share: { corridor_id: '', lines: [{ party: 'LICENSEE', bps: '2000' }] } }] });
      const res = await request(app).get(`${settings}?kind=SHARE`).set('Authorization', admin);
      expect(res.body.data).toEqual([
        { id: 7, removed: false, changedAt: new Date(1765000000000).toISOString(), actorId: 'admin-1', reason: 'new contract', value: { corridorId: null, lines: [{ party: 'LICENSEE', bps: 2000 }] } },
      ]);
      expect((await request(app).get(`${settings}?kind=FEES`).set('Authorization', admin)).status).toBe(400);
      expect((await request(app).get(`${settings}?kind=COST`).set('Authorization', merchant)).status).toBe(403);
    });

    it('saves a cost as the signed-in admin', async () => {
      answer('SaveSetting', { ...meta, cost: { leg: 'PAYOUT', partner: 'MPESA', currency: 'KES', rate_bps: '50' } });
      const value = { leg: 'PAYOUT', partner: 'mpesa', currency: 'KES', rateBps: 50 };
      const res = await request(app).put(settings).set('Authorization', admin).send({ kind: 'COST', value, reason: 'new contract' });
      expect(res.status).toBe(200);
      expect(client.SaveSetting.mock.calls[0][0]).toEqual({
        setting: {
          cost: { leg: 'PAYOUT', partner: 'mpesa', currency: 'KES', rate_bps: '50', fixed_fee: '0', message_fee: '0', payments_per_message: '1' },
          removed: false, actor_id: 'admin-1', reason: 'new contract',
        },
      });
    });

    it.each([
      ['a fraction', { kind: 'TAX', value: { country: 'ET', name: 'VAT', rateBps: 15.5 }, reason: 'new law' }],
      ['an unknown kind', { kind: 'FEE', value: {}, reason: 'new law' }],
      ['no reason', { kind: 'TAX', value: { country: 'ET', name: 'VAT', rateBps: 1500 } }],
    ])('refuses %s', async (_label, body) => {
      expect((await request(app).put(settings).set('Authorization', admin).send(body)).status).toBe(400);
    });
  });
});
