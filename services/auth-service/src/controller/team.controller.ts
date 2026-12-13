import { Request, Response } from 'express';
import {
  ConflictError,
  ForbiddenError,
  NotFoundError,
  TeamService,
  WrongPasswordError,
} from '../services/team.service';

function fail(res: Response, err: unknown) {
  if (err instanceof NotFoundError) return res.status(404).json({ error: err.message });
  if (err instanceof ConflictError) return res.status(409).json({ error: err.message });
  if (err instanceof ForbiddenError) return res.status(403).json({ error: err.message });
  if (err instanceof WrongPasswordError) return res.status(401).json({ error: err.message });
  console.error('team request failed', err);
  return res.status(500).json({ error: 'internal_error' });
}

const actor = (req: Request) => ({ userId: req.user!.userId, roles: req.user!.roles ?? [] });
const merchantId = (req: Request) => req.params.merchantId as string;

export class TeamController {
  static async list(req: Request, res: Response) {
    try {
      res.json(await TeamService.list(actor(req), merchantId(req)));
    } catch (err) {
      fail(res, err);
    }
  }

  static async invite(req: Request, res: Response) {
    try {
      res.status(201).json(await TeamService.invite(actor(req), merchantId(req), req.body.email, req.body.role));
    } catch (err) {
      fail(res, err);
    }
  }

  static async revokeInvitation(req: Request, res: Response) {
    try {
      await TeamService.revokeInvitation(actor(req), merchantId(req), req.params.invitationId as string);
      res.status(204).end();
    } catch (err) {
      fail(res, err);
    }
  }

  static async changeRole(req: Request, res: Response) {
    try {
      await TeamService.changeRole(actor(req), merchantId(req), req.params.userId as string, req.body.role);
      res.status(204).end();
    } catch (err) {
      fail(res, err);
    }
  }

  static async remove(req: Request, res: Response) {
    try {
      await TeamService.remove(actor(req), merchantId(req), req.params.userId as string);
      res.status(204).end();
    } catch (err) {
      fail(res, err);
    }
  }

  static async describeInvitation(req: Request, res: Response) {
    try {
      res.json(await TeamService.describeInvitation(req.params.token as string));
    } catch (err) {
      fail(res, err);
    }
  }

  static async accept(req: Request, res: Response) {
    try {
      res.json(await TeamService.accept(req.body.token, req.body.password));
    } catch (err) {
      fail(res, err);
    }
  }
}
