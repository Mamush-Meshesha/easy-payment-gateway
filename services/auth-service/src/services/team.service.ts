import { createHash, randomBytes } from 'crypto';
import type { RoleScope } from '@payment-gateway/shared-auth';
import { prisma } from '../dal/prisma';
import { comparePassword, hashPassword } from '../utils/password.util';
import { getMerchantSummary } from './merchant.client';

/** Roles an owner or admin can hand out. Ownership is never granted here. */
export const ASSIGNABLE_ROLES = ['MERCHANT_ADMIN', 'MERCHANT_DEV', 'MERCHANT_MEMBER'] as const;
export type AssignableRole = (typeof ASSIGNABLE_ROLES)[number];

const OWNER = 'MERCHANT_OWNER';
const SUPER_ADMIN = 'SUPER_ADMIN';

/** The team that runs the platform, in place of a merchant id. Only its own members manage it. */
export const PLATFORM = 'platform';
/** Its members have a role without a merchant. */
const membersOf = (merchantId: string) => (merchantId === PLATFORM ? { merchantId: null, role: { name: SUPER_ADMIN } } : { merchantId });
const HOUR_MS = 60 * 60 * 1000;
const inviteTtlMs = () => Number(process.env.INVITATION_TTL_HOURS || 168) * HOUR_MS;

export class NotFoundError extends Error {}
export class ConflictError extends Error {}
export class ForbiddenError extends Error {}
export class WrongPasswordError extends Error {}

export interface Actor {
  userId: string;
  roles: RoleScope[];
}

const hashToken = (token: string) => createHash('sha256').update(token).digest('hex');
const normalizeEmail = (email: string) => email.trim().toLowerCase();
/** Emails are unique per spelling in the DB, so match accounts ignoring case. */
const sameEmail = (email: string) => ({ equals: email, mode: 'insensitive' as const });

/** The roles this actor may grant, change or remove in this merchant. */
export function manageableRoles(actor: Actor, merchantId: string): readonly string[] {
  const isSuperAdmin = actor.roles.some((r) => r.role === SUPER_ADMIN);
  if (merchantId === PLATFORM) return isSuperAdmin ? [SUPER_ADMIN] : [];
  const role = actor.roles.find((r) => r.merchantId === merchantId)?.role;
  if (isSuperAdmin || role === OWNER) return ASSIGNABLE_ROLES;
  if (role === 'MERCHANT_ADMIN') return ['MERCHANT_DEV', 'MERCHANT_MEMBER'];
  return [];
}

function assertCanManage(actor: Actor, merchantId: string, ...roles: string[]) {
  const allowed = manageableRoles(actor, merchantId);
  if (!roles.every((r) => allowed.includes(r))) {
    throw new ForbiddenError('You cannot manage this role');
  }
}

const pendingWhere = () => ({ acceptedAt: null, revokedAt: null, expiresAt: { gt: new Date() } });

async function audit(actorId: string | null, action: string, merchantId: string, afterData: object) {
  await prisma.auditLog.create({
    data: { actorType: 'USER', actorId, action, resourceType: 'merchant', resourceId: merchantId, afterData },
  });
}

export class TeamService {
  static async list(actor: Actor, merchantId: string) {
    if (merchantId === PLATFORM) assertCanManage(actor, merchantId, SUPER_ADMIN);
    const [rows, invitations] = await Promise.all([
      prisma.userRole.findMany({
        where: membersOf(merchantId),
        include: { user: true, role: true },
        orderBy: { createdAt: 'asc' },
      }),
      prisma.invitation.findMany({
        where: { merchantId, ...pendingWhere() },
        orderBy: { createdAt: 'desc' },
      }),
    ]);
    return {
      members: rows.map((r) => ({
        userId: r.userId,
        email: r.user.email,
        role: r.role.name,
        status: r.user.status,
        joinedAt: r.createdAt,
        lastLoginAt: r.user.lastLoginAt,
      })),
      invitations: invitations.map((i) => ({
        id: i.id,
        email: i.email,
        role: i.role,
        createdAt: i.createdAt,
        expiresAt: i.expiresAt,
      })),
    };
  }

  /** Creates an invitation and returns its token once; only the hash is kept. */
  static async invite(actor: Actor, merchantId: string, rawEmail: string, role: string) {
    assertCanManage(actor, merchantId, role);
    const email = normalizeEmail(rawEmail);

    // An administrator's account is used for nothing else.
    if (merchantId === PLATFORM && (await prisma.user.findFirst({ where: { email: sameEmail(email) } }))) {
      throw new ConflictError(`${email} already has an account. Use an email of its own for an administrator.`);
    }
    const member = await prisma.userRole.findFirst({ where: { ...membersOf(merchantId), user: { email: sameEmail(email) } } });
    if (member) throw new ConflictError(`${email} is already on this team`);
    const pending = await prisma.invitation.findFirst({ where: { merchantId, email, ...pendingWhere() } });
    if (pending) throw new ConflictError(`${email} already has a pending invitation. Revoke it to send a new one.`);

    const token = randomBytes(32).toString('base64url');
    const invitation = await prisma.invitation.create({
      data: {
        merchantId,
        email,
        role,
        tokenHash: hashToken(token),
        invitedBy: actor.userId,
        expiresAt: new Date(Date.now() + inviteTtlMs()),
      },
    });
    await audit(actor.userId, 'team.invited', merchantId, { email, role });
    return {
      invitation: { id: invitation.id, email, role, createdAt: invitation.createdAt, expiresAt: invitation.expiresAt },
      token,
    };
  }

  static async revokeInvitation(actor: Actor, merchantId: string, invitationId: string) {
    const invitation = await prisma.invitation.findFirst({ where: { id: invitationId, merchantId, ...pendingWhere() } });
    if (!invitation) throw new NotFoundError('Invitation not found');
    assertCanManage(actor, merchantId, invitation.role);
    await prisma.invitation.update({ where: { id: invitation.id }, data: { revokedAt: new Date() } });
    await audit(actor.userId, 'team.invitation_revoked', merchantId, { email: invitation.email });
  }

  private static async memberRoles(actor: Actor, merchantId: string, userId: string) {
    if (userId === actor.userId) throw new ForbiddenError('You cannot change your own access');
    const rows = await prisma.userRole.findMany({ where: { ...membersOf(merchantId), userId }, include: { role: true } });
    if (rows.length === 0) throw new NotFoundError('Member not found');
    if (rows.some((r) => r.role.name === OWNER)) throw new ForbiddenError('The owner cannot be changed or removed');
    assertCanManage(actor, merchantId, ...rows.map((r) => r.role.name));
    return rows;
  }

  static async changeRole(actor: Actor, merchantId: string, userId: string, role: AssignableRole) {
    const rows = await TeamService.memberRoles(actor, merchantId, userId);
    assertCanManage(actor, merchantId, role);
    await prisma.$transaction(async (tx) => {
      const target = await tx.role.upsert({ where: { name: role }, update: {}, create: { name: role } });
      await tx.userRole.deleteMany({ where: { id: { in: rows.map((r) => r.id) } } });
      await tx.userRole.create({ data: { userId, merchantId, roleId: target.id } });
    });
    await audit(actor.userId, 'team.role_changed', merchantId, { userId, role });
  }

  static async remove(actor: Actor, merchantId: string, userId: string) {
    const rows = await TeamService.memberRoles(actor, merchantId, userId);
    await prisma.userRole.deleteMany({ where: { id: { in: rows.map((r) => r.id) } } });
    await audit(actor.userId, 'team.removed', merchantId, { userId });
  }

  /** What the invite page shows before the person accepts. */
  static async describeInvitation(token: string) {
    const invitation = await prisma.invitation.findFirst({ where: { tokenHash: hashToken(token), ...pendingWhere() } });
    if (!invitation) throw new NotFoundError('This invitation is invalid or has expired');
    const [merchant, user] = await Promise.all([
      invitation.merchantId === PLATFORM ? null : getMerchantSummary(invitation.merchantId),
      prisma.user.findFirst({ where: { email: sameEmail(invitation.email) } }),
    ]);
    return {
      email: invitation.email,
      role: invitation.role,
      merchantName: merchant?.name ?? null,
      expiresAt: invitation.expiresAt,
      hasAccount: Boolean(user),
    };
  }

  /**
   * Joins the team. An existing account proves itself with its password; a new
   * one is created with the password given. The invitation is claimed in the
   * same transaction, so a link works once.
   */
  static async accept(token: string, password: string) {
    const tokenHash = hashToken(token);
    const invitation = await prisma.invitation.findFirst({ where: { tokenHash, ...pendingWhere() } });
    if (!invitation) throw new NotFoundError('This invitation is invalid or has expired');

    const existing = await prisma.user.findFirst({ where: { email: sameEmail(invitation.email) }, include: { credentials: true } });
    if (existing) {
      if (invitation.merchantId === PLATFORM) throw new ForbiddenError('This email already has an account');
      if (existing.status !== 'ACTIVE' || !existing.credentials) throw new ForbiddenError('This account cannot sign in');
      if (!(await comparePassword(password, existing.credentials.passwordHash))) {
        throw new WrongPasswordError('Wrong password for this account');
      }
    }
    const passwordHash = existing ? null : await hashPassword(password);

    const userId = await prisma.$transaction(async (tx) => {
      const claimed = await tx.invitation.updateMany({
        where: { id: invitation.id, ...pendingWhere() },
        data: { acceptedAt: new Date() },
      });
      if (claimed.count === 0) throw new NotFoundError('This invitation is invalid or has expired');

      const user =
        existing ??
        (await tx.user.create({
          data: { email: invitation.email, credentials: { create: { passwordHash: passwordHash! } } },
        }));
      const role = await tx.role.upsert({ where: { name: invitation.role }, update: {}, create: { name: invitation.role } });
      const merchantId = invitation.merchantId === PLATFORM ? null : invitation.merchantId;
      const already = await tx.userRole.findFirst({ where: { userId: user.id, merchantId } });
      if (!already) await tx.userRole.create({ data: { userId: user.id, roleId: role.id, merchantId } });
      return user.id;
    });

    await audit(userId, 'team.joined', invitation.merchantId, { email: invitation.email, role: invitation.role });
    return { email: invitation.email };
  }
}
