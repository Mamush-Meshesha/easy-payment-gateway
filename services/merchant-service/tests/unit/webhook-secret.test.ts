import {
  encryptWebhookSecret,
  decryptWebhookSecret,
  isEncryptedWebhookSecret,
  loadWebhookEncryptionKey,
  migratePlaintextWebhookSecrets,
  WebhookSecretCryptoError,
} from '../../src/utils/webhook-secret-crypto';
import { WebhookService } from '../../src/services/webhook.service';
import { resolveWebhookSigningSecrets } from '../../src/grpc/merchant.server';
import { prisma } from '../../src/dal/prisma';

jest.mock('../../src/dal/prisma', () => ({
  prisma: {
    webhookConfig: {
      create: jest.fn(),
      findFirst: jest.fn(),
      findMany: jest.fn(),
      update: jest.fn(),
      deleteMany: jest.fn(),
    },
    kycProfile: { findUnique: jest.fn().mockResolvedValue({ status: 'VERIFIED' }) },
  },
}));

describe('S1 & S2: Webhook signing secret encryption and fail-closed resolution', () => {
  const originalKey = process.env.WEBHOOK_SECRET_ENCRYPTION_KEY;

  afterEach(() => {
    process.env.WEBHOOK_SECRET_ENCRYPTION_KEY = originalKey;
    jest.clearAllMocks();
  });

  it('encrypts with AES-256-GCM using a unique IV and round-trips to the original secret', () => {
    const raw = 'whsec_0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef';
    const c1 = encryptWebhookSecret(raw);
    const c2 = encryptWebhookSecret(raw);

    expect(isEncryptedWebhookSecret(c1)).toBe(true);
    expect(c1).not.toContain(raw);
    expect(c1).not.toEqual(c2); // unique random IV each time
    expect(decryptWebhookSecret(c1)).toBe(raw);
    expect(decryptWebhookSecret(c2)).toBe(raw);
  });

  it('rejects tampered ciphertext, plaintext values, and missing/invalid keys', () => {
    const raw = 'whsec_deadbeef';
    const enc = encryptWebhookSecret(raw);
    const parts = enc.split(':');
    // Flip a byte in the ciphertext
    const tampered = `${parts[0]}:${parts[1]}:${parts[2]}:${parts[3]}:AAAA`;
    expect(() => decryptWebhookSecret(tampered)).toThrow(WebhookSecretCryptoError);
    expect(() => decryptWebhookSecret(raw)).toThrow(WebhookSecretCryptoError);
    expect(() => decryptWebhookSecret('')).toThrow(WebhookSecretCryptoError);

    delete process.env.WEBHOOK_SECRET_ENCRYPTION_KEY;
    expect(() => loadWebhookEncryptionKey()).toThrow(WebhookSecretCryptoError);

    process.env.WEBHOOK_SECRET_ENCRYPTION_KEY = 'too-short';
    expect(() => loadWebhookEncryptionKey()).toThrow(WebhookSecretCryptoError);
  });

  it('stores encrypted ciphertext (never plaintext) when creating a webhook config', async () => {
    (prisma.webhookConfig.findFirst as jest.Mock).mockResolvedValue(null);
    (prisma.webhookConfig.create as jest.Mock).mockImplementation(({ data }) => ({
      id: 'wh_1',
      isActive: true,
      createdAt: new Date(),
      ...data,
    }));

    const res = await WebhookService.createWebhookConfig('m1', {
      url: 'https://merchant.example/webhooks',
      environment: 'LIVE',
    });

    const saved = (prisma.webhookConfig.create as jest.Mock).mock.calls[0][0].data;
    expect(res.secret).toMatch(/^whsec_[a-f0-9]{64}$/);
    expect(isEncryptedWebhookSecret(saved.secretHash)).toBe(true);
    expect(saved.secretHash).not.toContain(res.secret);
    expect(decryptWebhookSecret(saved.secretHash)).toBe(res.secret);
  });

  it('migrates legacy plaintext webhook secrets idempotently and skips already encrypted rows', async () => {
    const alreadyEncrypted = encryptWebhookSecret('whsec_existing');
    const mockDb = {
      webhookConfig: {
        findMany: jest.fn().mockResolvedValue([
          { id: 'w1', secretHash: 'whsec_legacy_primary', secondarySecret: 'whsec_legacy_secondary' },
          { id: 'w2', secretHash: alreadyEncrypted, secondarySecret: null },
        ]),
        update: jest.fn().mockResolvedValue({}),
      },
    };

    const stats = await migratePlaintextWebhookSecrets(mockDb);
    expect(stats).toEqual({ migrated: 1, skipped: 1 });
    expect(mockDb.webhookConfig.update).toHaveBeenCalledTimes(1);

    const updateArgs = mockDb.webhookConfig.update.mock.calls[0][0];
    expect(updateArgs.where).toEqual({ id: 'w1' });
    expect(isEncryptedWebhookSecret(updateArgs.data.secretHash)).toBe(true);
    expect(decryptWebhookSecret(updateArgs.data.secretHash)).toBe('whsec_legacy_primary');
    expect(isEncryptedWebhookSecret(updateArgs.data.secondarySecret)).toBe(true);
    expect(decryptWebhookSecret(updateArgs.data.secondarySecret)).toBe('whsec_legacy_secondary');
  });

  it('S2: fails closed when secretHash is missing or corrupt (never returns a dummy secret)', () => {
    const missing = resolveWebhookSigningSecrets({ id: 'w1', secretHash: '' }, 'm1', 'LIVE');
    expect(missing.ok).toBe(false);

    const plaintext = resolveWebhookSigningSecrets(
      { id: 'w2', secretHash: 'whsec_plaintext_not_migrated' },
      'm1',
      'LIVE'
    );
    expect(plaintext.ok).toBe(false);

    const encPrimary = encryptWebhookSecret('whsec_primary_ok');
    const encSecondary = encryptWebhookSecret('whsec_secondary_ok');
    const ok = resolveWebhookSigningSecrets(
      { id: 'w3', secretHash: encPrimary, secondarySecret: encSecondary },
      'm1',
      'LIVE'
    );
    expect(ok).toEqual({
      ok: true,
      primarySecret: 'whsec_primary_ok',
      secondarySecret: 'whsec_secondary_ok',
    });
  });
});

