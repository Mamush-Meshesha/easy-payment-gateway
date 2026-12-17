import { KycService } from './kyc.service';
import { prisma } from '../dal/prisma';
import crypto from 'crypto';
import { CreateWebhookConfigDto } from '../dtos/merchant.dto';
import { ConflictError, NotFoundError } from './errors';
import { encryptWebhookSecret } from '../utils/webhook-secret-crypto';

export class WebhookService {
  /**
   * Creates a webhook configuration for a merchant.
   * Generates a unique signing secret used by the merchant to verify webhook payloads.
   */
  static async createWebhookConfig(merchantId: string, data: CreateWebhookConfigDto) {
    // Generate a secure signing secret for HMAC and encrypt it at rest with AES-256-GCM.
    const secretBytes = crypto.randomBytes(32).toString('hex');
    const rawSecret = `whsec_${secretBytes}`;
    const encryptedSecret = encryptWebhookSecret(rawSecret);

    // Live events carry real payment data: never over plain HTTP.
    if (data.environment === 'LIVE' && !/^https:\/\//i.test(data.url)) {
      throw new Error('Live webhook endpoints must use https://');
    }

    // webhook-service sends each event to the one active endpoint of its
    // environment, so a second one would make the target ambiguous.
    await KycService.requireVerifiedForLive(merchantId, data.environment);
    const existing = await prisma.webhookConfig.findFirst({ where: { merchantId, environment: data.environment, isActive: true } });
    if (existing) throw new ConflictError(`A ${data.environment} endpoint already exists. Delete it before adding another.`);

    const webhook = await prisma.webhookConfig.create({
      data: {
        merchantId,
        environment: data.environment,
        url: data.url,
        secretHash: encryptedSecret,
      }
    });

    return {
      id: webhook.id,
      url: webhook.url,
      environment: webhook.environment,
      isActive: webhook.isActive,
      createdAt: webhook.createdAt,
      secret: rawSecret // Returned once so the merchant can configure their verifier
    };
  }

  static async listWebhooks(merchantId: string) {
    return await prisma.webhookConfig.findMany({
      where: { merchantId },
      select: {
        id: true,
        url: true,
        environment: true,
        isActive: true,
        createdAt: true,
        updatedAt: true
      },
      orderBy: { createdAt: 'desc' }
    });
  }

  static async deleteWebhook(merchantId: string, webhookId: string) {
    const { count } = await prisma.webhookConfig.deleteMany({ where: { id: webhookId, merchantId } });
    if (count === 0) throw new NotFoundError('Webhook endpoint not found');
  }
}
