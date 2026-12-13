import { createCipheriv, createDecipheriv, randomBytes } from 'crypto';
import {
  CreateBucketCommand,
  DeleteObjectCommand,
  GetObjectCommand,
  HeadBucketCommand,
  PutObjectCommand,
  S3Client,
} from '@aws-sdk/client-s3';

/**
 * Private documents (KYC files) in S3-compatible storage (SeaweedFS locally, S3 in
 * production), encrypted here before upload with AES-256-GCM. The object key is
 * the authenticated data, so a ciphertext copied to another key will not
 * decrypt. Format: version (1 byte) | iv (12) | tag (16) | ciphertext.
 */

const FORMAT_VERSION = 1;
const IV_BYTES = 12;
const TAG_BYTES = 16;

export class StorageUnavailableError extends Error {}

interface StoreConfig {
  client: S3Client;
  bucket: string;
  key: Buffer;
}

let cached: StoreConfig | null | undefined;
let bucketReady: Promise<void> | null = null;

/** Null when storage or the encryption key is not configured: uploads then fail closed. */
function config(): StoreConfig | null {
  if (cached !== undefined) return cached;
  const { OBJECT_STORAGE_ENDPOINT, OBJECT_STORAGE_ACCESS_KEY, OBJECT_STORAGE_SECRET_KEY, DOCUMENT_ENCRYPTION_KEY } = process.env;
  const key = DOCUMENT_ENCRYPTION_KEY ? Buffer.from(DOCUMENT_ENCRYPTION_KEY, 'base64') : null;
  if (!OBJECT_STORAGE_ENDPOINT || !OBJECT_STORAGE_ACCESS_KEY || !OBJECT_STORAGE_SECRET_KEY || key?.length !== 32) {
    cached = null;
    return cached;
  }
  cached = {
    client: new S3Client({
      endpoint: OBJECT_STORAGE_ENDPOINT,
      region: process.env.OBJECT_STORAGE_REGION || 'us-east-1',
      forcePathStyle: true,
      credentials: { accessKeyId: OBJECT_STORAGE_ACCESS_KEY, secretAccessKey: OBJECT_STORAGE_SECRET_KEY },
    }),
    bucket: process.env.OBJECT_STORAGE_BUCKET || 'merchant-documents',
    key,
  };
  return cached;
}

function requireStore(): StoreConfig {
  const c = config();
  if (!c) throw new StorageUnavailableError('Document storage is not configured');
  return c;
}

async function ensureBucket(c: StoreConfig) {
  bucketReady ??= c.client
    .send(new HeadBucketCommand({ Bucket: c.bucket }))
    .then(() => undefined)
    .catch(async () => {
      await c.client.send(new CreateBucketCommand({ Bucket: c.bucket }));
    })
    .catch((err) => {
      bucketReady = null; // try again next time
      throw err;
    });
  return bucketReady;
}

export function encrypt(key: Buffer, objectKey: string, plain: Buffer): Buffer {
  const iv = randomBytes(IV_BYTES);
  const cipher = createCipheriv('aes-256-gcm', key, iv);
  cipher.setAAD(Buffer.from(objectKey));
  const body = Buffer.concat([cipher.update(plain), cipher.final()]);
  return Buffer.concat([Buffer.from([FORMAT_VERSION]), iv, cipher.getAuthTag(), body]);
}

export function decrypt(key: Buffer, objectKey: string, sealed: Buffer): Buffer {
  if (sealed[0] !== FORMAT_VERSION) throw new Error('Unknown document format');
  const iv = sealed.subarray(1, 1 + IV_BYTES);
  const tag = sealed.subarray(1 + IV_BYTES, 1 + IV_BYTES + TAG_BYTES);
  const decipher = createDecipheriv('aes-256-gcm', key, iv);
  decipher.setAAD(Buffer.from(objectKey));
  decipher.setAuthTag(tag);
  return Buffer.concat([decipher.update(sealed.subarray(1 + IV_BYTES + TAG_BYTES)), decipher.final()]);
}

export const DocumentStore = {
  isConfigured: () => config() !== null,

  async put(objectKey: string, plain: Buffer): Promise<void> {
    const c = requireStore();
    await ensureBucket(c);
    await c.client.send(
      new PutObjectCommand({ Bucket: c.bucket, Key: objectKey, Body: encrypt(c.key, objectKey, plain), ContentType: 'application/octet-stream' }),
    );
  },

  async get(objectKey: string): Promise<Buffer> {
    const c = requireStore();
    const res = await c.client.send(new GetObjectCommand({ Bucket: c.bucket, Key: objectKey }));
    const sealed = Buffer.from(await res.Body!.transformToByteArray());
    return decrypt(c.key, objectKey, sealed);
  },

  async remove(objectKey: string): Promise<void> {
    const c = requireStore();
    await c.client.send(new DeleteObjectCommand({ Bucket: c.bucket, Key: objectKey }));
  },
};
