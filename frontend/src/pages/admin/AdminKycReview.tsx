import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ANY, DataTable, DateTime, FilterBar, FilterSelect, PageHeader, StatusBadge } from '@/components/patterns';
import { useDebounced } from '@/hooks/useDebounced';
import { humanizeStatus } from '@/lib/status';
import { useGetKycQueueQuery, type KycQueueRow } from '@/services/api/adminApi';

const PAGE_SIZE = 25;
const SEARCH_DEBOUNCE_MS = 350;
/** The queue opens on what needs a decision. */
const DEFAULT_STATUS = 'UNDER_REVIEW';
const STATUSES = ['UNDER_REVIEW', 'REJECTED', 'VERIFIED', 'PENDING'];

const columns: ColumnDef<KycQueueRow>[] = [
  {
    id: 'business',
    header: 'Business',
    enableSorting: false,
    meta: { primary: true },
    cell: ({ row }) => {
      const r = row.original;
      const name = r.businessName || r.merchant.displayName || r.merchant.legalName;
      return (
        <span className="grid">
          <span className="font-medium">{name}</span>
          {name !== r.merchant.legalName && <span className="text-xs text-muted-foreground">{r.merchant.legalName}</span>}
        </span>
      );
    },
  },
  { accessorKey: 'status', header: 'Status', enableSorting: false, cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  { accessorKey: 'country', header: 'Country', enableSorting: false, cell: ({ row }) => row.original.country ?? '—', meta: { hideOnMobile: true } },
  { accessorKey: 'documentCount', header: 'Documents', enableSorting: false, meta: { hideOnMobile: true } },
  {
    accessorKey: 'submittedAt',
    header: 'Submitted',
    enableSorting: false,
    cell: ({ row }) =>
      row.original.submittedAt ? <DateTime value={row.original.submittedAt} className="text-muted-foreground" /> : <span className="text-muted-foreground">Not yet</span>,
  },
];

export default function AdminKycReview() {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const selected = params.get('status') ?? DEFAULT_STATUS;
  const status = selected === ANY ? undefined : selected;
  const [search, setSearch] = useState(params.get('q') ?? '');
  const q = useDebounced(search.trim(), SEARCH_DEBOUNCE_MS) || undefined;

  const key = `${status}|${q}`;
  const [paging, setPaging] = useState({ key, page: 1 });
  const page = paging.key === key ? paging.page : 1;
  const { data, isFetching, isLoading, error, refetch } = useGetKycQueueQuery({ status, q, page, limit: PAGE_SIZE });

  const setParam = (name: string, value: string | undefined) => {
    const next = new URLSearchParams(params);
    if (value) next.set(name, value);
    else next.delete(name);
    setParams(next, { replace: true });
  };

  return (
    <>
      <PageHeader title="KYC review" description="Business verifications. Approving one makes live mode available to that merchant." />
      <FilterBar
        search={search}
        onSearchChange={(v) => {
          setSearch(v);
          setParam('q', v.trim() || undefined);
        }}
        searchPlaceholder="Business name or merchant ID"
        onReset={
          selected !== DEFAULT_STATUS || q
            ? () => {
                setSearch('');
                setParams(new URLSearchParams(), { replace: true });
              }
            : undefined
        }
      >
        <FilterSelect
          label="Status"
          value={selected}
          onChange={(v) => setParam('status', v === DEFAULT_STATUS ? undefined : v)}
          options={STATUSES.map((s) => ({ value: s, label: s === 'PENDING' ? 'Not submitted' : humanizeStatus(s) }))}
        />
      </FilterBar>
      <DataTable
        columns={columns}
        data={data?.data}
        loading={isLoading || (isFetching && !data)}
        error={error}
        onRetry={refetch}
        getRowId={(r) => r.id}
        onRowClick={(r) => navigate(`/admin/kyc/${r.id}`)}
        pagination={{ page, pageCount: data?.totalPages, total: data?.total, onPageChange: (p) => setPaging({ key, page: p }) }}
        empty={
          status === DEFAULT_STATUS && !q
            ? { title: 'Nothing waiting for review', description: 'New submissions appear here, oldest first.' }
            : { title: 'No verifications match', description: 'Try another name or reset the filters.' }
        }
      />
    </>
  );
}
