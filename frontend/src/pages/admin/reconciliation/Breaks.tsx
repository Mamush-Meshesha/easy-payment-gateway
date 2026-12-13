import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ANY, DataTable, DateTime, FilterBar, FilterSelect, Money, PageHeader, StatusBadge } from '@/components/patterns';
import { usePartnerName } from '@/hooks/usePartnerName';
import { useSession } from '@/hooks/useSession';
import { BREAK_KINDS, BREAK_STATUS, breakLabel, resolutionLabel } from '@/lib/reconciliation';
import { useGetBreaksQuery, type ReconBreak } from '@/services/api/reconciliationApi';
import { Actor } from '../compliance/shared';
import { ReconciliationTabs } from './shared';

const PAGE_SIZE = 25;
const WAITING = 'WAITING';
const STATUSES = [{ value: WAITING, label: 'Not closed' }, ...Object.entries(BREAK_STATUS).map(([value, s]) => ({ value, label: s.label }))];
const KINDS = Object.entries(BREAK_KINDS).map(([value, k]) => ({ value, label: k.label }));
const only = (v: string) => (v === ANY ? undefined : v);

/** Differences between what we recorded and what the partners' statements say. */
export default function Breaks() {
  const { environment, isTest } = useSession();
  const navigate = useNavigate();
  const partner = usePartnerName();
  const [status, setStatus] = useState(WAITING);
  const [kind, setKind] = useState(ANY);
  const [paging, setPaging] = useState({ key: '', page: 1 });
  const key = `${environment}:${status}:${kind}`;
  const page = paging.key === key ? paging.page : 1;
  const { data, isLoading, error, refetch } = useGetBreaksQuery({ environment, status: only(status), kind: only(kind), limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE });

  const columns: ColumnDef<ReconBreak>[] = [
    {
      accessorKey: 'kind',
      header: 'Break',
      enableSorting: false,
      meta: { primary: true },
      cell: ({ row: { original: b } }) => (
        <span className="grid max-w-96 whitespace-normal">
          <span className="font-medium">{breakLabel(b.kind)}</span>
          <span className="text-xs text-muted-foreground">
            {partner(b.partner)}
            {b.reference && <span className="break-all"> · {b.reference}</span>}
          </span>
        </span>
      ),
    },
    { accessorKey: 'ourAmount', header: 'Here', enableSorting: false, cell: ({ row: { original: b } }) => (b.ourAmount ? <Money amount={b.ourAmount} currency={b.currency} /> : '—') },
    { accessorKey: 'theirAmount', header: 'Partner', enableSorting: false, cell: ({ row: { original: b } }) => (b.theirAmount ? <Money amount={b.theirAmount} currency={b.currency} /> : '—') },
    {
      accessorKey: 'status',
      header: 'Status',
      enableSorting: false,
      cell: ({ row: { original: b } }) => (
        <span className="grid justify-items-start gap-1">
          <StatusBadge status={BREAK_STATUS[b.status]?.label ?? b.status} tone={BREAK_STATUS[b.status]?.tone} />
          {b.resolution && <span className="text-xs text-muted-foreground">{resolutionLabel(b.resolution)}</span>}
        </span>
      ),
    },
    { id: 'assignee', header: 'With', enableSorting: false, meta: { hideOnMobile: true }, cell: ({ row }) => (row.original.assigneeId ? <Actor id={row.original.assigneeId} /> : 'Nobody') },
    { accessorKey: 'createdAt', header: 'Since', enableSorting: false, cell: ({ row }) => <DateTime value={row.original.createdAt} className="text-sm" /> },
  ];

  return (
    <>
      <PageHeader title="Reconciliation" description={`${isTest ? 'Test' : 'Live'} money that our records and the partners' statements do not agree on. The oldest comes first.`} />
      <ReconciliationTabs current="breaks" />
      <FilterBar>
        <FilterSelect label="Status" value={status} onChange={setStatus} options={STATUSES} anyLabel="All breaks" />
        <FilterSelect label="Kind" value={kind} onChange={setKind} options={KINDS} />
      </FilterBar>
      <DataTable
        columns={columns}
        data={data?.data}
        loading={isLoading}
        error={error}
        onRetry={refetch}
        getRowId={(b) => b.id}
        onRowClick={(b) => navigate(`/admin/reconciliation/breaks/${b.id}`)}
        pagination={{ page, pageCount: data && Math.ceil(data.total / PAGE_SIZE), total: data?.total, onPageChange: (p) => setPaging({ key, page: p }) }}
        empty={{ title: 'Nothing to explain', description: 'A break opens when a statement and our records do not agree.' }}
      />
    </>
  );
}
