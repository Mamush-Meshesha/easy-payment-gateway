const list = {
  code: 'UN', name: 'UN list', kind: 'SANCTIONS', format: 'UN_XML', url: 'https://x.example', countries: [], max_age_hours: 72, threshold: 85, enabled: true,
  version: '3', entries: 1008, checked_at: '2026-12-12T00:00:00Z', last_error: '', stale: false,
};
const kase = {
  id: 'c1', environment: 'LIVE', kind: 'SANCTIONS', subject: 'PAYMENT', payment_id: 'p1', merchant_id: 'm1', amount: '50000', currency: 'ETB', held: true, status: 'OPEN',
  proposed: '', proposed_by: '', assignee_id: '', needs_second: true, created_at: '2026-12-12T00:00:00Z', closed_at: '', summary: 's',
  person: { name: 'A B', birth_date: '', address: '', id_number: '', phone: '2519' }, matches: [{ list_code: 'UN', ref: 'r', name: 'A B', programme: '', score: 96, birth_years: [1970] }],
  rules: [], events: [{ kind: 'OPENED', actor_id: '', text: '', at: '2026-12-12T00:00:00Z' }],
};
const answers: Record<string, object> = {
  ListLists: { lists: [list] }, SaveList: list, RefreshList: list, SearchName: { matches: kase.matches }, ListCases: { cases: [kase], total: 1 }, GetCase: kase, AssignCase: kase,
  AddCaseNote: kase, DecideCase: { ...kase, status: 'PROPOSED', proposed: 'RELEASE', proposed_by: 'admin-1' },
  GetPolicy: { rules: [{ kind: 'VELOCITY', name: 'Fast', count: 5, window_minutes: 60, within_percent: 0, round_to: '0', score: 50, enabled: true }], countries: [], tiers: [], formats: [], alert_score: 50, hold_score: 100, report_fields: { name: 'TRAVEL' } },
  SaveRule: {}, SaveCountryRule: { country: 'ET', currency: 'ETB', travel_from: '100000' }, SaveTierLimit: { country: 'KE', tier: 1, per_payment: '10' }, SaveReportFormat: { columns: [] },
  ExportReport: { file_name: 'f.csv', content: 'a', rows: 1, problems: [] },
};
jest.mock('../src/services/network.clients', () => ({
  MAX_LIST_BYTES: 2_000_000,
  complianceClient: Object.fromEntries(Object.keys(answers).map((m) => [m, jest.fn((_req: any, cb: any) => cb(null, answers[m]))])),
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';

const admin = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
const merchant = generateAccessToken({ userId: 'm-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm' }] });
const client = () => jest.requireMock('../src/services/network.clients').complianceClient;
const api = '/api/v1/admin/compliance';
const as = (token: string, r: request.Test) => r.set('Authorization', `Bearer ${token}`);

describe('Compliance', () => {
  it('shows lists and cases', async () => {
    expect((await as(admin, request(app).get(`${api}/lists`))).body.data[0]).toMatchObject({ code: 'UN', entries: 1008, version: 3, lastError: null, stale: false });
    const cases = await as(admin, request(app).get(`${api}/cases?environment=LIVE&status=WAITING`));
    expect(cases.body).toMatchObject({ total: 1, data: [{ id: 'c1', amount: 50000, held: true }] });
    expect(cases.body.data[0].person).toBeUndefined();
    const one = await as(admin, request(app).get(`${api}/cases/c1`));
    expect(one.body).toMatchObject({ needsSecond: true, person: { name: 'A B', birthDate: null }, matches: [{ list: 'UN', score: 96 }], events: [{ kind: 'OPENED', actorId: null }] });
    expect(client().GetCase.mock.calls[0][0]).toEqual({ id: 'c1', actor_id: 'admin-1' });
    expect((await as(admin, request(app).get(`${api}/cases`))).status).toBe(400);
  });

  it('decides with who did it and why', async () => {
    const out = await as(admin, request(app).post(`${api}/cases/c1/decision`)).send({ decision: 'RELEASE', reason: 'another birth date' });
    expect(out.body).toMatchObject({ status: 'PROPOSED', proposed: 'RELEASE', proposedBy: 'admin-1' });
    expect(client().DecideCase.mock.calls[0][0]).toEqual({ id: 'c1', decision: 'RELEASE', reason: 'another birth date', actor_id: 'admin-1' });
    for (const bad of [{ decision: 'RELEASE' }, { decision: 'OK', reason: 'x' }]) {
      expect((await as(admin, request(app).post(`${api}/cases/c1/decision`)).send(bad)).status).toBe(400);
    }
  });

  it('reads a list from its publisher or from a file larger than a JSON body may be', async () => {
    expect((await as(admin, request(app).post(`${api}/lists/UN/refresh`))).status).toBe(200);
    const file = 'name\n'.repeat(100_000);
    expect((await as(admin, request(app).post(`${api}/lists/UN/refresh?acceptSmaller=true`)).type('text/plain').send(file)).status).toBe(200);
    const calls = client().RefreshList.mock.calls.map((c: any[]) => c[0]);
    expect(calls[0]).toEqual({ code: 'UN', content: '', accept_smaller: false, actor_id: 'admin-1' });
    expect(calls[1]).toMatchObject({ accept_smaller: true, content: file });
  });

  it('keeps the policy', async () => {
    expect((await as(admin, request(app).get(`${api}/policy`))).body).toMatchObject({ rules: [{ kind: 'VELOCITY', windowMinutes: 60 }], holdScore: 100, reportFields: { name: 'TRAVEL' } });
    const country = { currency: 'ETB', travelFrom: 100000, largeFrom: 0, secondFrom: 0, retentionDays: 1825 };
    expect((await as(admin, request(app).put(`${api}/countries/ET`)).send(country)).body).toMatchObject({ country: 'ET', travelFrom: 100000 });
    expect((await as(admin, request(app).put(`${api}/countries/ET`)).send({ ...country, travelFrom: 1.5 })).status).toBe(400);
    expect((await as(admin, request(app).put(`${api}/limits`)).send({ country: 'KE', tier: 1, currency: 'KES', perPayment: 10, perMonth: 20 })).status).toBe(200);
    expect((await as(admin, request(app).put(`${api}/formats`)).send({ country: 'KE', kind: 'TRAVEL', delimiter: ',', dateFormat: 'ISO', columns: [{ header: 'x' }] })).status).toBe(400);
    const report = await as(admin, request(app).post(`${api}/reports`)).send({ environment: 'LIVE', country: 'KE', kind: 'TRAVEL', from: '2026-12-01T00:00:00Z', to: '2026-12-31T00:00:00Z' });
    expect(report.body).toEqual({ fileName: 'f.csv', content: 'a', rows: 1, problems: [] });
    expect((await as(admin, request(app).post(`${api}/search`)).send({ name: ' ' })).status).toBe(400);
  });

  it('is for super admins only', async () => {
    for (const path of ['lists', 'policy', 'cases?environment=LIVE', 'cases/c1']) expect((await as(merchant, request(app).get(`${api}/${path}`))).status).toBe(403);
    expect((await as(merchant, request(app).post(`${api}/lists/UN/refresh`)).type('text/plain').send('x')).status).toBe(403);
  });
});
