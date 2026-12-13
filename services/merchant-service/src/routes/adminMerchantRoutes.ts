import { Router, type Request, type Response } from 'express';
import { authenticateJWT, requireRole } from '@payment-gateway/shared-auth';
import { kycFail } from '../controllers/kycController';
import { MerchantAdminService } from '../services/merchant-admin.service';

const router = Router();
const adminOnly = [authenticateJWT as any, requireRole(['SUPER_ADMIN']) as any];
const str = (v: unknown) => (typeof v === 'string' && v ? v : undefined);

router.get('/', ...adminOnly, async (req: Request, res: Response) => {
  try {
    res.json(
      await MerchantAdminService.list({
        status: str(req.query.status),
        q: str(req.query.q),
        page: Number(req.query.page) || 1,
        limit: Number(req.query.limit) || 25,
      }),
    );
  } catch (err) {
    kycFail(res, err);
  }
});

router.get('/:id', ...adminOnly, async (req: Request, res: Response) => {
  try {
    res.json(await MerchantAdminService.get(String(req.params.id)));
  } catch (err) {
    kycFail(res, err);
  }
});

// Body: { status: 'ACTIVE' | 'SUSPENDED', reason }
router.post('/:id/status', ...adminOnly, async (req: Request, res: Response) => {
  try {
    const actorId = (req as any).user?.userId;
    res.json(await MerchantAdminService.changeStatus(String(req.params.id), String(req.body?.status ?? ''), req.body?.reason, actorId));
  } catch (err) {
    kycFail(res, err);
  }
});

export default router;
