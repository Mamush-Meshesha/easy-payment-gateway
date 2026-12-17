import './instrumentation';
import 'reflect-metadata';
import express from 'express';
import { metricsMiddleware, metricsEndpoint } from '@payment-gateway/shared-observability';
import helmet from 'helmet';
import cors from 'cors';
import merchantRoutes from './routes/merchant.routes';
import { kycRoutes } from './routes/kycRoutes';
import { adminKycRoutes } from './routes/adminKycRoutes';
import adminMerchantRoutes from './routes/adminMerchantRoutes';
import { errorHandler } from './middlewares/errorHandler.middleware';
import { logger } from './utils/logger';
import { OutboxPublisher } from './outbox/publisher';
import { startGrpcServer } from './grpc/merchant.server';
import { prisma } from './dal/prisma';
import { loadWebhookEncryptionKey, migratePlaintextWebhookSecrets } from './utils/webhook-secret-crypto';

const app = express();

app.use(helmet());
app.use(cors());
app.use(express.json());

import { apiVersioningMiddleware } from './middleware/versioning';
import { apiTransformerMiddleware } from './middleware/transformer';

// Observability Metrics
app.use(metricsMiddleware());
app.get('/metrics', metricsEndpoint);

// Health Checks
app.get('/health', (req, res) => res.json({ status: 'ok' }));
app.get('/api/v1/merchants/health', (req, res) => res.json({ status: 'ok' }));

// API Versioning Interceptor
app.use(apiVersioningMiddleware);
app.use(apiTransformerMiddleware);

// Routes
app.use('/api/v1/merchants', kycRoutes);
app.use('/api/v1/merchants', merchantRoutes);
app.use('/api/v1/admin/kyc', adminKycRoutes);
app.use('/api/v1/admin/merchants', adminMerchantRoutes);

// Error Handling
app.use(errorHandler);

const PORT = process.env.SERVICE_PORT || process.env.PORT || 3002;

if (process.env.NODE_ENV !== 'test') {
  // Fail fast if webhook secret encryption key is missing/invalid.
  loadWebhookEncryptionKey();

  const outboxPublisher = new OutboxPublisher();

  app.listen(PORT, async () => {
    logger.info(`Merchant service listening on port ${PORT}`);
    try {
      const result = await migratePlaintextWebhookSecrets(prisma);
      if (result.migrated > 0) {
        logger.info('Encrypted legacy plaintext webhook secrets at rest', result);
      }
    } catch (err) {
      logger.error('Fatal: failed to encrypt legacy webhook secrets on startup', err);
      process.exit(1);
    }

    await outboxPublisher.start().catch(err => {
      logger.error('Failed to start Outbox Publisher:', err);
    });
    logger.info('Outbox publisher started');
    
    // Start mTLS gRPC Server
    startGrpcServer();
  });
}

export default app;
