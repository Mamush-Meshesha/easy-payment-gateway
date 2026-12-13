import { Prisma } from '@prisma/client';
import { NotificationService, CreateNotificationCommand } from '../src/services/notification.service';

jest.mock('../src/dal/prisma', () => ({
  __esModule: true,
  default: {
    notificationLog: {
      create: jest.fn(),
      findMany: jest.fn(),
      count: jest.fn(),
    },
  },
}));

import prisma from '../src/dal/prisma';

const cmd: CreateNotificationCommand = {
  eventId: 'payment-1:SUCCEEDED',
  deliveryKey: 'payment-1:SUCCEEDED:EMAIL',
  merchantId: 'merchant-A',
  recipientEmail: 'customer@example.com',
  channel: 'EMAIL',
  templateId: 'payment.succeeded',
  subject: 'Payment Successful',
  payload: { paymentId: 'payment-1', amount: 1000, currency: 'ETB' },
};

describe('NotificationService', () => {
  const service = new NotificationService();

  beforeEach(() => jest.clearAllMocks());

  it('stores a new notification as PENDING for the worker to deliver', async () => {
    (prisma.notificationLog.create as jest.Mock).mockResolvedValue({ id: 'log-1' });

    await service.createNotification(cmd);

    expect(prisma.notificationLog.create).toHaveBeenCalledWith({
      data: expect.objectContaining({ deliveryKey: cmd.deliveryKey, merchantId: 'merchant-A', status: 'PENDING' }),
    });
  });

  it('treats a duplicate delivery key as success (idempotent replay)', async () => {
    (prisma.notificationLog.create as jest.Mock).mockRejectedValue(
      new Prisma.PrismaClientKnownRequestError('Unique constraint failed', { code: 'P2002', clientVersion: 'test' }),
    );

    await expect(service.createNotification(cmd)).resolves.toBeUndefined();
  });

  it('rethrows any other database error so the event is retried', async () => {
    (prisma.notificationLog.create as jest.Mock).mockRejectedValue(new Error('connection refused'));

    await expect(service.createNotification(cmd)).rejects.toThrow('connection refused');
  });

  it('lists only the given merchant\'s notifications, newest first', async () => {
    (prisma.notificationLog.findMany as jest.Mock).mockResolvedValue([{ id: 'log-1' }]);
    (prisma.notificationLog.count as jest.Mock).mockResolvedValue(1);

    const result = await service.getNotificationsPaginated('merchant-A', 20, 40);

    expect(result).toEqual({ data: [{ id: 'log-1' }], total: 1 });
    expect(prisma.notificationLog.findMany).toHaveBeenCalledWith({
      where: { merchantId: 'merchant-A' },
      orderBy: { createdAt: 'desc' },
      take: 20,
      skip: 40,
    });
    expect(prisma.notificationLog.count).toHaveBeenCalledWith({ where: { merchantId: 'merchant-A' } });
  });
});
