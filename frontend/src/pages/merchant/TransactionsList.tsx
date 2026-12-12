import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ANY, CopyableText, DataTable, DateTime, FilterBar, FilterSelect, Money, PageHeader } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { SUPPORTED_CURRENCIES } from '@/lib/format';
import { balanceLabel, entryLabel, PAYMENT_REFERENCE_TYPES, useGetLedgerEntriesQuery, type LedgerEntry } from '@/services/api/ledgerApi';

const PAGE_SIZE = 25;

const columns: ColumnDef<LedgerEntry>[] = [
  {
    accessorKey: 'type',
    header: 'Entry',
    enableSorting: false,
    meta: { primary: true },
    cell: ({ row }) => <span className="font-medium">{entryLabel(row.original.type)}</span>,
  },
  {
    id: 'changes',
    header: 'Balance change',
    enableSorting: false,
    cell: ({ row }) => {
      const { changes, currency } = row.original;
      if (changes.length === 0) return <span className="text-muted-foreground">—</span>;
      return (
        <ul className="grid gap-1 sm:gap-0.5">
          {changes.map((c) => (
            <li key={c.accountGroup} className="flex flex-col sm:flex-row sm:items-baseline sm:gap-2">
              <span className="text-xs text-muted-foreground sm:w-16 sm:shrink-0">{balanceLabel(c.accountGroup)}</span>
              <Money amount={c.amount} currency={currency} signed />
            </li>
          ))}
        </ul>
      );
    },
  },
  {
    accessorKey: 'referenceId',
    header: 'Reference',
    enableSorting: false,
    cell: ({ row }) => <CopyableText value={row.original.referenceId} display={`${row.original.referenceId.slice(0, 8)}…`} />,
    meta: { hideOnMobile: true },
  },
  {
    accessorKey: 'amount',
    header: 'Entry total',
    enableSorting: false,
    cell: ({ row }) => <Money amount={row.original.amount} currency={row.original.currency} className="text-muted-foreground" />,
    meta: { hideOnMobile: true },
  },
  {
    accessorKey: 'effectiveAt',
    header: 'Date',
    enableSorting: false,
    cell: ({ row }) => <DateTime value={row.original.effectiveAt} className="text-muted-foreground" />,
  },
];

export default function TransactionsList() {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const { isTest } = useSession();
  const currency = params.get('currency') ?? undefined;

  // Cursor paging: cursors[i] opens page i+1; a new filter starts over.
  const [paging, setPaging] = useState({ key: currency, cursors: [''] });
  const cursors = paging.key === currency ? paging.cursors : [''];
  const page = cursors.length;
  const { data, isFetching, isLoading, error, refetch } = useGetLedgerEntriesQuery({ currency, limit: PAGE_SIZE, cursor: cursors[page - 1] || undefined });

  const setCurrency = (value: string) => {
    const next = new URLSearchParams(params);
    if (value !== ANY) next.set('currency', value);
    else next.delete('currency');
    setParams(next, { replace: true });
  };

  return (
    <>
      <PageHeader title="Transactions" description="Every change to your balances, newest first, straight from the ledger." />

      <FilterBar onReset={currency ? () => setCurrency(ANY) : undefined}>
        <FilterSelect label="Currency" value={currency ?? ANY} onChange={setCurrency} options={SUPPORTED_CURRENCIES.map((c) => ({ value: c, label: c }))} />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.entries}
        loading={isLoading || (isFetching && !data)}
        error={error}
        onRetry={refetch}
        getRowId={(e) => e.id}
        onRowClick={(e) => navigate(`/dashboard/payments/${e.referenceId}`)}
        isRowClickable={(e) => PAYMENT_REFERENCE_TYPES.has(e.type)}
        pagination={{
          page,
          hasNext: Boolean(data?.hasMore && data.nextCursor),
          onPageChange: (p) => setPaging({ key: currency, cursors: p > cursors.length ? [...cursors, data!.nextCursor!] : cursors.slice(0, p) }),
        }}
        empty={
          currency
            ? { title: `No ${currency} entries`, description: 'Try another currency or reset the filter.' }
            : { title: 'No ledger entries yet', description: isTest ? 'Completed TEST payments, refunds and payouts show up here.' : 'Completed payments, refunds and payouts show up here.' }
        }
      />
    </>
  );
}
