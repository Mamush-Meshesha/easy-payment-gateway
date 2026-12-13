import { randomUUID } from 'crypto';
import * as grpc from '@grpc/grpc-js';
import { prisma } from '../dal/prisma';
import { fxClient, ledgerClient, paymentWriteClient } from './network.clients';

// Changes that move money or set a price for everybody need two people in LIVE:
// one administrator asks, another one approves, and only then is it done. TEST
// has no real money, so there it is done at once.

const HOUR = 3_600_000;
const DAY = 24 * HOUR;
/** An approval that did not end in this time was interrupted; somebody may approve again. */
const APPLY_WITHIN = 60_000;

type Kind = {
  client: () => any;
  method: string;
  /** How long it can wait. A rate goes out of date. */
  ttl: number;
  /** The payment-service wants to know who asks and for which environment. */
  context?: boolean;
};

export const KINDS: Record<string, Kind> = {
  FX_TRADE: { client: () => ledgerClient, method: 'RecordFxTrade', ttl: 7 * DAY },
  POSITION_LIMIT: { client: () => fxClient, method: 'SetPositionLimit', ttl: 7 * DAY },
  FX_RATE: { client: () => fxClient, method: 'SetExchangeRate', ttl: HOUR },
  PAYABLE_PAYMENT: { client: () => ledgerClient, method: 'PayPayable', ttl: 7 * DAY },
  RETURN_PAID: { client: () => paymentWriteClient, method: 'ResolveReturn', ttl: 7 * DAY, context: true },
};

export class ApprovalError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

// The service said no; asking again gives the same answer.
const FINAL = new Set<number>([grpc.status.INVALID_ARGUMENT, grpc.status.NOT_FOUND, grpc.status.FAILED_PRECONDITION, grpc.status.ALREADY_EXISTS, grpc.status.PERMISSION_DENIED, grpc.status.OUT_OF_RANGE]);

export type MetadataFor = (environment: string) => grpc.Metadata;

function apply(kind: Kind, payload: any, environment: string | null, metadataFor: MetadataFor): Promise<void> {
  return new Promise((resolve, reject) => {
    const client = kind.client();
    if (!client) return reject(new ApprovalError(503, `${kind.method} is not configured on this deployment`));
    const done = (err: any) => (err ? reject(err) : resolve());
    if (kind.context) client[kind.method](payload, metadataFor(environment ?? ''), done);
    else client[kind.method](payload, done);
  });
}

/** Stores a request. The same id again (a repeated click) is the same request. */
export async function requestApproval(kind: keyof typeof KINDS, environment: string | null, payload: object, requestedBy: string, id: string = randomUUID()) {
  const now = Date.now();
  await prisma.approval.createMany({
    data: [{ id, kind, environment, payload, requestedBy, expiresAt: new Date(now + KINDS[kind].ttl) }],
    skipDuplicates: true,
  });
  const stored = await prisma.approval.findUniqueOrThrow({ where: { id } });
  if (stored.kind !== kind || stored.requestedBy !== requestedBy) throw new ApprovalError(409, 'this id belongs to another request');
  return stored;
}

export async function decide(id: string, decidedBy: string, approve: boolean, note: string, metadataFor: MetadataFor) {
  const found = await prisma.approval.findUnique({ where: { id } });
  if (!found) throw new ApprovalError(404, 'request not found');
  if (found.requestedBy === decidedBy && approve) throw new ApprovalError(403, 'You asked for this change, so another administrator must approve it.');
  if (approve && found.expiresAt <= new Date()) throw new ApprovalError(409, 'This request is too old. Reject it and ask again.');

  // Only one decision counts: whoever claims it first.
  const now = new Date();
  const open = { id, OR: [{ status: 'PENDING' }, { status: 'APPLYING', decidedAt: { lt: new Date(now.getTime() - APPLY_WITHIN) } }] };
  const claim = await prisma.approval.updateMany({
    // What was being applied may have been done: it can be repeated, not rejected.
    where: approve ? open : { id, status: 'PENDING' },
    data: approve ? { status: 'APPLYING', decidedBy, decidedAt: now } : { status: 'REJECTED', decidedBy, decidedAt: now, note },
  });
  if (claim.count === 0) throw new ApprovalError(409, 'This request was already decided.');
  if (!approve) return prisma.approval.findUniqueOrThrow({ where: { id } });

  const finish = (data: object) => prisma.approval.update({ where: { id }, data });
  try {
    await apply(KINDS[found.kind], found.payload, found.environment, metadataFor);
  } catch (err: any) {
    const reason = err.details || err.message;
    if (FINAL.has(err.code)) return finish({ status: 'FAILED', note: reason });
    // No clear answer: it may be done or not. Every one of these can be repeated safely.
    await finish({ status: 'PENDING', decidedBy: null, decidedAt: null, note: reason });
    throw new ApprovalError(503, `Not done yet: ${reason}. Approve it again in a moment.`);
  }
  return finish({ status: 'APPROVED', note: note || null });
}

export const listApprovals = (take: number) =>
  Promise.all([
    prisma.approval.findMany({ where: { status: { in: ['PENDING', 'APPLYING'] } }, orderBy: { requestedAt: 'asc' }, take }),
    prisma.approval.findMany({ where: { status: { notIn: ['PENDING', 'APPLYING'] } }, orderBy: { decidedAt: 'desc' }, take }),
  ]).then(([waiting, decided]) => ({ waiting, decided }));
