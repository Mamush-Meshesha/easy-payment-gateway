import { prisma } from '../dal/prisma';
import { CreateMerchantDto } from '../dtos/merchant.dto';

import { EventEnvelope, MerchantCreatedEvent } from '@payment-gateway/event-schemas';
import { randomUUID } from 'crypto';
import { provisionOwnerViaGrpc } from '../grpc/auth.client';
import { PAYMENT_METHODS, enabledMethodCodes, toMethodCode } from './payment-methods';
import { NotFoundError } from './errors';

const PROFILE_SELECT = {
  id: true,
  legalName: true,
  displayName: true,
  status: true,
  country: true,
  defaultCurrency: true,
  createdAt: true,
} as const;

export class MerchantService {
  static async createMerchant(data: CreateMerchantDto) {
    return await prisma.$transaction(async (tx: any) => {
      const merchant = await tx.merchant.create({
        data: {
          legalName: data.legalName,
          displayName: data.displayName,
          country: data.country,
          defaultCurrency: data.defaultCurrency,
          status: 'ACTIVE'
        }
      });

      const eventPayload: EventEnvelope<MerchantCreatedEvent> = {
        eventId: randomUUID(),
        eventType: 'merchant.created',
        eventVersion: 1,
        occurredAt: new Date().toISOString(),
        producer: 'merchant-service',
        correlationId: randomUUID(),
        payload: {
          merchantId: merchant.id,
          email: data.ownerEmail,
          legalName: data.legalName,
          createdAt: merchant.createdAt.toISOString()
        }
      };

      await tx.outboxEvent.create({
        data: {
          aggregateType: 'Merchant',
          aggregateId: merchant.id,
          eventType: eventPayload.eventType,
          payload: eventPayload as any
        }
      });

      // Try immediate synchronous provisioning for better UX.
      // If it fails, the outbox publisher will eventually deliver it.
      provisionOwnerViaGrpc(merchant.id, data.ownerEmail, data.legalName).catch(err => {
        console.error('Failed to trigger immediate gRPC provisioning', err);
      });

      return merchant;
    });
  }

  /** The merchant's public profile: no keys, secrets or webhook configs. */
  static async getMerchant(merchantId: string) {
    if (!merchantId) return null;
    return prisma.merchant.findUnique({ where: { id: merchantId }, select: PROFILE_SELECT });
  }

  /** The name customers see at checkout. Legal details come from KYC. */
  static async updateDisplayName(merchantId: string, displayName: string) {
    const { count } = await prisma.merchant.updateMany({ where: { id: merchantId }, data: { displayName } });
    if (count === 0) throw new NotFoundError('Merchant not found');
    return MerchantService.getMerchant(merchantId);
  }

  static async publishConfigUpdatedEvent(tx: any, merchantId: string) {
    // 1. Fetch latest state and increment version
    const prefs = await tx.merchantPreference.upsert({
      where: { merchantId },
      update: { version: { increment: 1 } },
      create: { merchantId, version: 1 }
    });
    
    // 2. The explicit list of enabled methods (empty means none)
    const rows = await tx.merchantPaymentMethod.findMany({ where: { merchantId } });
    const enabledMethods = enabledMethodCodes(rows);

    // 3. Write to Outbox
    await tx.outboxEvent.create({
      data: {
        aggregateType: 'Merchant',
        aggregateId: merchantId,
        eventType: 'merchant.config_updated',
        // The outbox stores the full envelope (as merchant.created does):
        // consumers ignore a message without eventType.
        payload: {
          eventId: randomUUID(),
          eventType: 'merchant.config_updated',
          eventVersion: 1,
          occurredAt: new Date().toISOString(),
          producer: 'merchant-service',
          correlationId: merchantId,
          payload: {
            merchant_id: merchantId,
            version: prefs.version,
            fee_routing: prefs.transactionFeePayer,
            enabled_payment_methods: enabledMethods,
            updated_at: new Date().toISOString()
          }
        }
      }
    });
    return prefs;
  }

  /** Every method in the catalog with whether this merchant has it on. */
  static async getPaymentMethods(merchantId: string) {
    const rows = await prisma.merchantPaymentMethod.findMany({ where: { merchantId } });
    const enabled = new Set(enabledMethodCodes(rows));
    return PAYMENT_METHODS.map((m) => ({ ...m, enabled: enabled.has(m.code) }));
  }

  static async togglePaymentMethod(merchantId: string, rawCode: string, isEnabled: boolean) {
    const methodCode = toMethodCode(rawCode);
    if (!methodCode) throw new NotFoundError(`Unknown payment method: ${rawCode}`);
    await prisma.$transaction(async (tx) => {
      await tx.merchantPaymentMethod.upsert({
        where: { merchantId_methodCode: { merchantId, methodCode } },
        update: { isEnabled },
        create: { merchantId, methodCode, isEnabled }
      });
      await MerchantService.publishConfigUpdatedEvent(tx, merchantId);
    });
    return MerchantService.getPaymentMethods(merchantId);
  }
}
