import { Bell, Mail, MessageSquare } from 'lucide-react';
import { Link } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { DateTime } from '@/components/patterns/DateTime';
import { StatusBadge } from '@/components/patterns/StatusBadge';
import { Skeleton } from '@/components/ui/skeleton';
import { useGetNotificationsQuery } from '@/services/api/notificationApi';

const RECENT_COUNT = 5;

/** Latest emails/SMS sent to this merchant, from the notifications API. */
export function NotificationsMenu() {
  const { data, isLoading, isError } = useGetNotificationsQuery({ limit: RECENT_COUNT, offset: 0 });
  const items = data?.data ?? [];
  const failed = items.filter((n) => n.status === 'DEAD_LETTER').length;

  return (
    <Popover>
      <PopoverTrigger render={<Button variant="ghost" size="icon" className="relative" aria-label={failed ? `Notifications, ${failed} failed` : 'Notifications'} />}>
        <Bell />
        {failed > 0 && <span className="absolute top-1.5 right-1.5 size-2 rounded-full bg-destructive ring-2 ring-background" aria-hidden />}
      </PopoverTrigger>
      <PopoverContent align="end" className="w-80 p-0">
        <div className="flex items-center justify-between border-b px-4 py-2.5">
          <p className="text-sm font-medium">Notifications</p>
          <Link to="/dashboard/notifications" className="text-xs font-medium text-primary hover:underline">
            View all
          </Link>
        </div>
        <ul className="max-h-80 divide-y overflow-y-auto">
          {isLoading &&
            Array.from({ length: 3 }, (_, i) => (
              <li key={i} className="space-y-1.5 px-4 py-3">
                <Skeleton className="h-3.5 w-3/4" />
                <Skeleton className="h-3 w-1/3" />
              </li>
            ))}
          {isError && <li className="px-4 py-6 text-center text-sm text-muted-foreground">Could not load notifications.</li>}
          {!isLoading && !isError && items.length === 0 && (
            <li className="px-4 py-6 text-center text-sm text-muted-foreground">No notifications yet.</li>
          )}
          {items.map((n) => {
            const Icon = n.channel === 'SMS' ? MessageSquare : Mail;
            return (
              <li key={n.id} className="flex gap-3 px-4 py-3">
                <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm">{n.subject || n.recipient}</p>
                  <div className="mt-1 flex items-center gap-2 text-xs text-muted-foreground">
                    <DateTime value={n.createdAt} format="relative" />
                    {n.status !== 'SENT' && <StatusBadge status={n.status} />}
                  </div>
                </div>
              </li>
            );
          })}
        </ul>
      </PopoverContent>
    </Popover>
  );
}
