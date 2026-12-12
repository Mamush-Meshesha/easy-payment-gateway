import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';

describe('Admin risk rules proxy', () => {
  const admin = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
  const merchant = generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm-1' }] });
  const reply = (status: number, body: unknown) =>
    jest.fn().mockResolvedValue({ status, json: () => Promise.resolve(body) } as any);

  beforeEach(() => {
    process.env.RISK_SERVICE_URL = 'http://risk:8086/';
  });

  it('lists rules as the signed-in admin', async () => {
    global.fetch = reply(200, { rules: [{ id: 'r-1' }] });
    const res = await request(app).get('/api/v1/admin/risk/rules').set('Authorization', `Bearer ${admin}`);
    expect(res.status).toBe(200);
    expect(res.body).toEqual({ rules: [{ id: 'r-1' }] });
    const [url, init] = (global.fetch as jest.Mock).mock.calls[0];
    expect(url).toBe('http://risk:8086/api/v1/risk/rules');
    expect(init.headers['X-Actor-Id']).toBe('admin-1');
  });

  it('creates a rule with only its own fields, and passes a refusal through', async () => {
    global.fetch = reply(400, { error: 'invalid_rule', message: 'unknown field "country"' });
    const rule = { name: 'Big', priority: 10, action: 'BLOCK', condition: { field: 'country', operator: '==', value: 'ET' } };
    const res = await request(app).post('/api/v1/admin/risk/rules').set('Authorization', `Bearer ${admin}`)
      .send({ ...rule, createdBy: 'someone-else', isActive: false });
    expect(res.status).toBe(400);
    expect(res.body).toEqual({ error: 'invalid_rule', message: 'unknown field "country"' });
    const [, init] = (global.fetch as jest.Mock).mock.calls[0];
    expect(init.method).toBe('POST');
    expect(init.headers['X-Actor-Id']).toBe('admin-1');
    expect(JSON.parse(init.body)).toEqual(rule);
  });

  it('toggles a rule only with a boolean', async () => {
    global.fetch = reply(200, { id: 'r-1', isActive: false });
    const bad = await request(app).patch('/api/v1/admin/risk/rules/r-1/active').set('Authorization', `Bearer ${admin}`).send({ active: 'no' });
    expect(bad.status).toBe(400);
    expect(global.fetch).not.toHaveBeenCalled();
    const ok = await request(app).patch('/api/v1/admin/risk/rules/r-1/active').set('Authorization', `Bearer ${admin}`).send({ active: false });
    expect(ok.status).toBe(200);
    const [url, init] = (global.fetch as jest.Mock).mock.calls[0];
    expect(url).toBe('http://risk:8086/api/v1/risk/rules/r-1/active');
    expect(JSON.parse(init.body)).toEqual({ active: false });
  });

  it('hides upstream failures, refuses non-admins and an unconfigured service', async () => {
    global.fetch = reply(500, { error: 'db down' });
    const failed = await request(app).get('/api/v1/admin/risk/rules').set('Authorization', `Bearer ${admin}`);
    expect(failed.status).toBe(502);
    expect(JSON.stringify(failed.body)).not.toContain('db down');

    global.fetch = jest.fn();
    const notAdmin = await request(app).get('/api/v1/admin/risk/rules').set('Authorization', `Bearer ${merchant}`);
    expect(notAdmin.status).toBe(403);
    delete process.env.RISK_SERVICE_URL;
    const off = await request(app).get('/api/v1/admin/risk/rules').set('Authorization', `Bearer ${admin}`);
    expect(off.status).toBe(503);
    expect(global.fetch).not.toHaveBeenCalled();
  });
});
