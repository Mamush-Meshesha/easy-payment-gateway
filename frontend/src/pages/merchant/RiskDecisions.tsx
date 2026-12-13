import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { DataTable, DateTime, Money, PageHeader, StatCard, StatusBadge } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { formatNumber } from '@/lib/format';
import { RISK_ACTIONS } from '@/lib/risk';
import { useGetRiskDecisionsQuery, type RiskDecision } from '@/services/api/riskApi';

const PAGE_SIZE = 25;

const columns: ColumnDef<RiskDecision>[] = [
  { accessorKey: 'amount', header: 'Amount', cell: ({ row }) => <Money amount={row.original.amount} currency={row.original.currency} className="font-medium" /> },
  { accessorKey: 'action', header: 'Decision', cell: ({ row }) => <StatusBadge status={row.original.action} /> },
  {
    accessorKey: 'reason',
    header: 'Why',
    cell: ({ row }) => <span className="text-muted-foreground">{row.original.reason || '—'}</span>,
    meta: { hideOnMobile: true },
  },
  { accessorKey: 'createdAt', header: 'Checked', cell: ({ row }) => <DateTime value={row.original.createdAt} /> },
];

export default function RiskDecisions() {
  const navigate = useNavigate();
  const { isTest } = useSession();
  const [page, setPage] = useState(1);
  const { data, isLoading, isFetching, error, refetch } = useGetRiskDecisionsQuery({ page, limit: PAGE_SIZE });
  const loading = isLoading || (isFetching && !data);

  return (
    <>
      <PageHeader
        title="Risk decisions"
        description={`How EasyPay’s fraud checks treated your ${isTest ? 'test' : 'live'} payments. Blocked payments were never charged.`}
      />
      <div className="mb-6 grid grid-cols-2 gap-4 lg:grid-cols-4">
        {RISK_ACTIONS.map((a) => (
          <StatCard key={a.value} label={a.past} value={formatNumber(data?.byAction[a.value] ?? 0)} loading={loading} />
        ))}
      </div>
      <DataTable
        columns={columns}
        data={data?.data}
        loading={loading}
        error={error}
        onRetry={refetch}
        getRowId={(d) => d.id}
        onRowClick={(d) => navigate(`/dashboard/payments/${d.paymentId}`)}
        pagination={{ page, pageCount: data?.totalPages || 1, total: data?.total, onPageChange: setPage }}
        empty={{ title: 'No risk decisions yet', description: 'Each payment is checked when it is created; the result shows here.' }}
      />
    </>
  );
}
