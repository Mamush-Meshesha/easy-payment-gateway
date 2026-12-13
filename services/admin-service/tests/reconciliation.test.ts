const key = { environment: 'LIVE', partner: 'MPESA', currency: 'KES' };
const account = {
  key, format: '', late_after_hours: 24, pull: true, starts_at: '2026-12-01T00:00:00Z', covered_to: '2026-12-02T00:00:00Z', statement_balance: '0', balance_given: false,
  book_balance: '9800', ledger_balance: '9800', ledger_known: true, open_breaks: 1, waiting: 2, oldest_waiting: '', problem: '',
};
const statement = {
  id: 's1', key, source: 'FILE', file_name: 'a.csv', from: '2026-12-01T00:00:00Z', to: '2026-12-02T00:00:00Z', lines: 3, matched: 2, breaks: 1, closing_given: true,
  closing_balance: '-5', difference: '0', actor_id: 'admin-1', created_at: '2026-12-02T08:00:00Z',
};
const gap = {
  id: 'b1', key, kind: 'AMOUNT_MISMATCH', status: 'OPEN', movement_kind: 'COLLECTION', payment_id: 'p1', reference: 'r', out: false, our_amount: '10000', their_amount: '9900',
  summary: 's', occurred_at: 'x', created_at: 'x', decisions: ['ACCEPT', 'COST'], events: [{ kind: 'OPENED', actor_id: '', text: 's', at: 'x' }],
};
const answers: Record<string, object> = {
  ListAccounts: { accounts: [account] }, SaveAccount: account, LoadStatement: statement, FetchStatement: { ...statement, source: 'API' }, ListStatements: { statements: [statement] },
  ListBreaks: { breaks: [gap], total: 1 }, GetBreak: gap, AssignBreak: gap, AddBreakNote: gap, DecideBreak: { ...gap, status: 'PROPOSED', proposal: 'COST', proposed_by: 'admin-1' },
  GetProof: { rows: [{ day: '2026-12-01', corridor_id: '', payments: 5, reconciled: 4, clean: 3, broken: 1, waiting: 0 }] },
};
jest.mock('../src/services/network.clients', () => ({
  MAX_LIST_BYTES: 1000,
  MAX_STATEMENT_BYTES: 2_000_000,
  reconciliationClient: Object.fromEntries(Object.keys(answers).map((m) => [m, jest.fn((_req: any, cb: any) => cb(null, answers[m]))])),
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';

const admin = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
const merchant = generateAccessToken({ userId: 'm-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm' }] });
const client = () => jest.requireMock('../src/services/network.clients').reconciliationClient;
const api = '/api/v1/admin/reconciliation';
const as = (token: string, r: request.Test) => r.set('Authorization', `Bearer ${token}`);

describe('Reconciliation', () => {
  it('shows accounts, statements, breaks and the proof', async () => {
    expect((await as(admin, request(app).get(`${api}/accounts?environment=LIVE`))).body.data[0]).toMatchObject({ partner: 'MPESA', statementBalance: null, ledgerBalance: 9800, waiting: 2, problem: null });
    expect((await as(admin, request(app).get(`${api}/statements?environment=LIVE&partner=MPESA`))).body.data[0]).toMatchObject({ matched: 2, closingBalance: -5 });
    expect(client().ListStatements.mock.calls[0][0]).toEqual({ environment: 'LIVE', partner: 'MPESA', currency: '', limit: 50 });
    expect((await as(admin, request(app).get(`${api}/breaks?environment=LIVE&status=WAITING`))).body).toMatchObject({ total: 1, data: [{ ourAmount: 10000, theirAmount: 9900 }] });
    expect((await as(admin, request(app).get(`${api}/breaks/b1`))).body).toMatchObject({ decisions: ['ACCEPT', 'COST'], events: [{ actorId: null }] });
    expect((await as(admin, request(app).get(`${api}/proof?environment=LIVE&from=a&to=b`))).body.data[0]).toEqual({ day: '2026-12-01', corridorId: null, payments: 5, reconciled: 4, clean: 3, broken: 1, waiting: 0 });
    for (const path of ['accounts', 'statements', 'breaks?environment=PROD', 'proof?environment=LIVE']) expect((await as(admin, request(app).get(`${api}/${path}`))).status).toBe(400);
  });

  it('sends a file larger than a JSON body as it is', async () => {
    const file = Buffer.alloc(500_000, 'ä');
    const url = `${api}/statements?environment=LIVE&partner=MPESA&currency=KES&fileName=a.csv&openingBalance=1.00`;
    const out = await as(admin, request(app).post(url)).type('application/octet-stream').send(file);
    expect(out.status).toBe(200);
    const { content, ...sent } = client().LoadStatement.mock.calls[0][0];
    expect(file.equals(content)).toBe(true); // toEqual takes seconds for a buffer
    expect(sent).toEqual({ key, file_name: 'a.csv', from: '', to: '', opening_balance: '1.00', closing_balance: '', actor_id: 'admin-1' });
    expect((await as(admin, request(app).post(url)).send({ a: 1 })).status).toBe(400);
    expect((await as(admin, request(app).post(`${api}/statements`)).type('application/octet-stream').send(file)).status).toBe(400);
    expect((await as(admin, request(app).post(`${api}/statements/fetch`)).send(key)).body.source).toBe('API');
  });

  it('decides with who did it and why', async () => {
    const out = await as(admin, request(app).post(`${api}/breaks/b1/decision`)).send({ decision: 'COST', reason: 'a charge' });
    expect(out.body).toMatchObject({ status: 'PROPOSED', proposal: 'COST', proposedBy: 'admin-1' });
    expect(client().DecideBreak.mock.calls[0][0]).toEqual({ id: 'b1', decision: 'COST', reason: 'a charge', actor_id: 'admin-1' });
    for (const bad of [{ decision: 'COST' }, { decision: 'ARRIVED', reason: 'x' }]) expect((await as(admin, request(app).post(`${api}/breaks/b1/decision`)).send(bad)).status).toBe(400);
    client().DecideBreak.mockImplementationOnce((_r: any, cb: any) => cb({ code: 9, details: 'another person has to confirm it' }));
    const same = await as(admin, request(app).post(`${api}/breaks/b1/decision`)).send({ decision: 'COST', reason: 'a charge' });
    expect(same).toMatchObject({ status: 409, body: { message: 'another person has to confirm it' } });
    expect((await as(admin, request(app).put(`${api}/accounts`)).send({ ...key, lateAfterHours: 48, pull: false })).status).toBe(200);
    expect((await as(admin, request(app).put(`${api}/accounts`)).send({ ...key, lateAfterHours: 1.5, pull: false })).status).toBe(400);
  });

  it('is for super admins only', async () => {
    for (const path of ['accounts?environment=LIVE', 'breaks?environment=LIVE', 'breaks/b1']) expect((await as(merchant, request(app).get(`${api}/${path}`))).status).toBe(403);
    expect((await as(merchant, request(app).post(`${api}/statements`)).type('application/octet-stream').send('x')).status).toBe(403);
  });
});
