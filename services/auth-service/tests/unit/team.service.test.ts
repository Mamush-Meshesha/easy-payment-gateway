import { createHash } from 'crypto';
import {
  ConflictError,
  ForbiddenError,
  NotFoundError,
  TeamService,
  WrongPasswordError,
  manageableRoles,
} from '../../src/services/team.service';
import { prisma } from '../../src/dal/prisma';
import { comparePassword } from '../../src/utils/password.util';

jest.mock('../../src/dal/prisma', () => {
  const p: any = {
    userRole: { findFirst: jest.fn(), findMany: jest.fn(), deleteMany: jest.fn(), create: jest.fn() },
    invitation: { findFirst: jest.fn(), findMany: jest.fn(), create: jest.fn(), update: jest.fn(), updateMany: jest.fn() },
    user: { findFirst: jest.fn(), create: jest.fn() },
    role: { upsert: jest.fn() },
    auditLog: { create: jest.fn() },
  };
  p.$transaction = jest.fn((fn: any) => fn(p));
  return { prisma: p };
});
jest.mock('../../src/utils/password.util', () => ({ comparePassword: jest.fn(), hashPassword: jest.fn().mockResolvedValue('hashed') }));
jest.mock('../../src/services/merchant.client', () => ({ getMerchantSummary: jest.fn().mockResolvedValue({ name: 'Lalibela' }) }));

const M = 'merchant-1';
const owner = { userId: 'owner', roles: [{ role: 'MERCHANT_OWNER', merchantId: M }] };
const admin = { userId: 'admin', roles: [{ role: 'MERCHANT_ADMIN', merchantId: M }] };
const mock = (fn: unknown) => fn as jest.Mock;

beforeEach(() => {
  jest.clearAllMocks();
  mock(prisma.userRole.findFirst).mockResolvedValue(null);
  mock(prisma.invitation.findFirst).mockResolvedValue(null);
  mock(prisma.invitation.create).mockImplementation(({ data }) => ({ id: 'inv-1', createdAt: new Date(), ...data }));
  mock(prisma.role.upsert).mockResolvedValue({ id: 'role-1' });
});

describe('who can manage whom', () => {
  it('lets an owner grant any non-owner role and an admin only developer or viewer', () => {
    expect(manageableRoles(owner, M)).toEqual(['MERCHANT_ADMIN', 'MERCHANT_DEV', 'MERCHANT_MEMBER']);
    expect(manageableRoles(admin, M)).toEqual(['MERCHANT_DEV', 'MERCHANT_MEMBER']);
    expect(manageableRoles(owner, 'other-merchant')).toEqual([]);
  });
});

describe('invite', () => {
  it('returns the token once and stores only its hash', async () => {
    const { token, invitation } = await TeamService.invite(owner, M, ' New@Example.com ', 'MERCHANT_DEV');
    const stored = mock(prisma.invitation.create).mock.calls[0][0].data;
    expect(stored.tokenHash).toBe(createHash('sha256').update(token).digest('hex'));
    expect(stored.tokenHash).not.toBe(token);
    expect(invitation.email).toBe('new@example.com');
    expect(stored.expiresAt.getTime()).toBeGreaterThan(Date.now());
  });

  it('refuses an admin inviting another admin', async () => {
    await expect(TeamService.invite(admin, M, 'a@example.com', 'MERCHANT_ADMIN')).rejects.toBeInstanceOf(ForbiddenError);
    expect(prisma.invitation.create).not.toHaveBeenCalled();
  });

  it('refuses someone already on the team', async () => {
    mock(prisma.userRole.findFirst).mockResolvedValue({ id: 'ur' });
    await expect(TeamService.invite(owner, M, 'a@example.com', 'MERCHANT_DEV')).rejects.toBeInstanceOf(ConflictError);
  });
});

describe('change and remove', () => {
  it('never touches the owner', async () => {
    mock(prisma.userRole.findMany).mockResolvedValue([{ id: 'ur', role: { name: 'MERCHANT_OWNER' } }]);
    await expect(TeamService.remove(owner, M, 'someone')).rejects.toBeInstanceOf(ForbiddenError);
    expect(prisma.userRole.deleteMany).not.toHaveBeenCalled();
  });

  it('refuses changing your own access', async () => {
    await expect(TeamService.changeRole(admin, M, 'admin', 'MERCHANT_DEV')).rejects.toBeInstanceOf(ForbiddenError);
  });

  it('refuses an admin demoting another admin', async () => {
    mock(prisma.userRole.findMany).mockResolvedValue([{ id: 'ur', role: { name: 'MERCHANT_ADMIN' } }]);
    await expect(TeamService.changeRole(admin, M, 'other', 'MERCHANT_MEMBER')).rejects.toBeInstanceOf(ForbiddenError);
  });

  it('replaces the role in one transaction', async () => {
    mock(prisma.userRole.findMany).mockResolvedValue([{ id: 'ur', role: { name: 'MERCHANT_DEV' } }]);
    await TeamService.changeRole(owner, M, 'dev', 'MERCHANT_ADMIN');
    expect(prisma.userRole.deleteMany).toHaveBeenCalledWith({ where: { id: { in: ['ur'] } } });
    expect(prisma.userRole.create).toHaveBeenCalledWith({ data: { userId: 'dev', merchantId: M, roleId: 'role-1' } });
  });
});

describe('accept', () => {
  const invitation = { id: 'inv-1', merchantId: M, email: 'dev@example.com', role: 'MERCHANT_DEV' };

  it('needs the existing account password', async () => {
    mock(prisma.invitation.findFirst).mockResolvedValue(invitation);
    mock(prisma.user.findFirst).mockResolvedValue({ id: 'u', status: 'ACTIVE', credentials: { passwordHash: 'h' } });
    mock(comparePassword).mockResolvedValue(false);
    await expect(TeamService.accept('tok', 'wrong-password')).rejects.toBeInstanceOf(WrongPasswordError);
    expect(prisma.invitation.updateMany).not.toHaveBeenCalled();
  });

  it('works once: a link claimed by someone else is refused', async () => {
    mock(prisma.invitation.findFirst).mockResolvedValue(invitation);
    mock(prisma.user.findFirst).mockResolvedValue(null);
    mock(prisma.invitation.updateMany).mockResolvedValue({ count: 0 });
    await expect(TeamService.accept('tok', 'a-good-password')).rejects.toBeInstanceOf(NotFoundError);
    expect(prisma.user.create).not.toHaveBeenCalled();
  });

  it('creates the account and joins the team', async () => {
    mock(prisma.invitation.findFirst).mockResolvedValue(invitation);
    mock(prisma.user.findFirst).mockResolvedValue(null);
    mock(prisma.invitation.updateMany).mockResolvedValue({ count: 1 });
    mock(prisma.user.create).mockResolvedValue({ id: 'new-user' });
    mock(prisma.userRole.findFirst).mockResolvedValue(null);
    await expect(TeamService.accept('tok', 'a-good-password')).resolves.toEqual({ email: 'dev@example.com' });
    expect(prisma.userRole.create).toHaveBeenCalledWith({ data: { userId: 'new-user', roleId: 'role-1', merchantId: M } });
  });
});

describe('the platform team', () => {
  const root = { userId: 'root', roles: [{ role: 'SUPER_ADMIN' }] } as any;

  it('is managed by super admins only, who hand out nothing else there', async () => {
    expect(manageableRoles(root, 'platform')).toEqual(['SUPER_ADMIN']);
    expect(manageableRoles(root, M)).not.toContain('SUPER_ADMIN');
    for (const someone of [owner, admin]) {
      await expect(TeamService.list(someone, 'platform')).rejects.toBeInstanceOf(ForbiddenError);
      await expect(TeamService.invite(someone, 'platform', 'a@example.com', 'SUPER_ADMIN')).rejects.toBeInstanceOf(ForbiddenError);
    }
    await expect(TeamService.invite(root, M, 'a@example.com', 'SUPER_ADMIN')).rejects.toBeInstanceOf(ForbiddenError);
    await expect(TeamService.invite(root, 'platform', 'a@example.com', 'MERCHANT_DEV')).rejects.toBeInstanceOf(ForbiddenError);
  });

  it('takes only an email without an account, and gives a role without a merchant', async () => {
    mock(prisma.user.findFirst).mockResolvedValueOnce({ id: 'u1' });
    await expect(TeamService.invite(root, 'platform', 'used@example.com', 'SUPER_ADMIN')).rejects.toBeInstanceOf(ConflictError);

    const invitation = { id: 'inv-1', merchantId: 'platform', email: 'new@example.com', role: 'SUPER_ADMIN' };
    mock(prisma.invitation.findFirst).mockResolvedValue(invitation);
    mock(prisma.user.findFirst).mockResolvedValueOnce({ id: 'u1', status: 'ACTIVE', credentials: { passwordHash: 'x' } });
    await expect(TeamService.accept('t', 'long-enough')).rejects.toBeInstanceOf(ForbiddenError);

    mock(prisma.user.findFirst).mockResolvedValueOnce(null);
    mock(prisma.user.create).mockResolvedValue({ id: 'u2' });
    mock(prisma.invitation.updateMany).mockResolvedValue({ count: 1 });
    await TeamService.accept('t', 'long-enough');
    expect(prisma.userRole.create).toHaveBeenCalledWith({ data: { userId: 'u2', roleId: 'role-1', merchantId: null } });
  });

  it('keeps its members from removing themselves, so one always stays', async () => {
    await expect(TeamService.remove(root, 'platform', 'root')).rejects.toBeInstanceOf(ForbiddenError);
  });
});
