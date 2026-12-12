import { randomUUID } from 'crypto';
import { prisma } from '../dal/prisma';
import { DocumentStore } from './document-store';
import { ConflictError, NotFoundError } from './errors';
import {
  BUSINESS_TYPES,
  acceptedDocumentTypes,
  businessTypes,
  countryCode,
  requiredDocuments,
  supportedCountries,
  taxIdValid,
} from './kyc-requirements';

/**
 * Business verification. A profile is a draft (PENDING) the merchant fills in
 * and saves step by step, then submits (UNDER_REVIEW); an admin approves
 * (VERIFIED) or rejects it (REJECTED, editable again). LIVE mode needs VERIFIED.
 */

export const KYC_STATUS = { DRAFT: 'PENDING', IN_REVIEW: 'UNDER_REVIEW', VERIFIED: 'VERIFIED', REJECTED: 'REJECTED' } as const;

/**
 * How deeply a business was checked: 1 basic, 2 full, 3 enhanced. A corridor
 * can ask for a minimum tier on LIVE payments. 0 = not verified.
 */
export const MIN_TIER = 1;
export const MAX_TIER = 3;
export function kycTier(profile: { status: string; tier: number } | null | undefined): number {
  return profile?.status === KYC_STATUS.VERIFIED ? profile.tier : 0;
}

const EDITABLE = [KYC_STATUS.DRAFT, KYC_STATUS.REJECTED];

export class ValidationError extends Error {
  constructor(message: string, readonly problems: string[] = []) {
    super(message);
  }
}
export class NotVerifiedError extends Error {}

/** Fields the merchant fills in. Anything else in a request is ignored. */
export const KYC_FIELDS = [
  'country',
  'businessType',
  'businessName',
  'registrationNo',
  'taxId',
  'websiteUrl',
  'supportEmail',
  'addressLine1',
  'city',
  'state',
  'postalCode',
  'expectedVolume',
  'representativeName',
  'representativeDob',
] as const;
type KycField = (typeof KYC_FIELDS)[number];
type Draft = Partial<Record<KycField, string | null>>;

const REQUIRED_FIELDS: { field: KycField; label: string }[] = [
  { field: 'country', label: 'Country of registration' },
  { field: 'businessType', label: 'Business type' },
  { field: 'businessName', label: 'Registered business name' },
  { field: 'registrationNo', label: 'Registration or licence number' },
  { field: 'taxId', label: 'Tax ID' },
  { field: 'supportEmail', label: 'Support email' },
  { field: 'addressLine1', label: 'Street address' },
  { field: 'city', label: 'City' },
  { field: 'expectedVolume', label: 'Expected monthly volume' },
  { field: 'representativeName', label: 'Representative name' },
  { field: 'representativeDob', label: 'Representative date of birth' },
];

export const EXPECTED_VOLUMES = ['UNDER_10K', '10K_100K', '100K_1M', 'OVER_1M'] as const;
const MAX_FIELD = 200;
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const DATE = /^\d{4}-\d{2}-\d{2}$/;

const ACCEPTED_FILES: { contentType: string; magic: number[] }[] = [
  { contentType: 'application/pdf', magic: [0x25, 0x50, 0x44, 0x46, 0x2d] }, // %PDF-
  { contentType: 'image/png', magic: [0x89, 0x50, 0x4e, 0x47] },
  { contentType: 'image/jpeg', magic: [0xff, 0xd8, 0xff] },
];
export const ACCEPTED_CONTENT_TYPES = ACCEPTED_FILES.map((f) => f.contentType);
export const maxDocumentBytes = () => Number(process.env.KYC_MAX_DOCUMENT_BYTES || 10 * 1024 * 1024);

/** The file's real type from its first bytes; the declared type is not trusted. */
export function sniffContentType(bytes: Buffer): string | null {
  return ACCEPTED_FILES.find((f) => f.magic.every((b, i) => bytes[i] === b))?.contentType ?? null;
}

function clean(value: unknown): string | null {
  if (value === null || value === undefined) return null;
  const s = String(value).trim();
  return s ? s.slice(0, MAX_FIELD) : null;
}

/** Field-level problems for what is filled in; missing fields are checked on submit. */
function fieldProblems(d: Draft): string[] {
  const problems: string[] = [];
  if (d.country && !countryCode(d.country)) problems.push('We cannot verify businesses in this country yet');
  if (d.businessType && !BUSINESS_TYPES.includes(d.businessType as never)) problems.push('Unknown business type');
  if (d.supportEmail && !EMAIL.test(d.supportEmail)) problems.push('Support email is not a valid email');
  if (d.websiteUrl && !/^https?:\/\/\S+\.\S+/.test(d.websiteUrl)) problems.push('Website must start with http:// or https://');
  if (d.expectedVolume && !EXPECTED_VOLUMES.includes(d.expectedVolume as never)) problems.push('Unknown expected volume');
  if (d.representativeDob && !(DATE.test(d.representativeDob) && adult(d.representativeDob))) {
    problems.push('The representative must be at least 18');
  }
  if (d.country && d.taxId && countryCode(d.country) && !taxIdValid(d.country, d.taxId)) problems.push('Tax ID has the wrong format');
  return problems;
}

function adult(dob: string): boolean {
  const born = new Date(`${dob}T00:00:00Z`);
  if (Number.isNaN(born.getTime())) return false;
  const eighteen = new Date(born);
  eighteen.setUTCFullYear(born.getUTCFullYear() + 18);
  return eighteen <= new Date();
}

async function profileFor(merchantId: string) {
  const merchant = await prisma.merchant.findUnique({ where: { id: merchantId }, select: { id: true, country: true } });
  if (!merchant) throw new NotFoundError('Merchant not found');
  const existing = await prisma.kycProfile.findUnique({ where: { merchantId }, include: { documents: true } });
  if (existing) return existing;
  // Start from the merchant's country when it is one we support.
  return prisma.kycProfile.create({
    data: { merchantId, status: KYC_STATUS.DRAFT, country: countryCode(merchant.country) },
    include: { documents: true },
  });
}

function assertEditable(status: string) {
  if (!EDITABLE.includes(status as never)) {
    throw new ConflictError(status === KYC_STATUS.VERIFIED ? 'Your business is already verified' : 'Your details are being reviewed and cannot be changed now');
  }
}

/** What is still missing before the profile can be submitted. */
function missing(profile: Draft & { documents: { documentType: string }[] }): string[] {
  const out = REQUIRED_FIELDS.filter(({ field }) => !profile[field]).map(({ label }) => label);
  if (profile.country && profile.businessType) {
    const have = new Set(profile.documents.map((d) => d.documentType));
    for (const doc of requiredDocuments(profile.country, profile.businessType)) {
      if (!have.has(doc.type)) out.push(doc.label);
    }
  }
  return out;
}

export function view(profile: Awaited<ReturnType<typeof profileFor>>) {
  const { documents, merchantId: _merchantId, ...rest } = profile;
  return {
    ...rest,
    editable: EDITABLE.includes(profile.status as never),
    missing: missing(profile),
    requiredDocuments: profile.country && profile.businessType ? requiredDocuments(profile.country, profile.businessType) : [],
    documents: documents.map((d) => ({
      id: d.id,
      documentType: d.documentType,
      fileName: d.fileName,
      contentType: d.contentType,
      sizeBytes: d.sizeBytes,
      verificationStatus: d.verificationStatus,
      rejectionReason: d.rejectionReason,
      createdAt: d.createdAt,
    })),
  };
}

export class KycService {
  /** The options the stepper offers: countries, business types, volume bands, file limits. */
  static options() {
    return {
      countries: supportedCountries(),
      businessTypes: businessTypes(),
      expectedVolumes: EXPECTED_VOLUMES,
      acceptedContentTypes: ACCEPTED_CONTENT_TYPES,
      maxDocumentBytes: maxDocumentBytes(),
      uploadsEnabled: DocumentStore.isConfigured(),
    };
  }

  static async get(merchantId: string) {
    return view(await profileFor(merchantId));
  }

  /** Saves progress. Only the fields given change; each is checked for shape, not completeness. */
  static async saveDraft(merchantId: string, input: Record<string, unknown>) {
    const profile = await profileFor(merchantId);
    assertEditable(profile.status);
    const changes: Draft = {};
    for (const field of KYC_FIELDS) {
      if (field in input) changes[field] = clean(input[field]);
    }
    if (changes.country) changes.country = countryCode(changes.country) ?? changes.country;
    const problems = fieldProblems({ ...profile, ...changes });
    if (problems.length) throw new ValidationError(problems[0]!, problems);

    const { count } = await prisma.kycProfile.updateMany({
      where: { id: profile.id, status: { in: EDITABLE } },
      data: changes,
    });
    if (count === 0) assertEditable(KYC_STATUS.IN_REVIEW);
    return KycService.get(merchantId);
  }

  /** Stores one document per type; a new upload replaces the old file. */
  static async addDocument(merchantId: string, documentType: string, fileName: string, declaredType: string, bytes: Buffer) {
    const profile = await profileFor(merchantId);
    assertEditable(profile.status);
    if (!profile.country) throw new ValidationError('Choose your country of registration first');
    if (!acceptedDocumentTypes(profile.country).has(documentType)) throw new ValidationError('This document type is not needed for your country');
    if (bytes.length === 0) throw new ValidationError('The file is empty');
    if (bytes.length > maxDocumentBytes()) throw new ValidationError('The file is too large');
    const contentType = sniffContentType(bytes);
    if (!contentType) throw new ValidationError('Upload a PDF, PNG or JPEG file');
    if ((declaredType.split(';')[0] ?? '').trim().toLowerCase() !== contentType) throw new ValidationError("The file's contents do not match its type");

    const objectKey = `kyc/${merchantId}/${randomUUID()}`;
    await DocumentStore.put(objectKey, bytes);
    const previous = profile.documents.filter((d) => d.documentType === documentType);
    await prisma.$transaction([
      prisma.kycDocument.deleteMany({ where: { id: { in: previous.map((d) => d.id) } } }),
      prisma.kycDocument.create({
        data: {
          kycProfileId: profile.id,
          documentType,
          s3Uri: objectKey,
          fileName: clean(fileName) ?? 'document',
          contentType,
          sizeBytes: bytes.length,
        },
      }),
    ]);
    // The rows are gone; a failed cleanup only leaves an unreferenced encrypted object.
    await Promise.allSettled(previous.map((d) => DocumentStore.remove(d.s3Uri)));
    return KycService.get(merchantId);
  }

  static async removeDocument(merchantId: string, documentId: string) {
    const profile = await profileFor(merchantId);
    assertEditable(profile.status);
    const doc = profile.documents.find((d) => d.id === documentId);
    if (!doc) throw new NotFoundError('Document not found');
    await prisma.kycDocument.delete({ where: { id: doc.id } });
    await DocumentStore.remove(doc.s3Uri).catch(() => undefined);
    return KycService.get(merchantId);
  }

  /** The decrypted file, only for a document of this merchant. */
  static async readDocument(merchantId: string, documentId: string) {
    const doc = await prisma.kycDocument.findFirst({ where: { id: documentId, kycProfile: { merchantId } } });
    if (!doc) throw new NotFoundError('Document not found');
    return { bytes: await DocumentStore.get(doc.s3Uri), contentType: doc.contentType ?? 'application/octet-stream', fileName: doc.fileName ?? 'document' };
  }

  static async submit(merchantId: string) {
    const profile = await profileFor(merchantId);
    assertEditable(profile.status);
    const problems = [...fieldProblems(profile), ...missing(profile).map((m) => `${m} is missing`)];
    if (problems.length) throw new ValidationError('Some details are missing or invalid', problems);

    const { count } = await prisma.kycProfile.updateMany({
      where: { id: profile.id, status: { in: EDITABLE } },
      data: { status: KYC_STATUS.IN_REVIEW, submittedAt: new Date(), rejectionReason: null },
    });
    if (count === 0) assertEditable(KYC_STATUS.IN_REVIEW);
    return KycService.get(merchantId);
  }

  static async isVerified(merchantId: string): Promise<boolean> {
    const profile = await prisma.kycProfile.findUnique({ where: { merchantId }, select: { status: true } });
    return profile?.status === KYC_STATUS.VERIFIED;
  }

  /** LIVE mode needs a verified business. Throws NotVerifiedError otherwise. */
  static async requireVerifiedForLive(merchantId: string, environment: string) {
    if (environment !== 'LIVE') return;
    if (!(await KycService.isVerified(merchantId))) {
      throw new NotVerifiedError('Verify your business before using live mode');
    }
  }
}
