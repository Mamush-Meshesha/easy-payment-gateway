import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { DataTable, DateTime, Money, PageHeader, StatusBadge } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { disputeReason } from '@/lib/disputes';
import { useGetDisputesQuery, type Dispute } from '@/services/api/disputeApi';
import { RespondBy } from './disputes/RespondBy';

const PAGE_SIZE = 25;

const columns: ColumnDef<Dispute>[] = [
  { accessorKey: 'amount', header: 'Amount', cell: ({ row }) => <Money amount={row.original.amount} currency={row.original.currency} className="font-medium" /> },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  { accessorKey: 'reason', header: 'Reason', cell: ({ row }) => disputeReason(row.original.reason).label, meta: { hideOnMobile: true } },
  { accessorKey: 'dueBy', header: 'Respond by', cell: ({ row }) => <RespondBy dispute={row.original} /> },
  { accessorKey: 'createdAt', header: 'Opened', cell: ({ row }) => <DateTime value={row.original.createdAt} />, meta: { hideOnMobile: true } },
];

export default function DisputesList() {
  const navigate = useNavigate();
  const isAdmin = useLocation().pathname.startsWith('/admin');
  const { isTest } = useSession();
  const [page, setPage] = useState(1);
  const { data, isLoading, isFetching, error, refetch } = useGetDisputesQuery({ page, limit: PAGE_SIZE });

  return (
    <>
      <PageHeader
        title="Disputes"
        description="Chargebacks raised by payers’ banks. Disputed funds are held until the dispute is decided."
      />
      <DataTable
        columns={columns}
        data={data?.data}
        loading={isLoading || (isFetching && !data)}
        error={error}
        onRetry={refetch}
        getRowId={(d) => d.id}
        onRowClick={isAdmin ? undefined : (d) => navigate(`/dashboard/disputes/${d.id}`)}
        pagination={{ page, pageCount: data?.totalPages || 1, total: data?.total, onPageChange: setPage }}
        empty={{
          title: 'No disputes',
          description: isTest ? 'Disputes exist only for live payments. Turn off test mode to see them.' : 'Good news: no payer has disputed a payment.',
        }}
      />
    </>
  );
}
