import { ApiKeyService } from '../../src/services/apikey.service';
import { WebhookService } from '../../src/services/webhook.service';
import { ConflictError, NotFoundError } from '../../src/services/errors';
import { prisma } from '../../src/dal/prisma';

jest.mock('../../src/dal/prisma', () => ({
  prisma: {
    merchant: { findUnique: jest.fn() },
    apiKey: { create: jest.fn(), findMany: jest.fn(), updateMany: jest.fn() },
    webhookConfig: { create: jest.fn(), findFirst: jest.fn(), findMany: jest.fn(), deleteMany: jest.fn() },
    kycProfile: { findUnique: jest.fn().mockResolvedValue({ status: 'VERIFIED' }) },
  },
}));

beforeEach(() => jest.clearAllMocks());

describe('API keys are shown once and never stored', () => {
  it('stores only the hash of a new key', async () => {
    (prisma.merchant.findUnique as jest.Mock).mockResolvedValue({ id: 'm1', status: 'ACTIVE' });
    (prisma.apiKey.create as jest.Mock).mockResolvedValue({ id: 'k1', environment: 'TEST', keyType: 'SECRET', createdAt: new Date() });

    const { rawKey } = await ApiKeyService.generateKey('m1', { environment: 'TEST', keyType: 'SECRET' });

    const saved = (prisma.apiKey.create as jest.Mock).mock.calls[0][0].data;
    expect(saved).not.toHaveProperty('rawKey');
    expect(JSON.stringify(saved)).not.toContain(rawKey);
  });

  it('never lists the raw key', async () => {
    (prisma.apiKey.findMany as jest.Mock).mockResolvedValue([]);
    await ApiKeyService.listKeys('m1');
    expect((prisma.apiKey.findMany as jest.Mock).mock.calls[0][0].select).not.toHaveProperty('rawKey');
  });

  it("refuses to revoke a key that is not this merchant's active key", async () => {
    (prisma.apiKey.updateMany as jest.Mock).mockResolvedValue({ count: 0 });
    await expect(ApiKeyService.revokeKey('k1', 'm1')).rejects.toBeInstanceOf(NotFoundError);
    expect((prisma.apiKey.updateMany as jest.Mock).mock.calls[0][0].where).toEqual({ id: 'k1', merchantId: 'm1', status: 'ACTIVE' });
  });
});

describe('webhook endpoints', () => {
  it('records the environment and returns the signing secret once', async () => {
    (prisma.webhookConfig.findFirst as jest.Mock).mockResolvedValue(null);
    (prisma.webhookConfig.create as jest.Mock).mockImplementation(({ data }) => ({ id: 'w1', isActive: true, createdAt: new Date(), ...data }));

    const res = await WebhookService.createWebhookConfig('m1', { url: 'https://shop.example/hooks', environment: 'TEST' });

    expect((prisma.webhookConfig.create as jest.Mock).mock.calls[0][0].data.environment).toBe('TEST');
    expect(res.environment).toBe('TEST');
    expect(res.secret).toMatch(/^whsec_[a-f0-9]{64}$/);
  });

  it('refuses a plain-HTTP live endpoint', async () => {
    await expect(WebhookService.createWebhookConfig('m1', { url: 'http://shop.example/hooks', environment: 'LIVE' })).rejects.toThrow('https');
    expect(prisma.webhookConfig.create).not.toHaveBeenCalled();
  });

  it('allows one active endpoint per environment', async () => {
    (prisma.webhookConfig.findFirst as jest.Mock).mockResolvedValue({ id: 'w0' });
    await expect(WebhookService.createWebhookConfig('m1', { url: 'https://x.example', environment: 'LIVE' })).rejects.toBeInstanceOf(ConflictError);
    expect(prisma.webhookConfig.create).not.toHaveBeenCalled();
  });

  it("deletes only this merchant's endpoint", async () => {
    (prisma.webhookConfig.deleteMany as jest.Mock).mockResolvedValue({ count: 0 });
    await expect(WebhookService.deleteWebhook('m1', 'w9')).rejects.toBeInstanceOf(NotFoundError);
    expect((prisma.webhookConfig.deleteMany as jest.Mock).mock.calls[0][0].where).toEqual({ id: 'w9', merchantId: 'm1' });
  });
});
