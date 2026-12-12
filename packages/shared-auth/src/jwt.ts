import jwt from 'jsonwebtoken';
import { JwtPayload } from './types';

function getJwtSecret(): string {
  const secret = process.env.JWT_SECRET;
  if (!secret) {
    if (process.env.NODE_ENV === 'production' || process.env.NODE_ENV === 'staging') {
      throw new Error('FATAL: JWT_SECRET environment variable is strictly required in production/staging.');
    }
    return 'dev_secret_local_only';
  }
  return secret;
}

const ACCESS_EXPIRES_IN = '15m';

export const generateAccessToken = (payload: JwtPayload): string => {
  return jwt.sign(payload, getJwtSecret(), { expiresIn: ACCESS_EXPIRES_IN });
};

export const verifyToken = (token: string): JwtPayload => {
  return jwt.verify(token, getJwtSecret()) as JwtPayload;
};
