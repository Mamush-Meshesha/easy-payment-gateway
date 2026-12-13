import { randomUUID } from 'crypto';
import { prisma } from '../dal/prisma';
import { ConflictError, NotFoundError } from './errors';
import { ValidationError, kycTier } from './kyc.service';

export const MERCHANT_STATUSES = ['PENDING', 'ACTIVE', 'SUSPENDED'] as const;

/** Status changes an admin may make: approve a new merchant, suspend, reactivate. */
const ALLOWED: Record<string, string[]> = {
  PENDING: ['ACTIVE'],
  ACTIVE: ['SUSPENDED'],
  SUSPENDED: ['ACTIVE'],
};

const MIN_REASON = 5;
const MAX_REASON = 500;
const MAX_PAGE = 100;

export interface MerchantListQuery {
  status?: string | undefined;
  q?: string | undefined;
  page?: number;
  limit?: number;
}

export class MerchantAdminService {
  static async list({ status, q, page = 1, limit = 25 }: MerchantListQuery) {
    const take = Math.min(Math.max(limit, 1), MAX_PAGE);
    const skip = (Math.max(page, 1) - 1) * take;
    const search = q?.trim();
    const where = {
      ...(status ? { status } : {}),
      ...(search
        ? {
            OR: [
              { legalName: { contains: search, mode: 'insensitive' as const } },
              { displayName: { contains: search, mode: 'insensitive' as const } },
              { id: search },
            ],
          }
        : {}),
    };
    const [rows, total] = await Promise.all([
      prisma.merchant.findMany({
        where,
        orderBy: { createdAt: 'desc' },
        skip,
        take,
        select: { id: true, legalName: true, displayName: true, status: true, country: true, createdAt: true, kycProfile: { select: { status: true } } },
      }),
      prisma.merchant.count({ where }),
    ]);
    return {
      data: rows.map(({ kycProfile, ...m }) => ({ ...m, kycStatus: kycProfile?.status ?? null })),
      total,
      page: Math.max(page, 1),
      limit: take,
      totalPages: Math.ceil(total / take),
    };
  }

  static async get(id: string) {
    const m = await prisma.merchant.findUnique({
      where: { id },
      select: {
        id: true,
        legalName: true,
        displayName: true,
        status: true,
        country: true,
        defaultCurrency: true,
        createdAt: true,
        kycProfile: { select: { id: true, status: true, tier: true, submittedAt: true, verifiedAt: true, rejectionReason: true } },
        apiKeys: { where: { status: 'ACTIVE' }, select: { environment: true } },
        webhookConfigs: { select: { environment: true } },
        statusChanges: { orderBy: { createdAt: 'desc' }, take: 50 },
      },
    });
    if (!m) throw new NotFoundError('Merchant not found');
    const { apiKeys, webhookConfigs, kycProfile, statusChanges, ...rest } = m;
    const count = (rows: { environment: string }[], env: string) => rows.filter((r) => r.environment.toUpperCase() === env).length;
    return {
      ...rest,
      kyc: kycProfile,
      liveEnabled: kycProfile?.status === 'VERIFIED',
      kycTier: kycTier(kycProfile),
      integration: {
        activeKeys: { TEST: count(apiKeys, 'TEST'), LIVE: count(apiKeys, 'LIVE') },
        webhooks: { TEST: count(webhookConfigs, 'TEST'), LIVE: count(webhookConfigs, 'LIVE') },
      },
      allowedStatuses: ALLOWED[m.status] ?? [],
      history: statusChanges,
    };
  }

  /**
   * Moves a merchant to a new status with a recorded reason. The update only
   * applies if the status is still the one read, so two admins cannot both act
   * on the same state; the history row and the event are in the same transaction.
   */
  static async changeStatus(id: string, to: string, reason: unknown, actorId: string) {
    const why = typeof reason === 'string' ? reason.trim() : '';
    if (why.length < MIN_REASON) throw new ValidationError(`Give a reason of at least ${MIN_REASON} characters`);
    if (why.length > MAX_REASON) throw new ValidationError(`Keep the reason under ${MAX_REASON} characters`);

    const merchant = await prisma.merchant.findUnique({ where: { id }, select: { status: true } });
    if (!merchant) throw new NotFoundError('Merchant not found');
    const from = merchant.status;
    if (!(ALLOWED[from] ?? []).includes(to)) throw new ConflictError(`This merchant is ${from.toLowerCase()} and cannot be moved to ${to.toLowerCase()}`);

    const now = new Date();
    await prisma.$transaction(async (tx) => {
      const { count } = await tx.merchant.updateMany({ where: { id, status: from }, data: { status: to } });
      if (count !== 1) throw new ConflictError('The merchant changed in the meantime; reload and try again');
      await tx.merchantStatusChange.create({ data: { merchantId: id, fromStatus: from, toStatus: to, reason: why, actorId } });
      await tx.outboxEvent.create({
        data: {
          aggregateType: 'merchant',
          aggregateId: id,
          eventType: 'merchant.status.changed',
          payload: {
            eventId: randomUUID(),
            eventType: 'merchant.status.changed',
            eventVersion: 1,
            occurredAt: now.toISOString(),
            producer: 'merchant-service',
            correlationId: randomUUID(),
            payload: { merchantId: id, previousStatus: from, newStatus: to, changedAt: now.toISOString(), reason: why },
          },
        },
      });
    });
    return MerchantAdminService.get(id);
  }
}
