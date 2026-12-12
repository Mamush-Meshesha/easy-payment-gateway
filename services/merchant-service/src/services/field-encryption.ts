import { decrypt, encrypt } from './document-store';

/**
 * Encrypts single database values (bank account numbers) with the same key and
 * format as KYC documents. `context` names the row the value belongs to: a value
 * copied to another row does not decrypt.
 */

export class FieldEncryptionError extends Error {}

function key(): Buffer {
  const k = Buffer.from(process.env.DOCUMENT_ENCRYPTION_KEY || '', 'base64');
  if (k.length !== 32) throw new FieldEncryptionError('DOCUMENT_ENCRYPTION_KEY is not configured');
  return k;
}

export const seal = (context: string, plain: string) => encrypt(key(), context, Buffer.from(plain)).toString('base64');
export const open = (context: string, sealed: string) => decrypt(key(), context, Buffer.from(sealed, 'base64')).toString();
