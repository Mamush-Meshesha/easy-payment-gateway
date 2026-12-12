import { Request, Response } from 'express';
import { MerchantService } from '../services/merchant.service';
import { ApiKeyService } from '../services/apikey.service';
import { WebhookService } from '../services/webhook.service';
import { FieldEncryptionError } from '../services/field-encryption';
import { PayoutDestinationError, PayoutDestinationService } from '../services/payout-destination.service';
import { ConflictError, NotFoundError } from '../services/errors';
import { NotVerifiedError } from '../services/kyc.service';

export class MerchantController {
  static async createMerchant(req: Request, res: Response) {
    try {
      const merchant = await MerchantService.createMerchant(req.body);
      res.status(201).json(merchant);
    } catch (err: any) {
      res.status(400).json({ error: err.message });
    }
  }

  static async getMerchant(req: Request, res: Response) {
    try {
      const merchant = await MerchantService.getMerchant(req.params.merchantId as string);
      if (!merchant) return res.status(404).json({ error: 'Merchant not found' });
      res.status(200).json(merchant);
    } catch (err: any) {
      res.status(400).json({ error: err.message });
    }
  }

  static async updateProfile(req: Request, res: Response) {
    const displayName = String(req.body.displayName ?? '').trim();
    if (displayName.length < 2) {
      return res.status(400).json({ error: 'Display name must be at least 2 characters' });
    }
    try {
      res.status(200).json(await MerchantService.updateDisplayName(req.params.merchantId as string, displayName));
    } catch (err: any) {
      if (err instanceof NotFoundError) return res.status(404).json({ error: err.message });
      res.status(500).json({ error: 'internal_error' });
    }
  }

  static async getApiKeys(req: Request, res: Response) {
    try {
      res.status(200).json(await ApiKeyService.listKeys(req.params.merchantId as string));
    } catch {
      res.status(500).json({ error: 'internal_error' });
    }
  }

  static async getWebhooks(req: Request, res: Response) {
    try {
      res.status(200).json(await WebhookService.listWebhooks(req.params.merchantId as string));
    } catch {
      res.status(500).json({ error: 'internal_error' });
    }
  }

  static async deleteWebhook(req: Request, res: Response) {
    try {
      await WebhookService.deleteWebhook(req.params.merchantId as string, req.params.webhookId as string);
      res.status(204).end();
    } catch (err: any) {
      if (err instanceof NotFoundError) return res.status(404).json({ error: err.message });
      res.status(500).json({ error: 'internal_error' });
    }
  }

  static async generateApiKey(req: Request, res: Response) {
    try {
      const apiKey = await ApiKeyService.generateKey(req.params.merchantId as string, req.body);
      res.status(201).json(apiKey);
    } catch (err: any) {
      if (err instanceof NotVerifiedError) return res.status(403).json({ error: err.message, code: 'kyc_required' });
      res.status(400).json({ error: err.message });
    }
  }

  static async revokeApiKey(req: Request, res: Response) {
    try {
      await ApiKeyService.revokeKey(req.params.keyId as string, req.params.merchantId as string);
      res.status(200).json({ message: 'Key revoked' });
    } catch (err: any) {
      if (err instanceof NotFoundError) return res.status(404).json({ error: err.message });
      res.status(500).json({ error: 'internal_error' });
    }
  }

  static async configureWebhook(req: Request, res: Response) {
    try {
      const config = await WebhookService.createWebhookConfig(req.params.merchantId as string, req.body);
      res.status(201).json(config);
    } catch (err: any) {
      if (err instanceof ConflictError) return res.status(409).json({ error: err.message });
      if (err instanceof NotVerifiedError) return res.status(403).json({ error: err.message, code: 'kyc_required' });
      res.status(400).json({ error: err.message });
    }
  }

  static async getPaymentMethods(req: Request, res: Response) {
    try {
      const methods = await MerchantService.getPaymentMethods(req.params.merchantId as string);
      res.status(200).json(methods);
    } catch (err: any) {
      res.status(400).json({ error: err.message });
    }
  }

  static async togglePaymentMethod(req: Request, res: Response) {
    try {
      const { isEnabled } = req.body ?? {};
      if (typeof isEnabled !== 'boolean') {
        res.status(400).json({ error: 'isEnabled must be true or false' });
        return;
      }
      const methods = await MerchantService.togglePaymentMethod(
        req.params.merchantId as string,
        req.params.methodCode as string,
        isEnabled
      );
      res.status(200).json(methods);
    } catch (err: any) {
      if (err instanceof NotFoundError) {
        res.status(404).json({ error: err.message });
        return;
      }
      res.status(400).json({ error: err.message });
    }
  }

  static async getPayoutDestinations(req: Request, res: Response) {
    try {
      res.status(200).json(await PayoutDestinationService.list(req.params.merchantId as string));
    } catch (err: any) {
      res.status(500).json({ error: 'internal_error' });
    }
  }

  static async setPayoutDestination(req: Request, res: Response) {
    try {
      const user = (req as any).user;
      const dest = await PayoutDestinationService.set(
        req.params.merchantId as string,
        req.params.currency as string,
        req.body || {},
        user?.userId || 'unknown',
      );
      res.status(200).json(dest);
    } catch (err: any) {
      if (err instanceof PayoutDestinationError) return res.status(400).json({ error: err.message });
      if (err instanceof FieldEncryptionError) return res.status(503).json({ error: 'Bank accounts cannot be saved right now' });
      res.status(500).json({ error: 'internal_error' });
    }
  }
}
