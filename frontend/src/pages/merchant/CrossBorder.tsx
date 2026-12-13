import type { ColumnDef } from '@tanstack/react-table';
import { Globe2, Undo2 } from 'lucide-react';
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { DataTable, DateTime, EmptyState, ErrorState, Money, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { useSession } from '@/hooks/useSession';
import { shortRate } from '@/lib/format';
import { humanizeStatus } from '@/lib/status';
import { useGetPayerCountriesQuery, useGetQuotesQuery, type Quote } from '@/services/api/paymentApi';

const PAGE_SIZE = 25;

const columns: ColumnDef<Quote>[] = [
  {
    accessorKey: 'payerAmount',
    header: 'Payer pays',
    meta: { primary: true },
    cell: ({ row: { original: q } }) => (
      <span className="grid">
        <Money amount={q.payerAmount} currency={q.payerCurrency} className="font-medium" />
        <span className="text-xs text-muted-foreground">{[q.payerCountry, q.method && humanizeStatus(q.method)].filter(Boolean).join(' · ')}</span>
      </span>
    ),
  },
  {
    accessorKey: 'merchantAmount',
    header: 'You receive',
    cell: ({ row: { original: q } }) => (
      <span className="grid">
        <Money amount={q.merchantAmount} currency={q.merchantCurrency} />
        {q.fxRate && (
          <span className="text-xs text-muted-foreground tabular-nums">
            1 {q.payerCurrency} = {shortRate(q.fxRate)} {q.merchantCurrency}
          </span>
        )}
      </span>
    ),
  },
  { accessorKey: 'feeAmount', header: 'Fee with tax', meta: { hideOnMobile: true }, cell: ({ row: { original: q } }) => <Money amount={q.feeAmount} currency={q.payerCurrency} /> },
  {
    accessorKey: 'status',
    header: 'Status',
    cell: ({ row: { original: q } }) =>
      q.paymentId ? (
        <Link to={`/dashboard/payments/${q.paymentId}`} className="text-sm font-medium text-primary hover:underline">
          See payment
        </Link>
      ) : (
        <StatusBadge status={q.status} />
      ),
  },
  { accessorKey: 'checkout', header: 'Made by', meta: { hideOnMobile: true }, cell: ({ row: { original: q } }) => <span className="text-muted-foreground">{q.checkout ? 'Checkout page' : 'API'}</span> },
  { accessorKey: 'expiresAt', header: 'Valid until', meta: { hideOnMobile: true }, cell: ({ row: { original: q } }) => <DateTime value={q.expiresAt} className="text-muted-foreground" /> },
];

export default function CrossBorder() {
  const { isTest } = useSession();
  const [page, setPage] = useState(1);
  const quotes = useGetQuotesQuery({ page, limit: PAGE_SIZE });
  return (
    <>
      <PageHeader
        title="Cross-border"
        description="Customers in other countries pay in their own currency; you are paid in yours."
        actions={
          <Button variant="outline" render={<Link to="/dashboard/payments?settlement=RETURN" />}>
            <Undo2 /> Returned payments
          </Button>
        }
      />
      <div className="space-y-6">
        <Countries />
        <Panel title="Quotes" description="Prices given to payers, newest first. Unused ones are removed after a while." flush>
          <DataTable
            columns={columns}
            data={quotes.data?.data}
            loading={quotes.isLoading || (quotes.isFetching && !quotes.data)}
            error={quotes.error}
            onRetry={quotes.refetch}
            getRowId={(q) => q.id}
            pagination={{ page, pageCount: quotes.data?.totalPages || 1, total: quotes.data?.total, onPageChange: setPage }}
            empty={{ title: 'No quotes yet', description: `Prices from the checkout page and the ${isTest ? 'TEST' : 'LIVE'} API show up here.` }}
            className="rounded-none border-0"
          />
        </Panel>
      </div>
    </>
  );
}

/** Where customers can pay from now: the corridors open for this merchant, and its own country. */
function Countries() {
  const { data, error, isLoading, refetch } = useGetPayerCountriesQuery();
  return (
    <Panel title="Where your customers can pay from" description={data?.currency ? `You are paid in ${data.currency}.` : undefined} flush>
      {isLoading ? (
        <div className="space-y-2 p-4">
          <Skeleton className="h-5 w-2/3" />
          <Skeleton className="h-5 w-1/2" />
        </div>
      ) : error ? (
        <ErrorState error={error} onRetry={refetch} className="py-6" />
      ) : !data?.countries.length ? (
        <EmptyState icon={Globe2} title="No country is open yet" description="Countries open here once your business is verified and we switch them on for you. Contact support to ask for one." />
      ) : (
        <ul className="divide-y">
          {data.countries.map((c) => (
            <li key={c.country + c.currency} className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-5">
              <p className="text-sm font-medium">
                {c.name} <span className="font-normal text-muted-foreground">pays in {c.currency}</span>
                {!c.crossBorder && <span className="font-normal text-muted-foreground"> · your country</span>}
              </p>
              <p className="flex flex-wrap gap-1.5">
                {c.methods.map((m) => (
                  <Badge key={m} variant="outline">
                    {m}
                  </Badge>
                ))}
              </p>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}
