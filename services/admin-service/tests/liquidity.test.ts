const pool = {
  id: 'p1', environment: 'LIVE', country: 'ET', currency: 'ETB', partner: 'telebirr', min_balance: '100', target_balance: '500', max_balance: '0', enabled: true,
  balance: '400', balance_at: '2026-12-12T00:00:00Z', committed: '50', available: '350', state: 'OK', reports_balance: false, actor_id: 'admin-1',
};
const instruction = {
  id: 'i1', environment: 'LIVE', from_country: 'KE', from_currency: 'KES', from_amount: '2100', to_country: 'ET', to_currency: 'ETB', to_amount: '2400', route: 'HOLD',
  status: 'OPEN', payments: '3', reference: '', sold_amount: '0', bought_amount: '0', resolved_by: '', resolved_at: '', created_at: '2026-12-12T00:00:00Z',
  sent_at: '', bank_status: 'RJCT', bank_reason: 'AC01', send_problem: 'no bank account',
};
const account = { environment: 'LIVE', country: 'KE', currency: 'KES', name: 'EasyPay', bic: 'KCBLKENX', account: '111', opens_at: '08:00', cut_off: '15:00', actor_id: 'admin-1' };
const answers: Record<string, object> = {
  ListPools: { pools: [pool], waiting: [{ country: 'ET', currency: 'ETB', amount: '70', payments: '2', oldest: '2026-12-12T00:00:00Z' }] },
  SavePool: pool, RecordBalance: pool, ListInstructions: { instructions: [instruction] }, ResolveInstruction: { ...instruction, status: 'CONFIRMED' },
  ListBankAccounts: { accounts: [account] }, SaveBankAccount: account,
};
jest.mock('../src/services/network.clients', () => ({
  liquidityClient: Object.fromEntries(['ListPools', 'SavePool', 'RecordBalance', 'ListInstructions', 'ResolveInstruction', 'ListBankAccounts', 'SaveBankAccount'].map((m) => [m, jest.fn((_req: any, cb: any) => cb(null, answers[m]))])),
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';

const admin = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
const merchant = generateAccessToken({ userId: 'm-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm' }] });
const client = () => jest.requireMock('../src/services/network.clients').liquidityClient;
const api = '/api/v1/admin/liquidity';
const as = (token: string, r: request.Test) => r.set('Authorization', `Bearer ${token}`);

describe('Liquidity: pools and instructions', () => {
  const body = { environment: 'LIVE', country: 'ET', currency: 'ETB', partner: 'telebirr', minBalance: 100, targetBalance: 500, enabled: true };

  it('lists pools, what waits for money, and instructions', async () => {
    const pools = await as(admin, request(app).get(`${api}/pools?environment=LIVE`));
    expect(pools.body.pools[0]).toMatchObject({ id: 'p1', maxBalance: null, available: 350, state: 'OK', reportsBalance: false });
    expect(pools.body.waiting).toEqual([{ country: 'ET', currency: 'ETB', amount: 70, payments: 2, oldest: '2026-12-12T00:00:00Z' }]);
    const list = await as(admin, request(app).get(`${api}/instructions?environment=LIVE&status=OPEN`));
    expect(list.body.data[0]).toMatchObject({ from: { country: 'KE', currency: 'KES', amount: 2100 }, to: { amount: 2400 }, route: 'HOLD', reference: null, sentAt: null, bankStatus: 'RJCT', bankReason: 'AC01', sendProblem: 'no bank account' });
    expect((await as(admin, request(app).get(`${api}/pools`))).status).toBe(400);
  });

  it('saves with who did it', async () => {
    expect((await as(admin, request(app).put(`${api}/pools`)).send(body)).status).toBe(200);
    expect(client().SavePool.mock.calls[0][0]).toMatchObject({ partner: 'telebirr', min_balance: '100', max_balance: '0', actor_id: 'admin-1' });
    expect((await as(admin, request(app).put(`${api}/pools/p1/balance`)).send({ balance: 900 })).status).toBe(200);
    expect(client().RecordBalance.mock.calls[0][0]).toEqual({ pool_id: 'p1', balance: '900', actor_id: 'admin-1' });
    const done = await as(admin, request(app).post(`${api}/instructions/i1/resolve`)).send({ outcome: 'CONFIRMED', reference: 'B1', soldAmount: 2100, boughtAmount: 2390 });
    expect(done.status).toBe(200);
    expect(client().ResolveInstruction.mock.calls[0][0]).toEqual({ id: 'i1', outcome: 'CONFIRMED', reference: 'B1', sold_amount: '2100', bought_amount: '2390', actor_id: 'admin-1' });
  });

  it('keeps the bank accounts', async () => {
    const list = await as(admin, request(app).get(`${api}/accounts?environment=LIVE`));
    expect(list.body.data).toEqual([{ environment: 'LIVE', country: 'KE', currency: 'KES', name: 'EasyPay', bic: 'KCBLKENX', account: '111', opensAt: '08:00', cutOff: '15:00', updatedBy: 'admin-1' }]);
    const { actor_id: _a, opens_at: opensAt, cut_off: cutOff, ...rest } = account;
    const input = { ...rest, opensAt, cutOff };
    expect((await as(admin, request(app).put(`${api}/accounts`)).send(input)).status).toBe(200);
    expect(client().SaveBankAccount.mock.calls[0][0]).toEqual(account);
    expect((await as(admin, request(app).put(`${api}/accounts`)).send({ ...input, bic: ' ' })).status).toBe(400);
    expect((await as(admin, request(app).put(`${api}/accounts`)).send({ ...input, cutOff: 15 })).status).toBe(400);
    expect((await as(merchant, request(app).put(`${api}/accounts`)).send(input)).status).toBe(403);
  });

  it('refuses bad input and everybody but a super admin', async () => {
    for (const bad of [{ environment: '' }, { partner: undefined }, { enabled: 'yes' }, { minBalance: -1 }, { targetBalance: 1.5 }]) {
      expect((await as(admin, request(app).put(`${api}/pools`)).send({ ...body, ...bad })).status).toBe(400);
    }
    for (const bad of [{}, { outcome: 'DONE', reference: 'x' }, { outcome: 'REJECTED' }, { outcome: 'CONFIRMED', reference: 'x', soldAmount: '1' }]) {
      expect((await as(admin, request(app).post(`${api}/instructions/i1/resolve`)).send(bad)).status).toBe(400);
    }
    expect((await as(merchant, request(app).put(`${api}/pools`)).send(body)).status).toBe(403);
    expect(client().SavePool).not.toHaveBeenCalled();
  });
});
