import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';
import { toCounts, toDecision } from '../src/risk/risk-decisions.controller';

describe('GET /api/v1/dashboard/risk/decisions', () => {
  const token = generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_MEMBER', merchantId: 'merchant-A' }] });
  const reply = (status: number, body: unknown) =>
    jest.fn().mockResolvedValue({ ok: status < 400, status, json: () => Promise.resolve(body) } as any);

  beforeEach(() => {
    process.env.RISK_SERVICE_URL = 'http://risk:8086/';
  });

  it('asks only for the merchant and environment in the session', async () => {
    global.fetch = reply(200, { decisions: [{ id: 'd1', actionTaken: 'BLOCK', amount: 500, triggeredRuleId: 'r1', mlScore: 0.9 }], total: 1, byAction: { BLOCK: 1 } });
    const res = await request(app)
      .get('/api/v1/dashboard/risk/decisions?merchantId=merchant-B&environment=LIVE&limit=10')
      .set('Authorization', `Bearer ${token}`)
      .set('X-Environment', 'TEST');
    expect(res.status).toBe(200);
    const url = new URL((global.fetch as jest.Mock).mock.calls[0][0]);
    expect(url.origin + url.pathname).toBe('http://risk:8086/api/v1/risk/decisions');
    expect(url.searchParams.get('merchantId')).toBe('merchant-A');
    expect(url.searchParams.get('environment')).toBe('TEST');
    expect(url.searchParams.get('limit')).toBe('10');
    expect(res.body.data[0]).not.toHaveProperty('triggeredRuleId');
    expect(res.body.data[0]).not.toHaveProperty('mlScore');
    expect(res.body.byAction).toEqual({ ALLOW: 0, FLAG: 0, REVIEW: 0, BLOCK: 1 });
  });

  it('refuses another merchant and hides upstream failures', async () => {
    global.fetch = reply(500, { error: 'db down' });
    const other = await request(app).get('/api/v1/dashboard/risk/decisions').set('Authorization', `Bearer ${token}`).set('X-Merchant-Id', 'merchant-B');
    expect(other.status).toBe(403);
    const failed = await request(app).get('/api/v1/dashboard/risk/decisions').set('Authorization', `Bearer ${token}`);
    expect(failed.status).toBe(502);
    expect(JSON.stringify(failed.body)).not.toContain('db down');
  });

  it('answers 503 when risk-service is not configured', async () => {
    delete process.env.RISK_SERVICE_URL;
    global.fetch = jest.fn();
    const res = await request(app).get('/api/v1/dashboard/risk/decisions').set('Authorization', `Bearer ${token}`);
    expect(res.status).toBe(503);
    expect(global.fetch).not.toHaveBeenCalled();
  });

  it('maps decisions and counts', () => {
    expect(toDecision({ id: 'd', paymentId: 'p', actionTaken: 'FLAG', amount: '12', currency: 'ETB', createdAt: 'c' }))
      .toEqual({ id: 'd', paymentId: 'p', action: 'FLAG', reason: '', amount: 12, currency: 'ETB', requires3ds: false, createdAt: 'c' });
    expect(toCounts(undefined)).toEqual({ ALLOW: 0, FLAG: 0, REVIEW: 0, BLOCK: 0 });
  });
});
