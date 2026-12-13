import { AuthService } from '../../src/services/auth.service';
import { prisma } from '../../src/dal/prisma';
import { comparePassword } from '../../src/utils/password.util';
import { getMerchantSummary } from '../../src/services/merchant.client';

jest.mock('../../src/dal/prisma', () => ({
  prisma: { user: { findUnique: jest.fn(), update: jest.fn() } },
}));
jest.mock('../../src/utils/password.util', () => ({ comparePassword: jest.fn() }));
jest.mock('../../src/utils/redis.util', () => ({ generateRefreshToken: jest.fn().mockResolvedValue('refresh-1') }));
jest.mock('../../src/services/merchant.client', () => ({ getMerchantSummary: jest.fn(), provisionMerchantViaGrpc: jest.fn() }));
jest.mock('@payment-gateway/shared-auth', () => ({ generateAccessToken: jest.fn().mockReturnValue('access-1') }));

const userWithRoles = {
  id: 'u1',
  email: 'owner@example.com',
  status: 'ACTIVE',
  credentials: { passwordHash: 'hash' },
  roles: [
    { merchantId: 'm-a', role: { name: 'MERCHANT_OWNER' } },
    { merchantId: 'm-b', role: { name: 'MERCHANT_OWNER' } },
    { merchantId: null, role: { name: 'SUPER_ADMIN' } },
  ],
};

describe('login memberships', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    (prisma.user.findUnique as jest.Mock).mockResolvedValue(userWithRoles);
    (comparePassword as jest.Mock).mockResolvedValue(true);
  });

  it('lists each merchant role with the merchant name', async () => {
    (getMerchantSummary as jest.Mock).mockImplementation(async (id: string) => ({ name: `Shop ${id}`, status: 'ACTIVE' }));
    const { user } = await AuthService.login({ email: 'owner@example.com', password: 'pw' });
    expect(user.memberships).toEqual([
      { merchantId: 'm-a', role: 'MERCHANT_OWNER', merchantName: 'Shop m-a', merchantStatus: 'ACTIVE' },
      { merchantId: 'm-b', role: 'MERCHANT_OWNER', merchantName: 'Shop m-b', merchantStatus: 'ACTIVE' },
    ]);
  });

  it('still logs in when merchant-service is unavailable', async () => {
    (getMerchantSummary as jest.Mock).mockResolvedValue(null);
    const result = await AuthService.login({ email: 'owner@example.com', password: 'pw' });
    expect(result.accessToken).toBe('access-1');
    expect(result.user.memberships[0]).toEqual({ merchantId: 'm-a', role: 'MERCHANT_OWNER', merchantName: null, merchantStatus: null });
  });
});
