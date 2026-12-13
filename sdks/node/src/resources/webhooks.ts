import * as crypto from 'crypto';
import { GatewayError } from '../errors';

/** Default age, in seconds, beyond which a webhook is treated as a replay. */
export const DEFAULT_WEBHOOK_TOLERANCE_SECONDS = 300;

export class Webhooks {
  /**
   * Verifies an incoming webhook: its signature and its age.
   * @param payload The raw, unparsed body of the request.
   * @param signatureHeader The `X-Webhook-Signature` header: `t=<unix seconds>,v1=<hex>`,
   *   with a second `v1=` entry while a webhook secret is being rotated.
   *   Each `v1` is the hex HMAC-SHA256 of `<t>.<raw body>` with a signing secret.
   * @param secret Your webhook signing secret (available in the merchant dashboard).
   * @param toleranceSeconds Reject webhooks whose timestamp is further than this from now
   *   (default 300). Protects against replayed deliveries.
   * @returns true when valid. Throws a GatewayError otherwise.
   */
  public verifySignature(
    payload: string,
    signatureHeader: string,
    secret: string,
    toleranceSeconds: number = DEFAULT_WEBHOOK_TOLERANCE_SECONDS,
  ): boolean {
    if (!payload) {
      throw new GatewayError('Webhook payload is empty.', 'invalid_payload');
    }
    if (!signatureHeader) {
      throw new GatewayError('Webhook signature header (X-Webhook-Signature) is missing.', 'missing_signature');
    }
    if (!secret) {
      throw new GatewayError('Webhook secret is required to verify signatures.', 'missing_secret');
    }

    const parts = signatureHeader.split(',').map((part) => part.trim());
    const timestamp = parts.find((part) => part.startsWith('t='))?.slice(2) ?? '';
    if (!/^\d+$/.test(timestamp)) {
      throw new GatewayError('Webhook signature header has no valid timestamp (t=).', 'invalid_signature');
    }
    const age = Math.abs(Math.floor(Date.now() / 1000) - Number(timestamp));
    if (age > toleranceSeconds) {
      throw new GatewayError('Webhook timestamp is outside the tolerance; possible replay.', 'timestamp_out_of_tolerance');
    }

    const expected = Buffer.from(
      crypto.createHmac('sha256', secret).update(`${timestamp}.`, 'utf8').update(payload, 'utf8').digest('hex'),
      'utf8',
    );

    // Any v1 entry may match (one per active secret). Constant-time comparison.
    const isValid = parts
      .filter((part) => part.startsWith('v1='))
      .some((part) => {
        const candidate = Buffer.from(part.slice(3), 'utf8');
        return candidate.length === expected.length && crypto.timingSafeEqual(candidate, expected);
      });

    if (!isValid) {
      throw new GatewayError('Webhook signature verification failed.', 'invalid_signature');
    }

    return true;
  }
}
