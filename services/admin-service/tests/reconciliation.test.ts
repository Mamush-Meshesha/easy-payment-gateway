import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';

describe('Admin reconciliation proxy', () => {
  const admin = generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] });
  const merchant = generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm-1' }] });
  const reply = (status: number, body: unknown) =>
    jest.fn().mockResolvedValue({ status, json: () => Promise.resolve(body) } as any);

  beforeEach(() => {
    process.env.RECONCILIATION_SERVICE_URL = 'http://recon:3011/';
  });

  it('lists jobs, passing only the paging query', async () => {
    global.fetch = reply(200, { data: [{ id: 'j-1' }] });
    const res = await request(app).get('/api/v1/admin/reconciliation/jobs?limit=20&evil=1').set('Authorization', `Bearer ${admin}`);
    expect(res.status).toBe(200);
    expect(res.body).toEqual({ data: [{ id: 'j-1' }] });
    const [url, init] = (global.fetch as jest.Mock).mock.calls[0];
    expect(url).toBe('http://recon:3011/api/v1/reconciliation/jobs?limit=20');
    expect(init.headers['X-Actor-Id']).toBe('admin-1');
  });

  it('resolves as the signed-in admin, whatever the body claims', async () => {
    global.fetch = reply(200, { message: 'exception resolved' });
    const res = await request(app).post('/api/v1/admin/reconciliation/exceptions/e-1/resolve')
      .set('Authorization', `Bearer ${admin}`).send({ reason: 'Matched by hand', reference: 'TKT-1', resolved_by: 'someone-else' });
    expect(res.status).toBe(200);
    const [url, init] = (global.fetch as jest.Mock).mock.calls[0];
    expect(url).toBe('http://recon:3011/api/v1/reconciliation/exceptions/e-1/resolve');
    expect(init.headers['X-Actor-Id']).toBe('admin-1');
    expect(JSON.parse(init.body)).toEqual({ reason: 'Matched by hand', reference: 'TKT-1' });
  });

  it('passes a rejection through and hides upstream failures', async () => {
    global.fetch = reply(409, { error: 'reconciliation exception is already resolved' });
    const conflict = await request(app).post('/api/v1/admin/reconciliation/exceptions/e-1/resolve')
      .set('Authorization', `Bearer ${admin}`).send({ reason: 'again' });
    expect(conflict.status).toBe(409);
    expect(conflict.body.message).toBe('reconciliation exception is already resolved');

    global.fetch = jest.fn().mockRejectedValue(new Error('ECONNREFUSED'));
    const down = await request(app).get('/api/v1/admin/reconciliation/jobs').set('Authorization', `Bearer ${admin}`);
    expect(down.status).toBe(502);
  });

  it('refuses non-multipart uploads, non-admins and an unconfigured service', async () => {
    global.fetch = jest.fn();
    const json = await request(app).post('/api/v1/admin/reconciliation/statements').set('Authorization', `Bearer ${admin}`).send({ file: 'x' });
    expect(json.status).toBe(400);
    const notAdmin = await request(app).get('/api/v1/admin/reconciliation/jobs').set('Authorization', `Bearer ${merchant}`);
    expect(notAdmin.status).toBe(403);
    delete process.env.RECONCILIATION_SERVICE_URL;
    const off = await request(app).get('/api/v1/admin/reconciliation/jobs').set('Authorization', `Bearer ${admin}`);
    expect(off.status).toBe(503);
    expect(global.fetch).not.toHaveBeenCalled();
  });

  it('streams a statement upload through', async () => {
    global.fetch = reply(201, { job_id: 'j-2' });
    const res = await request(app).post('/api/v1/admin/reconciliation/statements').set('Authorization', `Bearer ${admin}`)
      .field('provider_id', 'p-1').attach('file', Buffer.from('provider_transaction_id,amount\nT1,100\n'), 'stmt.csv');
    expect(res.status).toBe(201);
    const [url, init] = (global.fetch as jest.Mock).mock.calls[0];
    expect(url).toBe('http://recon:3011/api/v1/reconciliation/statements/upload');
    expect(init.headers['Content-Type']).toMatch(/^multipart\/form-data; boundary=/);
    expect(init.duplex).toBe('half');
  });
});
