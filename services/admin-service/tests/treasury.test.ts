jest.mock('../src/services/network.clients', () => ({
  fxClient: {
    ListFxPositions: jest.fn((_req: any, cb: any) =>
      cb(null, { positions: [{ currency: 'ETB', position: '-500', limit: '1000', state: 'OK', updated_by: 'admin-1' }, { currency: 'KES', position: '7', limit: '0', state: 'NO_LIMIT', updated_by: '' }] }),
    ),
    SetPositionLimit: jest.fn((_req: any, cb: any) => cb(null, {})),
  },
  ledgerClient: { RecordFxTrade: jest.fn((_req: any, cb: any) => cb(null, {})) },
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';

const admin = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
const merchant = generateAccessToken({ userId: 'm-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm' }] });
const clients = () => jest.requireMock('../src/services/network.clients');
const api = '/api/v1/admin/fx';
const as = (token: string, r: request.Test) => r.set('Authorization', `Bearer ${token}`);

describe('Treasury: currency positions', () => {
  const trade = { id: '6f1c2a1e-8d4b-4f7a-9c1e-2b5d7a9e0f13', environment: 'TEST', soldCurrency: 'ETB', soldAmount: 100, boughtCurrency: 'KES', boughtAmount: 80, bankReference: 'DEAL-1' };

  it('lists positions of one environment', async () => {
    const res = await as(admin, request(app).get(`${api}/positions?environment=TEST`));
    expect(res.body.data).toEqual([
      { currency: 'ETB', position: -500, limit: 1000, state: 'OK', updatedBy: 'admin-1' },
      { currency: 'KES', position: 7, limit: null, state: 'NO_LIMIT', updatedBy: null },
    ]);
    expect((await as(admin, request(app).get(`${api}/positions`))).status).toBe(400);
  });

  it('sets a limit and books a trade with who did it', async () => {
    expect((await as(admin, request(app).put(`${api}/positions/LIVE/etb/limit`)).send({ limit: 1000 })).status).toBe(200);
    expect(clients().fxClient.SetPositionLimit.mock.calls[0][0]).toEqual({ environment: 'LIVE', currency: 'ETB', limit: '1000', actor_id: 'admin-1' });
    expect((await as(admin, request(app).post(`${api}/trades`)).send(trade)).status).toBe(201);
    expect(clients().ledgerClient.RecordFxTrade.mock.calls[0][0]).toMatchObject({ trade_id: trade.id, sold_amount: '100', bought_amount: '80', bank_reference: 'DEAL-1' });
  });

  it('refuses bad input and everybody but a super admin', async () => {
    for (const limit of [0, -1, 1.5, '10', undefined]) expect((await as(admin, request(app).put(`${api}/positions/LIVE/ETB/limit`)).send({ limit })).status).toBe(400);
    for (const bad of [{ environment: 'x' }, { soldAmount: 0 }, { boughtAmount: 1.5 }, { bankReference: ' ' }, { id: undefined }]) {
      expect((await as(admin, request(app).post(`${api}/trades`)).send({ ...trade, ...bad })).status).toBe(400);
    }
    expect((await as(merchant, request(app).post(`${api}/trades`)).send(trade)).status).toBe(403);
    expect(clients().ledgerClient.RecordFxTrade).not.toHaveBeenCalled(); // calls are cleared between tests
  });
});
