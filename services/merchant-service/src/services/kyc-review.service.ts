import { prisma } from '../dal/prisma';
import { merchantIsClear } from '../grpc/compliance.client';
import { logger } from '../utils/logger';
import { ConflictError, NotFoundError } from './errors';
import { countryCode } from './kyc-requirements';
import { KYC_STATUS, MAX_TIER, MIN_TIER, ValidationError, view } from './kyc.service';

/**
 * The admin side of business verification: the review queue, one submission in
 * full, and the decision. Approving makes LIVE mode available; rejecting sends
 * the profile back to the merchant with the reason, editable again. Merchant
 * status (ACTIVE/SUSPENDED) is a separate control and is never changed here.
 */

const STATUSES: readonly string[] = Object.values(KYC_STATUS);
const MIN_REASON = 5;
const MAX_REASON = 500;
const MAX_PAGE = 100;

export interface KycQueueQuery {
  status?: string | undefined;
  q?: string | undefined;
  page?: number;
  limit?: number;
}

const merchantSelect = { id: true, legalName: true, displayName: true, status: true, country: true } as const;

function assertTier(tier: unknown): asserts tier is number {
  if (!Number.isInteger(tier) || (tier as number) < MIN_TIER || (tier as number) > MAX_TIER) {
    throw new ValidationError(`The tier is ${MIN_TIER} to ${MAX_TIER}`);
  }
}

async function underReview(profileId: string) {
  const profile = await prisma.kycProfile.findUnique({ where: { id: profileId }, select: { status: true, merchantId: true } });
  if (!profile) throw new NotFoundError('Verification not found');
  if (profile.status !== KYC_STATUS.IN_REVIEW) throw new ConflictError('This verification is not waiting for review');
  return profile;
}

/** Nobody on a sanctions list is verified; without an answer nobody is verified either. */
async function assertClear(merchantId: string) {
  let clear: boolean;
  try {
    clear = await merchantIsClear(merchantId);
  } catch (err) {
    logger.error('Compliance check failed', { merchantId, error: (err as Error).message });
    throw new ConflictError('The sanctions check is not available. Try again in a moment.');
  }
  if (!clear) throw new ConflictError('A compliance case stands against this business. Decide it first, under Compliance.');
}

export class KycReviewService {
  /** The queue. Submissions waiting for review come oldest first; anything else, most recent first. */
  static async list({ status, q, page = 1, limit = 25 }: KycQueueQuery) {
    if (status && !STATUSES.includes(status)) throw new ValidationError(`Unknown status ${status}`);
    const take = Math.min(Math.max(limit, 1), MAX_PAGE);
    const current = Math.max(page, 1);
    const search = q?.trim();
    const where = {
      ...(status ? { status } : {}),
      ...(search
        ? {
            OR: [
              { businessName: { contains: search, mode: 'insensitive' as const } },
              { merchant: { legalName: { contains: search, mode: 'insensitive' as const } } },
              { merchant: { displayName: { contains: search, mode: 'insensitive' as const } } },
              { merchantId: search },
            ],
          }
        : {}),
    };
    const [rows, total] = await Promise.all([
      prisma.kycProfile.findMany({
        where,
        orderBy: status === KYC_STATUS.IN_REVIEW ? [{ submittedAt: 'asc' }, { id: 'asc' }] : [{ updatedAt: 'desc' }, { id: 'asc' }],
        skip: (current - 1) * take,
        take,
        select: {
          id: true,
          status: true,
          businessName: true,
          businessType: true,
          country: true,
          submittedAt: true,
          reviewedAt: true,
          updatedAt: true,
          merchant: { select: merchantSelect },
          _count: { select: { documents: true } },
        },
      }),
      prisma.kycProfile.count({ where }),
    ]);
    return {
      data: rows.map(({ _count, ...r }) => ({ ...r, documentCount: _count.documents })),
      total,
      page: current,
      limit: take,
      totalPages: Math.ceil(total / take),
    };
  }

  /** One submission as the merchant sees it (fields, documents, what is missing), plus the merchant and the last review. */
  static async get(profileId: string) {
    const profile = await prisma.kycProfile.findUnique({
      where: { id: profileId },
      include: { documents: { orderBy: { createdAt: 'asc' } }, merchant: { select: merchantSelect } },
    });
    if (!profile) throw new NotFoundError('Verification not found');
    const { merchant, ...rest } = profile;
    return { ...view(rest), merchant, reviewedAt: profile.reviewedAt, reviewedBy: profile.reviewedBy };
  }

  /** Verifies the business at a tier. The merchant's country becomes the one that was verified. */
  static async approve(profileId: string, actorId: string, tier: unknown = MIN_TIER) {
    assertTier(tier);
    const { merchantId: business } = await underReview(profileId);
    await assertClear(business);
    await prisma.$transaction(async (tx) => {
      const { count } = await tx.kycProfile.updateMany({
        where: { id: profileId, status: KYC_STATUS.IN_REVIEW },
        data: { status: KYC_STATUS.VERIFIED, tier, verifiedAt: new Date(), rejectionReason: null, reviewedAt: new Date(), reviewedBy: actorId },
      });
      if (count !== 1) throw new ConflictError('This verification changed while you were reviewing it');
      await tx.kycDocument.updateMany({ where: { kycProfileId: profileId }, data: { verificationStatus: 'VERIFIED', rejectionReason: null } });
      const { merchantId, country } = await tx.kycProfile.findUniqueOrThrow({ where: { id: profileId }, select: { merchantId: true, country: true } });
      const verified = countryCode(country);
      if (verified) await tx.merchant.update({ where: { id: merchantId }, data: { country: verified } });
    });
    return KycReviewService.get(profileId);
  }

  /** Moves a verified business to another tier; takes effect on its next payment. */
  static async setTier(profileId: string, actorId: string, tier: unknown) {
    assertTier(tier);
    const { count } = await prisma.kycProfile.updateMany({
      where: { id: profileId, status: KYC_STATUS.VERIFIED },
      data: { tier, reviewedAt: new Date(), reviewedBy: actorId },
    });
    if (count !== 1) throw new ConflictError('Only a verified business has a tier');
    logger.info('KYC tier set', { profileId, tier, actor: actorId });
    return KycReviewService.get(profileId);
  }

  /** Sends it back to the merchant. `documentIds` marks the documents that need replacing. */
  static async reject(profileId: string, reason: string, actorId: string, documentIds: string[] = []) {
    const why = reason.trim();
    if (why.length < MIN_REASON || why.length > MAX_REASON) {
      throw new ValidationError(`Give a reason of ${MIN_REASON} to ${MAX_REASON} characters; the merchant will see it`);
    }
    await underReview(profileId);
    await prisma.$transaction(async (tx) => {
      const { count } = await tx.kycProfile.updateMany({
        where: { id: profileId, status: KYC_STATUS.IN_REVIEW },
        data: { status: KYC_STATUS.REJECTED, rejectionReason: why, reviewedAt: new Date(), reviewedBy: actorId },
      });
      if (count !== 1) throw new ConflictError('This verification changed while you were reviewing it');
      if (documentIds.length) {
        // Scoped to this profile: an id from another merchant changes nothing.
        const marked = await tx.kycDocument.updateMany({
          where: { id: { in: documentIds }, kycProfileId: profileId },
          data: { verificationStatus: 'REJECTED', rejectionReason: why },
        });
        if (marked.count !== new Set(documentIds).size) throw new ValidationError('Some of those documents are not part of this verification');
      }
    });
    return KycReviewService.get(profileId);
  }
}
