jest.mock('../src/dal/prisma', () => jest.requireActual('./prisma-mock'));
jest.mock('../src/services/network.clients', () => {
  const ok = () => jest.fn((...args: any[]) => args[args.length - 1](null, { settlement_status: 'RETURN_PENDING' }));
  return {
    fxClient: { SetPositionLimit: ok(), SetExchangeRate: ok() },
    ledgerClient: { RecordFxTrade: ok(), PayPayable: ok() },
    paymentWriteClient: { ResolveReturn: ok() },
  };
});

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';
import { rows } from './prisma-mock';

const token = (userId: string, role = 'SUPER_ADMIN') => generateAccessToken({ userId, roles: [{ role, merchantId: role === 'SUPER_ADMIN' ? undefined : 'm' }] } as any);
const one = token('admin-1');
const two = token('admin-2');
const clients = () => jest.requireMock('../src/services/network.clients');
const api = '/api/v1/admin';
const as = (t: string, r: request.Test) => r.set('Authorization', `Bearer ${t}`);
const decide = (t: string, id: string, approve: boolean, note?: string) => as(t, request(app).post(`${api}/approvals/${id}/decision`)).send({ approve, note });

const trade = { id: '6f1c2a1e-8d4b-4f7a-9c1e-2b5d7a9e0f13', environment: 'LIVE', soldCurrency: 'ETB', soldAmount: 100, boughtCurrency: 'KES', boughtAmount: 80, bankReference: 'DEAL-1' };
const payment = '0f1c2a1e-8d4b-4f7a-9c1e-2b5d7a9e0f99';
const ask = async (t = one) => (await as(t, request(app).post(`${api}/fx/trades`)).send(trade)).body.approvalId as string;

beforeEach(() => void rows.splice(0));

describe('Changes that need a second administrator', () => {
  it('books a LIVE trade only once another administrator approved it', async () => {
    const id = await ask();
    expect(await ask()).toBe(id); // a second click is the same request
    expect(rows).toHaveLength(1);
    expect(clients().ledgerClient.RecordFxTrade).not.toHaveBeenCalled();

    expect((await decide(one, id, true)).status).toBe(403);
    expect(clients().ledgerClient.RecordFxTrade).not.toHaveBeenCalled();

    const res = await decide(two, id, true);
    expect(res.body).toMatchObject({ status: 'APPROVED', requestedBy: 'admin-1', decidedBy: 'admin-2' });
    expect(clients().ledgerClient.RecordFxTrade.mock.calls[0][0]).toMatchObject({ trade_id: trade.id, sold_amount: '100' });
    expect((await decide(two, id, true)).status).toBe(409);
    expect(clients().ledgerClient.RecordFxTrade).toHaveBeenCalledTimes(1);
  });

  it('asks for LIVE limits, payments of what is owed, and every rate', async () => {
    expect((await as(one, request(app).put(`${api}/fx/positions/LIVE/etb/limit`)).send({ limit: 5 })).status).toBe(202);
    expect((await as(one, request(app).post(`${api}/payables/payments`)).send({ id: trade.id, environment: 'LIVE', kind: 'TAX', holder: 'ET', currency: 'KES', amount: 4, bankReference: 'T' })).status).toBe(202);
    const rate = await as(one, request(app).put(`${api}/fx/rates/etb/kes`)).send({ rate: '2.25', source: 'desk' });
    expect(rate.status).toBe(202);
    expect(clients().fxClient.SetPositionLimit).not.toHaveBeenCalled();
    expect(clients().ledgerClient.PayPayable).not.toHaveBeenCalled();

    const list = (await as(two, request(app).get(`${api}/approvals`))).body;
    expect(list.waiting.map((a: any) => a.kind)).toEqual(['POSITION_LIMIT', 'PAYABLE_PAYMENT', 'FX_RATE']);
    await decide(two, rate.body.approvalId, true);
    // The rate keeps the name of who asked for it.
    expect(clients().fxClient.SetExchangeRate.mock.calls[0][0]).toEqual({ source_currency: 'ETB', target_currency: 'KES', rate: '2.25', source: 'desk', actor_id: 'admin-1' });
  });

  it('refuses an old request, and one that was rejected', async () => {
    const id = await ask();
    rows[0].expiresAt = new Date(Date.now() - 1);
    expect((await decide(two, id, true)).status).toBe(409);
    expect((await decide(two, id, false)).status).toBe(400); // why?
    expect((await decide(one, id, false, 'wrong amount')).body).toMatchObject({ status: 'REJECTED', note: 'wrong amount' }); // also by who asked
    rows[0].expiresAt = new Date(Date.now() + 1000);
    expect((await decide(two, id, true)).status).toBe(409);
    expect(clients().ledgerClient.RecordFxTrade).not.toHaveBeenCalled();
  });

  it('keeps a request without a clear answer, and closes a refused one', async () => {
    const id = await ask();
    const book = clients().ledgerClient.RecordFxTrade;
    book.mockImplementationOnce((_m: any, cb: any) => cb({ code: 14, details: 'ledger is down' }));
    expect((await decide(two, id, true)).status).toBe(503);
    expect(rows[0]).toMatchObject({ status: 'PENDING', decidedBy: null });
    book.mockImplementationOnce((_m: any, cb: any) => cb({ code: 9, details: 'no such currency' }));
    expect((await decide(two, id, true)).body).toMatchObject({ status: 'FAILED', note: 'no such currency' });
  });

  it('is for super admins only', async () => {
    const merchant = token('m-1', 'MERCHANT_OWNER');
    expect((await as(merchant, request(app).get(`${api}/approvals`))).status).toBe(403);
    expect((await decide(merchant, trade.id, true)).status).toBe(403);
    expect((await as(merchant, request(app).post(`${api}/returns/${payment}`)).send({ environment: 'TEST', action: 'RETRY' })).status).toBe(403);
  });
});

describe('Returns that the provider refused', () => {
  const resolve = (body: object) => as(one, request(app).post(`${api}/returns/${payment}`)).send(body);

  it('asks the provider again, and closes a LIVE one by hand only with two people', async () => {
    const send = clients().paymentWriteClient.ResolveReturn;
    expect((await resolve({ environment: 'LIVE', action: 'RETRY' })).body).toEqual({ settlementStatus: 'RETURN_PENDING' });
    expect(send.mock.calls[0][0]).toEqual({ payment_id: payment, action: 'RETRY', bank_reference: '' });

    const res = await resolve({ environment: 'LIVE', action: 'PAID', bankReference: ' SWIFT-9 ' });
    expect(res.status).toBe(202);
    expect(send).toHaveBeenCalledTimes(1);
    expect((await decide(two, res.body.approvalId, true)).status).toBe(200);
    expect(send.mock.calls[1][0]).toEqual({ payment_id: payment, action: 'PAID', bank_reference: 'SWIFT-9' });
  });

  it('refuses an unclear request', async () => {
    for (const bad of [{ action: 'PAID' }, { action: 'RETRY', bankReference: 'x' }, { action: 'DROP' }, { environment: 'X', action: 'RETRY' }]) {
      expect((await resolve({ environment: 'TEST', ...bad })).status).toBe(400);
    }
  });
});
