import { KafkaConsumer, TracedMessagePayload } from '@payment-gateway/shared-kafka';
import { PaymentStatusChangedEvent } from '@payment-gateway/event-schemas';
import { NotificationService } from '../services/notification.service';
import { logger } from '../utils/logger';

export class PaymentNotificationConsumer {
  private consumer?: KafkaConsumer;

  constructor(private readonly notificationService: NotificationService) {
    const brokers = process.env.KAFKA_BROKERS?.split(',');
    if (!brokers || brokers.length === 0 || !process.env.KAFKA_BROKERS) {
      logger.warn('KAFKA_BROKERS environment variable is not configured. PaymentNotificationConsumer disabled.');
      return;
    }

    this.consumer = new KafkaConsumer(
      'notification-service',
      brokers,
      'notification-service-payment-group'
    );
  }

  async start(): Promise<void> {
    if (!this.consumer) {
      logger.warn('PaymentNotificationConsumer is not active (Kafka disabled)');
      return;
    }
    await this.consumer.connect();
    await this.consumer.subscribe('payment.events');

    await this.consumer.start<PaymentStatusChangedEvent>(
      async (msg: TracedMessagePayload<PaymentStatusChangedEvent>) => {
        const event = msg.payload;

        // Events about the payout carry their own type; only status changes are mailed here.
        if ((event as { eventType?: string }).eventType) {
          return;
        }
        if (event.status !== 'SUCCEEDED' && event.status !== 'FAILED') {
          return;
        }
        // A failed refund also says FAILED; it is no payment and has no merchant to mail.
        if ('refundId' in event || !event.paymentId || !event.merchantId) {
          logger.warn('Skipping event that is not a payment status change', { offset: msg.originalMessage.message.offset, status: event.status });
          return;
        }

        const templateId = event.status === 'SUCCEEDED' ? 'payment.succeeded' : 'payment.failed';
        const eventId = `${event.paymentId}:${event.status}`;
        const recipientEmail = process.env.NOTIFICATION_FALLBACK_EMAIL || 'merchant@example.com';
        const deliveryKey = `${eventId}:EMAIL:${recipientEmail}`;

        try {
          await this.notificationService.createNotification({
            eventId,
            deliveryKey,
            merchantId: event.merchantId,
            recipientEmail,
            channel: 'EMAIL',
            templateId,
            subject: event.status === 'SUCCEEDED' ? 'Payment Successful' : 'Payment Failed',
            payload: {
              paymentId: event.paymentId,
              amount: event.amount,
              currency: event.currency,
              reason: event.status === 'FAILED' ? 'Payment declined' : undefined,
            },
          });
        } catch (err: any) {
          logger.error('Failed to create notification record in DB', {
            eventId,
            paymentId: event.paymentId,
            error: err.message,
            traceId: msg.traceHeaders.traceparent,
          });
          // Rethrow ONLY database errors. Duplicate deliveryKey is handled internally.
          throw err;
        }
      }
    );

    logger.info('PaymentNotificationConsumer started');
  }

  async stop(): Promise<void> {
    await this.consumer?.disconnect();
  }
}
