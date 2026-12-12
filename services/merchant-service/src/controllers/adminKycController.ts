import { Request, Response } from 'express';
import { KycService } from '../services/kyc.service';
import { KycReviewService } from '../services/kyc-review.service';
import { kycFail, sendDocument } from './kycController';

const param = (req: Request, name: string) => String(req.params[name] ?? '');
const query = (req: Request, name: string) => (typeof req.query[name] === 'string' ? (req.query[name] as string) : undefined);
const int = (value: string | undefined, fallback: number) => {
  const n = Number.parseInt(value ?? '', 10);
  return Number.isFinite(n) ? n : fallback;
};
const actorId = (req: Request) => String((req as Request & { user?: { userId?: string } }).user?.userId ?? '');

/** Super admin only (see adminKycRoutes). Every decision records who made it. */
export const adminKycController = {
  list: async (req: Request, res: Response) => {
    try {
      res.json(await KycReviewService.list({ status: query(req, 'status'), q: query(req, 'q'), page: int(query(req, 'page'), 1), limit: int(query(req, 'limit'), 25) }));
    } catch (err) {
      kycFail(res, err);
    }
  },

  get: async (req: Request, res: Response) => {
    try {
      res.json(await KycReviewService.get(param(req, 'profileId')));
    } catch (err) {
      kycFail(res, err);
    }
  },

  approve: async (req: Request, res: Response) => {
    try {
      res.json(await KycReviewService.approve(param(req, 'profileId'), actorId(req), req.body?.tier));
    } catch (err) {
      kycFail(res, err);
    }
  },

  setTier: async (req: Request, res: Response) => {
    try {
      res.json(await KycReviewService.setTier(param(req, 'profileId'), actorId(req), req.body?.tier));
    } catch (err) {
      kycFail(res, err);
    }
  },

  reject: async (req: Request, res: Response) => {
    try {
      const reason = typeof req.body?.reason === 'string' ? req.body.reason : '';
      const ids = Array.isArray(req.body?.documentIds) ? req.body.documentIds.filter((id: unknown): id is string => typeof id === 'string') : [];
      res.json(await KycReviewService.reject(param(req, 'profileId'), reason, actorId(req), ids));
    } catch (err) {
      kycFail(res, err);
    }
  },

  /** The decrypted file, for review. */
  downloadDocument: async (req: Request, res: Response) => {
    try {
      const { merchant } = await KycReviewService.get(param(req, 'profileId'));
      sendDocument(res, await KycService.readDocument(merchant.id, param(req, 'documentId')));
    } catch (err) {
      kycFail(res, err);
    }
  },
};
