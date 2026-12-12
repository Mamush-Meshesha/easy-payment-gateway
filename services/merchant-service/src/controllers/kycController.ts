import { Request, Response } from 'express';
import { KycService, NotVerifiedError, ValidationError } from '../services/kyc.service';
import { StorageUnavailableError } from '../services/document-store';
import { ConflictError, NotFoundError } from '../services/errors';

export function kycFail(res: Response, err: unknown) {
  if (err instanceof ValidationError) return res.status(400).json({ error: err.message, problems: err.problems });
  if (err instanceof NotFoundError) return res.status(404).json({ error: err.message });
  if (err instanceof ConflictError) return res.status(409).json({ error: err.message });
  if (err instanceof NotVerifiedError) return res.status(403).json({ error: err.message, code: 'kyc_required' });
  if (err instanceof StorageUnavailableError) return res.status(503).json({ error: 'Document uploads are not available right now' });
  console.error('KYC request failed', err);
  return res.status(500).json({ error: 'internal_error' });
}

/** Sends a decrypted document inline, never cached and never sniffed by the browser. */
export function sendDocument(res: Response, file: { bytes: Buffer; contentType: string; fileName: string }) {
  res.set({
    'Content-Type': file.contentType,
    'Content-Disposition': `inline; filename="${file.fileName.replace(/[^\w.-]/g, '_')}"`,
    'Cache-Control': 'no-store',
    'X-Content-Type-Options': 'nosniff',
  });
  res.send(file.bytes);
}

const merchantId = (req: Request) => req.params.merchantId as string;

export const kycController = {
  options: (_req: Request, res: Response) => {
    res.json(KycService.options());
  },

  get: async (req: Request, res: Response) => {
    try {
      res.json(await KycService.get(merchantId(req)));
    } catch (err) {
      kycFail(res, err);
    }
  },

  saveDraft: async (req: Request, res: Response) => {
    try {
      res.json(await KycService.saveDraft(merchantId(req), req.body ?? {}));
    } catch (err) {
      kycFail(res, err);
    }
  },

  /** The body is the raw file; the type and name come in the query string. */
  uploadDocument: async (req: Request, res: Response) => {
    try {
      if (!Buffer.isBuffer(req.body)) {
        return res.status(415).json({ error: 'Upload a PDF, PNG or JPEG file' });
      }
      const documentType = String(req.query.type ?? '');
      const fileName = String(req.query.name ?? '');
      res.status(201).json(await KycService.addDocument(merchantId(req), documentType, fileName, req.get('content-type') ?? '', req.body));
    } catch (err) {
      kycFail(res, err);
    }
  },

  removeDocument: async (req: Request, res: Response) => {
    try {
      res.json(await KycService.removeDocument(merchantId(req), req.params.documentId as string));
    } catch (err) {
      kycFail(res, err);
    }
  },

  downloadDocument: async (req: Request, res: Response) => {
    try {
      sendDocument(res, await KycService.readDocument(merchantId(req), req.params.documentId as string));
    } catch (err) {
      kycFail(res, err);
    }
  },

  submit: async (req: Request, res: Response) => {
    try {
      res.json(await KycService.submit(merchantId(req)));
    } catch (err) {
      kycFail(res, err);
    }
  },
};
