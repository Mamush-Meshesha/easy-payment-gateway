import { baseApi } from './baseApi';

/** One email or SMS the platform sent on the merchant's behalf. */
export interface NotificationLog {
  id: string;
  channel: 'EMAIL' | 'SMS';
  recipient: string;
  subject: string | null;
  /** PENDING, DELIVERING, SENT, RETRY_WAIT, DEAD_LETTER or CANCELLED. */
  status: string;
  error: string | null;
  createdAt: string;
}

export interface NotificationPage {
  data: NotificationLog[];
  total: number;
  page: number;
  limit: number;
  totalPages: number;
}

export const notificationApi = baseApi.injectEndpoints({
  endpoints: (builder) => ({
    getNotifications: builder.query<NotificationPage, { limit: number; offset: number }>({
      query: (params) => ({ url: '/dashboard/notifications', params }),
    }),
  }),
});

export const { useGetNotificationsQuery } = notificationApi;
