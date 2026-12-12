import type { ColumnDef } from '@tanstack/react-table';
import { X } from 'lucide-react';
import { useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { DataTable, DateTime, Money, PageHeader, StatusBadge } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { useGetRefundsQuery, type Refund } from '@/services/api/refundApi';

const PAGE_SIZE = 25;

const columns: ColumnDef<Refund>[] = [
  { accessorKey: 'amount', header: 'Amount', cell: ({ row }) => <Money amount={row.original.amount} currency={row.original.currency} className="font-medium" /> },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  {
    accessorKey: 'reason',
    header: 'Reason',
    cell: ({ row }) => <span className="line-clamp-1 max-w-xs text-muted-foreground">{row.original.reason || '—'}</span>,
    meta: { hideOnMobile: true },
  },
  {
    accessorKey: 'paymentId',
    header: 'Payment',
    cell: ({ row }) => <span className="font-mono text-xs">{row.original.paymentId.slice(0, 8)}…</span>,
    meta: { hideOnMobile: true },
  },
  { accessorKey: 'createdAt', header: 'Requested', cell: ({ row }) => <DateTime value={row.original.createdAt} /> },
];

export default function RefundsList() {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const isAdmin = useLocation().pathname.startsWith('/admin');
  const { isTest } = useSession();
  const paymentId = params.get('paymentId') ?? undefined;
  // Paging belongs to one filter: a new filter starts at page 1.
  const [paging, setPaging] = useState({ key: paymentId, page: 1 });
  const page = paging.key === paymentId ? paging.page : 1;

  const { data, isLoading, isFetching, error, refetch } = useGetRefundsQuery({ page, limit: PAGE_SIZE, paymentId });

  return (
    <>
      <PageHeader
        title="Refunds"
        description="Money returned to payers, newest first. “Unknown” means the provider has not confirmed the refund yet."
      />

      {paymentId && (
        <div className="mb-4 flex flex-wrap items-center gap-2 text-sm">
          <span className="text-muted-foreground">For payment</span>
          <span className="font-mono text-xs">{paymentId}</span>
          <Button variant="ghost" size="sm" onClick={() => setParams({}, { replace: true })}>
            <X /> Show all
          </Button>
        </div>
      )}

      <DataTable
        columns={columns}
        data={data?.data}
        loading={isLoading || (isFetching && !data)}
        error={error}
        onRetry={refetch}
        getRowId={(r) => r.id}
        onRowClick={isAdmin ? undefined : (r) => navigate(`/dashboard/payments/${r.paymentId}`)}
        pagination={{ page, pageCount: data?.totalPages || 1, total: data?.total, onPageChange: (p) => setPaging({ key: paymentId, page: p }) }}
        empty={{
          title: 'No refunds yet',
          description: isTest ? 'Refund a test payment from its detail page to see it here.' : 'Refunds you make from a payment’s page show up here.',
        }}
      />
    </>
  );
}
