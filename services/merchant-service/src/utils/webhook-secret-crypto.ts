import crypto from 'crypto';

const ALGORITHM = 'aes-256-gcm';
const IV_BYTES = 12;
const AUTH_TAG_BYTES = 16;
const ENVELOPE_PREFIX = 'enc:v1:';

export class WebhookSecretCryptoError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'WebhookSecretCryptoError';
  }
}

/**
 * Loads the 32-byte AES-256-GCM key from WEBHOOK_SECRET_ENCRYPTION_KEY.
 * Accepts:
 * - 64 hex characters (32 bytes)
 * - base64 string decoding to 32 bytes
 * - exact 32-byte UTF-8 string
 *
 * Fails closed whenever the key is missing or has an invalid length.
 */
export function loadWebhookEncryptionKey(): Buffer {
  const raw = process.env.WEBHOOK_SECRET_ENCRYPTION_KEY?.trim();
  if (!raw) {
    throw new WebhookSecretCryptoError(
      'WEBHOOK_SECRET_ENCRYPTION_KEY environment variable is required to protect merchant webhook secrets'
    );
  }

  if (/^[0-9a-fA-F]{64}$/.test(raw)) {
    return Buffer.from(raw, 'hex');
  }

  // Try base64 if it cleanly decodes to 32 bytes
  if (/^[A-Za-z0-9+/=]{43,44}$/.test(raw)) {
    const decoded = Buffer.from(raw, 'base64');
    if (decoded.length === 32) {
      return decoded;
    }
  }

  const utf8 = Buffer.from(raw, 'utf8');
  if (utf8.length === 32) {
    return utf8;
  }

  throw new WebhookSecretCryptoError(
    'WEBHOOK_SECRET_ENCRYPTION_KEY must decode to exactly 32 bytes (64 hex chars, 32-byte base64, or 32-byte string)'
  );
}

export function isEncryptedWebhookSecret(value: string | null | undefined): boolean {
  return typeof value === 'string' && value.startsWith(ENVELOPE_PREFIX);
}

/**
 * Encrypts a merchant webhook signing secret with AES-256-GCM.
 * Format: enc:v1:<base64(iv)>:<base64(authTag)>:<base64(ciphertext)>
 */
export function encryptWebhookSecret(plaintext: string): string {
  if (!plaintext || !plaintext.trim()) {
    throw new WebhookSecretCryptoError('Cannot encrypt an empty webhook signing secret');
  }

  const key = loadWebhookEncryptionKey();
  const iv = crypto.randomBytes(IV_BYTES);
  const cipher = crypto.createCipheriv(ALGORITHM, key, iv, { authTagLength: AUTH_TAG_BYTES });
  const encrypted = Buffer.concat([cipher.update(plaintext, 'utf8'), cipher.final()]);
  const authTag = cipher.getAuthTag();

  return `${ENVELOPE_PREFIX}${iv.toString('base64')}:${authTag.toString('base64')}:${encrypted.toString('base64')}`;
}

/**
 * Decrypts a stored enc:v1:... webhook signing secret.
 * Strictly rejects empty, plaintext, malformed, or tampered values (fail closed).
 */
export function decryptWebhookSecret(stored: string): string {
  if (!stored || !stored.trim()) {
    throw new WebhookSecretCryptoError('Webhook signing secret is missing');
  }

  if (!isEncryptedWebhookSecret(stored)) {
    throw new WebhookSecretCryptoError(
      'Webhook signing secret is not encrypted with enc:v1 envelope; run migration before delivery'
    );
  }

  const payload = stored.slice(ENVELOPE_PREFIX.length);
  const parts = payload.split(':');
  if (parts.length !== 3) {
    throw new WebhookSecretCryptoError('Malformed encrypted webhook secret envelope');
  }

  const [ivB64, tagB64, ctB64] = parts;
  if (!ivB64 || !tagB64 || !ctB64) {
    throw new WebhookSecretCryptoError('Malformed encrypted webhook secret envelope');
  }
  const iv = Buffer.from(ivB64, 'base64');
  const authTag = Buffer.from(tagB64, 'base64');
  const ciphertext = Buffer.from(ctB64, 'base64');

  if (iv.length !== IV_BYTES || authTag.length !== AUTH_TAG_BYTES || ciphertext.length === 0) {
    throw new WebhookSecretCryptoError('Invalid IV, auth tag, or ciphertext length in webhook secret envelope');
  }

  const key = loadWebhookEncryptionKey();
  try {
    const decipher = crypto.createDecipheriv(ALGORITHM, key, iv, { authTagLength: AUTH_TAG_BYTES });
    decipher.setAuthTag(authTag);
    const decrypted = Buffer.concat([decipher.update(ciphertext), decipher.final()]).toString('utf8');
    if (!decrypted) {
      throw new WebhookSecretCryptoError('Decrypted webhook signing secret is empty');
    }
    return decrypted;
  } catch (err) {
    if (err instanceof WebhookSecretCryptoError) throw err;
    throw new WebhookSecretCryptoError('Failed to authenticate or decrypt webhook signing secret');
  }
}

interface WebhookConfigRow {
  id: string;
  secretHash: string;
  secondarySecret: string | null;
}

interface WebhookConfigPrismaLike {
  webhookConfig: {
    findMany: (args: {
      select: { id: true; secretHash: true; secondarySecret: true };
    }) => Promise<WebhookConfigRow[]>;
    update: (args: {
      where: { id: string };
      data: { secretHash?: string; secondarySecret?: string };
    }) => Promise<unknown>;
  };
}

/**
 * Idempotently converts any legacy plaintext webhookConfig secrets in PostgreSQL
 * to enc:v1 AES-256-GCM ciphertext. Skips rows already encrypted.
 */
export async function migratePlaintextWebhookSecrets(
  db: WebhookConfigPrismaLike
): Promise<{ migrated: number; skipped: number }> {
  // Validate key up front before touching the database
  loadWebhookEncryptionKey();

  const rows = await db.webhookConfig.findMany({
    select: { id: true, secretHash: true, secondarySecret: true },
  });

  let migrated = 0;
  let skipped = 0;

  for (const row of rows) {
    const updateData: { secretHash?: string; secondarySecret?: string } = {};

    if (row.secretHash && row.secretHash.trim() && !isEncryptedWebhookSecret(row.secretHash)) {
      updateData.secretHash = encryptWebhookSecret(row.secretHash);
    }

    if (
      row.secondarySecret &&
      row.secondarySecret.trim() &&
      !isEncryptedWebhookSecret(row.secondarySecret)
    ) {
      updateData.secondarySecret = encryptWebhookSecret(row.secondarySecret);
    }

    if (Object.keys(updateData).length > 0) {
      await db.webhookConfig.update({
        where: { id: row.id },
        data: updateData,
      });
      migrated += 1;
    } else {
      skipped += 1;
    }
  }

  return { migrated, skipped };
}
