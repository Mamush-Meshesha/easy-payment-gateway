import type { ColumnDef } from '@tanstack/react-table';
import { ArrowRight, Download, Globe2 } from 'lucide-react';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { ANY, CopyableText, DataTable, DateTime, FilterBar, FilterSelect, Money, PageHeader, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { useDebounced } from '@/hooks/useDebounced';
import { useSession } from '@/hooks/useSession';
import { rangeFor, RANGE_OPTIONS } from '@/lib/dates';
import { downloadFile } from '@/lib/download';
import { describeError } from '@/lib/errors';
import { SUPPORTED_CURRENCIES } from '@/lib/format';
import { PAYMENT_STATUSES, SETTLEMENT_FILTERS } from '@/lib/payments';
import { humanizeStatus } from '@/lib/status';
import { useGetPaymentsQuery, type Payment, type PaymentFilters } from '@/services/api/paymentApi';

const PAGE_SIZE = 25;
const SEARCH_DEBOUNCE_MS = 350;

const columns: ColumnDef<Payment>[] = [
  {
    accessorKey: 'amount',
    header: 'Amount',
    meta: { primary: true },
    cell: ({ row }) => {
      const p = row.original;
      return (
        <span className="inline-flex items-center gap-2">
          <Money amount={p.amount} currency={p.currency} className="font-medium" />
          {p.isCrossBorder && p.settlementCurrency && (
            <Tooltip>
              <TooltipTrigger
                render={<span className="inline-flex items-center gap-1 rounded-full bg-info/10 px-1.5 py-0.5 text-[0.7rem] font-medium text-info" />}
              >
                <Globe2 className="size-3" aria-hidden />
                <ArrowRight className="size-2.5" aria-hidden />
                {p.settlementCurrency}
              </TooltipTrigger>
              <TooltipContent>
                Cross-border{p.settlementStatus ? ` (${humanizeStatus(p.settlementStatus).toLowerCase()})` : ''}: settles as <Money amount={p.settlementAmount} currency={p.settlementCurrency} /> at {p.fxRate}
              </TooltipContent>
            </Tooltip>
          )}
        </span>
      );
    },
  },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  {
    accessorKey: 'merchantReference',
    header: 'Reference',
    cell: ({ row }) => <span className="font-mono text-xs">{row.original.merchantReference || '—'}</span>,
  },
  { accessorKey: 'method', header: 'Method', cell: ({ row }) => <span className="text-muted-foreground">{row.original.method ? humanizeStatus(row.original.method) : '—'}</span>, meta: { hideOnMobile: true } },
  {
    accessorKey: 'id',
    header: 'Payment ID',
    enableSorting: false,
    cell: ({ row }) => <CopyableText value={row.original.id} display={`${row.original.id.slice(0, 8)}…`} />,
    meta: { hideOnMobile: true },
  },
  { accessorKey: 'createdAt', header: 'Created', cell: ({ row }) => <DateTime value={row.original.createdAt} className="text-muted-foreground" /> },
];

/** URL query <-> filters, so a filtered view can be bookmarked and shared. */
function filtersFrom(params: URLSearchParams): PaymentFilters & { range: string } {
  return {
    status: params.get('status') ?? undefined,
    currency: params.get('currency') ?? undefined,
    reference: params.get('reference') ?? undefined,
    settlement: params.get('settlement') ?? undefined,
    range: params.get('range') ?? ANY,
  };
}

function toQuery(f: PaymentFilters & { range: string }): PaymentFilters {
  const { range, ...rest } = f;
  if (range === ANY) return rest;
  const { current } = rangeFor(range);
  return { ...rest, from: current.from.toISOString(), to: current.to.toISOString() };
}

export default function PaymentsList() {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const location = useLocation();
  const { isTest } = useSession();
  const isAdmin = location.pathname.startsWith('/admin');

  const filters = filtersFrom(params);
  const [search, setSearch] = useState(filters.reference ?? '');
  const debouncedSearch = useDebounced(search.trim(), SEARCH_DEBOUNCE_MS);

  // The URL follows the search box as typed; the query waits until typing stops.
  const query = useMemo(
    () => toQuery({ ...filters, reference: debouncedSearch || undefined }),
    [params, debouncedSearch], // eslint-disable-line react-hooks/exhaustive-deps
  );
  // Cursor paging: cursors[i] opens page i+1. The stack belongs to one query, so any filter change starts over.
  const queryKey = JSON.stringify(query);
  const [paging, setPaging] = useState({ key: queryKey, cursors: [''] });
  const cursors = paging.key === queryKey ? paging.cursors : [''];
  const page = cursors.length;
  const { data, isFetching, isLoading, error, refetch } = useGetPaymentsQuery({ ...query, limit: PAGE_SIZE, cursor: cursors[page - 1] || undefined });

  const setFilter = (key: string, value: string | undefined) => {
    const next = new URLSearchParams(params);
    if (value && value !== ANY) next.set(key, value);
    else next.delete(key);
    setParams(next, { replace: true });
  };

  const onSearchChange = (value: string) => {
    setSearch(value);
    setFilter('reference', value.trim() || undefined);
  };

  const active = Boolean(filters.status || filters.currency || filters.settlement || filters.reference || filters.range !== ANY);
  const [exporting, setExporting] = useState(false);

  const exportCsv = async () => {
    setExporting(true);
    try {
      const qs = new URLSearchParams(Object.entries(query).filter(([, v]) => v) as [string, string][]);
      await downloadFile(`/api/v1/dashboard/payments/export.csv?${qs}`, `payments-${isTest ? 'test' : 'live'}-${new Date().toISOString().slice(0, 10)}.csv`);
    } catch (e) {
      toast.error(describeError(e).message);
    } finally {
      setExporting(false);
    }
  };

  return (
    <>
      <PageHeader
        title="Payments"
        description={isAdmin ? 'Payments across all merchants.' : 'Every payment you have accepted, newest first.'}
        actions={
          !isAdmin && (
            <Button variant="outline" onClick={exportCsv} disabled={exporting}>
              <Download /> {exporting ? 'Exporting…' : 'Export CSV'}
            </Button>
          )
        }
      />

      <FilterBar
        search={search}
        onSearchChange={onSearchChange}
        searchPlaceholder="Payment ID or reference"
        onReset={
          active
            ? () => {
                setSearch('');
                setParams(new URLSearchParams(), { replace: true });
              }
            : undefined
        }
      >
        <FilterSelect
          label="Status"
          value={filters.status ?? ANY}
          onChange={(v) => setFilter('status', v)}
          options={PAYMENT_STATUSES.map((s) => ({ value: s, label: humanizeStatus(s) }))}
        />
        <FilterSelect
          label="Currency"
          value={filters.currency ?? ANY}
          onChange={(v) => setFilter('currency', v)}
          options={SUPPORTED_CURRENCIES.map((c) => ({ value: c, label: c }))}
        />
        <FilterSelect label="Cross-border" value={filters.settlement ?? ANY} onChange={(v) => setFilter('settlement', v)} options={SETTLEMENT_FILTERS} />
        <FilterSelect
          label="Date"
          value={filters.range}
          onChange={(v) => setFilter('range', v)}
          anyLabel="Any time"
          options={RANGE_OPTIONS.map((r) => ({ value: r.value, label: r.label }))}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.data}
        loading={isLoading || (isFetching && !data)}
        error={error}
        onRetry={refetch}
        getRowId={(p) => p.id}
        onRowClick={isAdmin ? undefined : (p) => navigate(`/dashboard/payments/${p.id}`)}
        pagination={{
          page,
          hasNext: Boolean(data?.hasMore && data.nextCursor),
          onPageChange: (p) => setPaging({ key: queryKey, cursors: p > cursors.length ? [...cursors, data!.nextCursor!] : cursors.slice(0, p) }),
        }}
        empty={
          active
            ? { title: 'No payments match these filters', description: 'Try a wider date range or reset the filters.' }
            : { title: 'No payments yet', description: isTest ? 'Payments made with your TEST API key show up here.' : 'Payments you accept show up here.' }
        }
      />
    </>
  );
}
