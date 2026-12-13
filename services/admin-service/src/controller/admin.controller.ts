import { Request, Response, NextFunction } from 'express';
import { checkAll } from '../health/probe';

export class AdminController {
  async systemHealth(_req: Request, res: Response, next: NextFunction): Promise<void> {
    try {
      res.set('Cache-Control', 'no-store').json(await checkAll());
    } catch (err) {
      next(err);
    }
  }
}
