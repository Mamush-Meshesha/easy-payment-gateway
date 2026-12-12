jest.mock('../src/services/network.clients', () => ({
  routingClient: { ListSchemes: jest.fn(), SaveScheme: jest.fn(), ListSchemeChanges: jest.fn(), RecordConformance: jest.fn() },
  providerClient: { RunConformance: jest.fn() },
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';
import { providerClient, routingClient } from '../src/services/network.clients';

const client = routingClient as unknown as Record<string, jest.Mock>;
const row = {
  code: 'mpesa_ke', currency: 'KES', country: 'KE', type: 'MOBILE_MONEY', name: 'M-Pesa', capabilities: ['COLLECT', 'PAYOUT'], min_amount: '0',
  max_amount: '25000000', cut_off: '', enabled: true, rails: [{ rail: 'hub', capabilities: ['COLLECT'], enabled: true, certified_at: '' }],
  version: '1', updated_by: '', updated_at: '2026-12-12T00:00:00Z',
};
const body = {
  country: 'KE', type: 'MOBILE_MONEY', name: 'M-Pesa', capabilities: ['COLLECT', 'PAYOUT'], minAmount: 0, maxAmount: 25000000, cutOff: null, enabled: true,
  rails: [{ rail: 'hub', capabilities: ['COLLECT'], enabled: true, certifiedAt: '2026-01-01T00:00:00Z' }], version: 1, reason: 'new limit',
};

describe('Admin scheme catalog', () => {
  const admin = `Bearer ${generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] })}`;
  const merchant = `Bearer ${generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm-1' }] })}`;
  const url = '/api/v1/admin/schemes';
  const one = `${url}/mpesa_ke/KES`;

  it.each([['get', url], ['get', `${url}/history`], ['put', one], ['post', `${one}/certify`]] as const)('refuses a merchant: %s %s', async (method, path) => {
    expect((await request(app)[method](path).set('Authorization', merchant).send(body)).status).toBe(403);
    for (const fn of Object.values(client)) expect(fn).not.toHaveBeenCalled();
  });

  it('lists the schemes of a country', async () => {
    client.ListSchemes.mockImplementation((_r, cb) => cb(null, { schemes: [row] }));
    const res = await request(app).get(`${url}?country=KE`).set('Authorization', admin);
    expect(client.ListSchemes.mock.calls[0][0]).toEqual({ country: 'KE' });
    expect(res.body.data[0]).toMatchObject({ code: 'mpesa_ke', maxAmount: 25000000, cutOff: null, version: 1, rails: [{ rail: 'hub', certifiedAt: null }] });
  });

  it('saves as the signed-in admin and never sends a certificate', async () => {
    client.SaveScheme.mockImplementation((_r, cb) => cb(null, { ...row, version: '2' }));
    const res = await request(app).put(one).set('Authorization', admin).send({ ...body, actorId: 'someone-else' });
    expect(res.status).toBe(200);
    expect(res.body.version).toBe(2);
    const sent = client.SaveScheme.mock.calls[0][0];
    expect(sent).toMatchObject({ actor_id: 'admin-1', reason: 'new limit', scheme: { code: 'mpesa_ke', currency: 'KES', max_amount: '25000000', cut_off: '', version: '1' } });
    expect(sent.scheme.rails).toEqual([{ rail: 'hub', capabilities: ['COLLECT'], enabled: true }]);
  });

  it.each(['country', 'capabilities', 'maxAmount', 'cutOff', 'enabled', 'rails', 'version', 'reason'])('refuses a save without %s', async (field) => {
    const res = await request(app).put(one).set('Authorization', admin).send({ ...body, [field]: undefined });
    expect(res.status).toBe(400);
    expect(res.body.message).toContain(field);
    expect(client.SaveScheme).not.toHaveBeenCalled();
  });

  it('stores only what the conformance run proved', async () => {
    const kit = (providerClient as unknown as Record<string, jest.Mock>).RunConformance;
    kit.mockImplementation((_r, cb) => cb(null, { certified_capabilities: ['COLLECT'], checks: [
      { name: 'collect_success', capability: 'COLLECT', outcome: 'PASS', recorded: true, detail: '' },
      { name: 'payout_success', capability: 'PAYOUT', outcome: 'MISSING', recorded: false, detail: 'no case payout_success' },
    ] }));
    client.RecordConformance.mockImplementation((_r, cb) => cb(null, row));
    const res = await request(app).post(`${one}/certify`).set('Authorization', admin)
      .send({ rail: 'hub', reason: 'after recording', capabilities: ['PAYOUT'] });
    expect(res.status).toBe(200);
    expect(kit.mock.calls[0][0]).toEqual({ provider_id: 'hub', scheme: 'mpesa_ke', currency: 'KES' });
    expect(client.RecordConformance.mock.calls[0][0]).toEqual({
      code: 'mpesa_ke', currency: 'KES', rail: 'hub', capabilities: ['COLLECT'], actor_id: 'admin-1',
      reason: 'after recording (conformance: 1 passed, 0 failed, 1 missing, 1 recorded)',
    });
    expect(res.body).toMatchObject({ certified: false, checks: [{ outcome: 'PASS', recorded: true, detail: null }, { outcome: 'MISSING' }] });
  });

  it.each([{ reason: 'no rail given' }, { rail: 'hub' }, { rail: 'hub', reason: 'x' }])('refuses to certify with %j', async (b) => {
    expect((await request(app).post(`${one}/certify`).set('Authorization', admin).send(b)).status).toBe(400);
    expect((providerClient as unknown as Record<string, jest.Mock>).RunConformance).not.toHaveBeenCalled();
  });

  it('shows a created scheme without a previous state', async () => {
    client.ListSchemeChanges.mockImplementation((_r, cb) =>
      cb(null, { changes: [{ id: 'c1', before: null, after: row, actor_id: 'admin-1', reason: 'new', changed_at: 'now' }] }));
    const res = await request(app).get(`${url}/history`).set('Authorization', admin);
    expect(res.body.data[0]).toMatchObject({ before: null, after: { code: 'mpesa_ke' }, actorId: 'admin-1' });
  });
});
