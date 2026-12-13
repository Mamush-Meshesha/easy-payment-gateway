import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ANY, DataTable, DateTime, FilterBar, FilterSelect, Money, PageHeader, StatusBadge } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { CASE_KINDS, CASE_STATUS } from '@/lib/compliance';
import { useGetComplianceCasesQuery, type ComplianceCase } from '@/services/api/complianceApi';
import { Actor, ComplianceTabs } from './shared';

const PAGE_SIZE = 25;
const WAITING = 'WAITING';
const STATUSES = [{ value: WAITING, label: 'Not decided' }, ...Object.entries(CASE_STATUS).map(([value, s]) => ({ value, label: s.label }))];

const columns: ColumnDef<ComplianceCase>[] = [
  {
    id: 'why',
    header: 'Case',
    enableSorting: false,
    meta: { primary: true },
    cell: ({ row }) => (
      <span className="grid max-w-96 whitespace-normal">
        <span className="font-medium">
          {CASE_KINDS[row.original.kind] ?? row.original.kind} · {row.original.subject === 'MERCHANT' ? 'merchant' : 'payment'}
        </span>
        <span className="text-xs text-muted-foreground">{row.original.summary}</span>
      </span>
    ),
  },
  {
    accessorKey: 'amount',
    header: 'Amount',
    enableSorting: false,
    cell: ({ row: { original: c } }) => (c.currency ? <Money amount={c.amount} currency={c.currency} /> : '—'),
  },
  {
    accessorKey: 'status',
    header: 'Status',
    enableSorting: false,
    cell: ({ row: { original: c } }) => (
      <span className="grid justify-items-start gap-1">
        <StatusBadge status={CASE_STATUS[c.status]?.label ?? c.status} tone={CASE_STATUS[c.status]?.tone} />
        {c.held && !c.closedAt && <span className="text-xs text-muted-foreground">The payer waits</span>}
      </span>
    ),
  },
  { id: 'assignee', header: 'With', enableSorting: false, meta: { hideOnMobile: true }, cell: ({ row }) => (row.original.assigneeId ? <Actor id={row.original.assigneeId} /> : 'Nobody') },
  { accessorKey: 'createdAt', header: 'Since', enableSorting: false, cell: ({ row }) => <DateTime value={row.original.createdAt} className="text-sm" /> },
];

/** What screening and monitoring found and a person has to decide. */
export default function Cases() {
  const { environment, isTest } = useSession();
  const navigate = useNavigate();
  const [status, setStatus] = useState(WAITING);
  const [paging, setPaging] = useState({ key: '', page: 1 });
  const key = `${environment}:${status}`;
  const page = paging.key === key ? paging.page : 1;
  const { data, isLoading, error, refetch } = useGetComplianceCasesQuery({ environment, status: status === ANY ? undefined : status, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE });

  return (
    <>
      <PageHeader title="Compliance" description={`${isTest ? 'Test' : 'Live'} payments and merchants that a list or a rule stopped. A held payment is collected only after it is released.`} />
      <ComplianceTabs current="cases" />
      <FilterBar>
        <FilterSelect label="Status" value={status} onChange={setStatus} options={STATUSES} anyLabel="All cases" />
      </FilterBar>
      <DataTable
        columns={columns}
        data={data?.data}
        loading={isLoading}
        error={error}
        onRetry={refetch}
        getRowId={(c) => c.id}
        onRowClick={(c) => navigate(`/admin/compliance/cases/${c.id}`)}
        pagination={{ page, pageCount: data && Math.ceil(data.total / PAGE_SIZE), total: data?.total, onPageChange: (p) => setPaging({ key, page: p }) }}
        empty={{ title: 'Nothing to decide', description: 'A case opens when a name is like one on a list, or when payments look unusual.' }}
      />
    </>
  );
}
