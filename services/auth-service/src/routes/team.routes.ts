import { Router } from 'express';
import { authenticateJWT, requireRole } from '@payment-gateway/shared-auth';
import { TeamController } from '../controller/team.controller';
import { validateDto } from './validation.middleware';
import { AcceptInvitationDto, ChangeRoleDto, InviteMemberDto } from '../dtos/team.dto';

const router = Router();

// Owners and admins manage the team; TeamService narrows what an admin may touch.
const TEAM_MANAGERS = ['SUPER_ADMIN', 'MERCHANT_OWNER', 'MERCHANT_ADMIN'];
const manage = [authenticateJWT as any, requireRole(TEAM_MANAGERS) as any];

router.get('/merchants/:merchantId/members', ...manage, TeamController.list);
router.post('/merchants/:merchantId/invitations', ...manage, validateDto(InviteMemberDto), TeamController.invite);
router.delete('/merchants/:merchantId/invitations/:invitationId', ...manage, TeamController.revokeInvitation);
router.patch('/merchants/:merchantId/members/:userId', ...manage, validateDto(ChangeRoleDto), TeamController.changeRole);
router.delete('/merchants/:merchantId/members/:userId', ...manage, TeamController.remove);

// Public: the link itself is the credential, and accepting needs the password.
router.get('/invitations/:token', TeamController.describeInvitation);
router.post('/invitations/accept', validateDto(AcceptInvitationDto), TeamController.accept);

export default router;
