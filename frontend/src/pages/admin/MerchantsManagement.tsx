import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ANY, DataTable, DateTime, FilterBar, FilterSelect, PageHeader, StatusBadge } from '@/components/patterns';
import { useDebounced } from '@/hooks/useDebounced';
import { humanizeStatus } from '@/lib/status';
import { useGetAdminMerchantsQuery, type AdminMerchantRow } from '@/services/api/adminApi';

const PAGE_SIZE = 25;
const SEARCH_DEBOUNCE_MS = 350;
const STATUSES = ['PENDING', 'ACTIVE', 'SUSPENDED'];

const columns: ColumnDef<AdminMerchantRow>[] = [
  {
    accessorKey: 'displayName',
    header: 'Merchant',
    enableSorting: false,
    meta: { primary: true },
    cell: ({ row }) => (
      <span className="grid">
        <span className="font-medium">{row.original.displayName || row.original.legalName}</span>
        {row.original.displayName && row.original.displayName !== row.original.legalName && (
          <span className="text-xs text-muted-foreground">{row.original.legalName}</span>
        )}
      </span>
    ),
  },
  { accessorKey: 'status', header: 'Status', enableSorting: false, cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  {
    accessorKey: 'kycStatus',
    header: 'Verification',
    enableSorting: false,
    cell: ({ row }) => (row.original.kycStatus ? <StatusBadge status={row.original.kycStatus} /> : <span className="text-muted-foreground">Not started</span>),
  },
  { accessorKey: 'country', header: 'Country', enableSorting: false, meta: { hideOnMobile: true } },
  { accessorKey: 'createdAt', header: 'Joined', enableSorting: false, cell: ({ row }) => <DateTime value={row.original.createdAt} className="text-muted-foreground" />, meta: { hideOnMobile: true } },
];

export default function MerchantsManagement() {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const status = params.get('status') ?? undefined;
  const [search, setSearch] = useState(params.get('q') ?? '');
  const q = useDebounced(search.trim(), SEARCH_DEBOUNCE_MS) || undefined;

  const key = `${status}|${q}`;
  const [paging, setPaging] = useState({ key, page: 1 });
  const page = paging.key === key ? paging.page : 1;
  const { data, isFetching, isLoading, error, refetch } = useGetAdminMerchantsQuery({ status, q, page, limit: PAGE_SIZE });

  const setParam = (name: string, value: string | undefined) => {
    const next = new URLSearchParams(params);
    if (value && value !== ANY) next.set(name, value);
    else next.delete(name);
    setParams(next, { replace: true });
  };

  return (
    <>
      <PageHeader title="Merchants" description="Every business on the platform. Open one to approve, suspend or reactivate it." />
      <FilterBar
        search={search}
        onSearchChange={(v) => {
          setSearch(v);
          setParam('q', v.trim() || undefined);
        }}
        searchPlaceholder="Name or merchant ID"
        onReset={
          status || q
            ? () => {
                setSearch('');
                setParams(new URLSearchParams(), { replace: true });
              }
            : undefined
        }
      >
        <FilterSelect label="Status" value={status ?? ANY} onChange={(v) => setParam('status', v)} options={STATUSES.map((s) => ({ value: s, label: humanizeStatus(s) }))} />
      </FilterBar>
      <DataTable
        columns={columns}
        data={data?.data}
        loading={isLoading || (isFetching && !data)}
        error={error}
        onRetry={refetch}
        getRowId={(m) => m.id}
        onRowClick={(m) => navigate(`/admin/merchants/${m.id}`)}
        pagination={{ page, pageCount: data?.totalPages, total: data?.total, onPageChange: (p) => setPaging({ key, page: p }) }}
        empty={status || q ? { title: 'No merchants match', description: 'Try another name or reset the filters.' } : { title: 'No merchants yet' }}
      />
    </>
  );
}
