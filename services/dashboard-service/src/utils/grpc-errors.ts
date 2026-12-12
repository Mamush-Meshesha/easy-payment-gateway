import type { Response } from 'express';
import * as grpc from '@grpc/grpc-js';
import { logger } from './logger';

const GRPC_TO_HTTP: Partial<Record<grpc.status, number>> = {
  [grpc.status.INVALID_ARGUMENT]: 400,
  [grpc.status.NOT_FOUND]: 404,
  [grpc.status.PERMISSION_DENIED]: 403,
  [grpc.status.ALREADY_EXISTS]: 409,
  [grpc.status.FAILED_PRECONDITION]: 422,
  [grpc.status.UNAVAILABLE]: 503,
  [grpc.status.DEADLINE_EXCEEDED]: 504,
};

/** Client errors pass their message through; server errors are logged and stay generic. */
export function replyGrpcError(res: Response, err: any, what: string) {
  const status = GRPC_TO_HTTP[err?.code as grpc.status];
  if (status && status < 500) {
    res.status(status).json({ error: err.details || err.message });
    return;
  }
  logger.error(`gRPC ${what} failed`, { error: err?.message, code: err?.code });
  res.status(status || 502).json({ error: `Could not load ${what}` });
}
