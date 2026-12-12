import type { ColumnDef } from '@tanstack/react-table';
import { Mail, MessageSquare } from 'lucide-react';
import { useState } from 'react';
import { DataTable, DateTime, PageHeader, StatusBadge } from '@/components/patterns';
import { useGetNotificationsQuery, type NotificationLog } from '@/services/api/notificationApi';

const PAGE_SIZE = 25;

const columns: ColumnDef<NotificationLog>[] = [
  {
    accessorKey: 'subject',
    header: 'Message',
    enableSorting: false,
    meta: { primary: true },
    cell: ({ row }) => {
      const n = row.original;
      const Icon = n.channel === 'SMS' ? MessageSquare : Mail;
      return (
        <span className="flex items-start gap-2">
          <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-label={n.channel === 'SMS' ? 'SMS' : 'Email'} />
          <span className="grid gap-0.5">
            <span className="font-medium">{n.subject || (n.channel === 'SMS' ? 'Text message' : 'Email')}</span>
            {n.error && <span className="text-xs text-destructive">{n.error}</span>}
          </span>
        </span>
      );
    },
  },
  { accessorKey: 'recipient', header: 'Sent to', enableSorting: false, cell: ({ row }) => <span className="break-all">{row.original.recipient}</span> },
  { accessorKey: 'status', header: 'Status', enableSorting: false, cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  {
    accessorKey: 'createdAt',
    header: 'Date',
    enableSorting: false,
    cell: ({ row }) => <DateTime value={row.original.createdAt} className="text-muted-foreground" />,
  },
];

export default function NotificationsList() {
  const [page, setPage] = useState(1);
  const { data, isFetching, isLoading, error, refetch } = useGetNotificationsQuery({ limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE });

  return (
    <>
      <PageHeader title="Notifications" description="Emails and text messages we sent for your business, newest first." />
      <DataTable
        columns={columns}
        data={data?.data}
        loading={isLoading || (isFetching && !data)}
        error={error}
        onRetry={refetch}
        getRowId={(n) => n.id}
        pagination={{ page, pageCount: data?.totalPages, total: data?.total, onPageChange: setPage }}
        empty={{ title: 'Nothing sent yet', description: 'Payment receipts and alerts we send for you show up here.' }}
      />
    </>
  );
}
