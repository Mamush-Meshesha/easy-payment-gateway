import type { Request, Response } from 'express';
import { requireTenantRole, resolveTenant, TenantError } from '../src/context/tenant';

const A = 'merchant-a';
const B = 'merchant-b';

function req(roles: Array<{ role: string; merchantId?: string | null }>, headers: Record<string, string> = {}): Request {
  const lower = Object.fromEntries(Object.entries(headers).map(([k, v]) => [k.toLowerCase(), v]));
  return { user: { userId: 'u1', roles }, header: (n: string) => lower[n.toLowerCase()] } as unknown as Request;
}

function res() {
  const r: any = { locals: {}, statusCode: 200, body: undefined };
  r.status = (c: number) => ((r.statusCode = c), r);
  r.json = (b: unknown) => ((r.body = b), r);
  return r as Response & { statusCode: number; body: any };
}

const owner = (merchantId: string) => ({ role: 'MERCHANT_OWNER', merchantId });

describe('resolveTenant', () => {
  it('uses the first merchant role and LIVE when no headers are sent', () => {
    expect(resolveTenant(req([owner(A), owner(B)]))).toEqual({ merchantId: A, environment: 'LIVE', isSuperAdmin: false });
  });

  it('honours X-Merchant-Id for a merchant the user belongs to', () => {
    expect(resolveTenant(req([owner(A), owner(B)], { 'X-Merchant-Id': B })).merchantId).toBe(B);
  });

  it('refuses X-Merchant-Id for a merchant the user does not belong to', () => {
    expect(() => resolveTenant(req([owner(A)], { 'X-Merchant-Id': B }))).toThrow(TenantError);
  });

  it('lets a SUPER_ADMIN name any merchant', () => {
    expect(resolveTenant(req([{ role: 'SUPER_ADMIN' }], { 'X-Merchant-Id': B }))).toMatchObject({ merchantId: B, isSuperAdmin: true });
  });

  it('accepts TEST case-insensitively and rejects unknown environments', () => {
    expect(resolveTenant(req([owner(A)], { 'X-Environment': 'test' })).environment).toBe('TEST');
    expect(() => resolveTenant(req([owner(A)], { 'X-Environment': 'staging' }))).toThrow(/TEST or LIVE/);
  });

  it('refuses a user with no merchant and no admin role', () => {
    expect(() => resolveTenant(req([]))).toThrow(/merchant context required/);
  });
});

describe('requireTenantRole', () => {
  const guard = requireTenantRole(['MERCHANT_OWNER']);

  it('checks the role at the selected merchant, not at any merchant', () => {
    const r = res();
    const next = jest.fn();
    guard(req([owner(A), { role: 'MERCHANT_DEV', merchantId: B }], { 'X-Merchant-Id': B }), r, next);
    expect(next).not.toHaveBeenCalled();
    expect(r.statusCode).toBe(403);
  });

  it('passes and stores the tenant when the role matches the selected merchant', () => {
    const r = res();
    const next = jest.fn();
    guard(req([owner(A), owner(B)], { 'X-Merchant-Id': B, 'X-Environment': 'TEST' }), r, next);
    expect(next).toHaveBeenCalled();
    expect(r.locals.tenant).toEqual({ merchantId: B, environment: 'TEST', isSuperAdmin: false });
  });

  it('answers 400 for a bad environment', () => {
    const r = res();
    guard(req([owner(A)], { 'X-Environment': 'prod' }), r, jest.fn());
    expect(r.statusCode).toBe(400);
  });
});
