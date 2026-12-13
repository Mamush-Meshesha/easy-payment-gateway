import type { ColumnDef } from '@tanstack/react-table';
import { AlertTriangle, Landmark, Pencil, Plus, Smartphone, Wallet } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { DataTable, DateTime, EmptyState, ErrorState, Money, PageHeader, Panel, StatCard, StatusBadge } from '@/components/patterns';
import { useCan, useSession } from '@/hooks/useSession';
import { formatDateTime } from '@/lib/format';
import {
  balancesByCurrency,
  useGetPayoutDestinationsQuery,
  useGetPayoutsQuery,
  useGetProvidersQuery,
  useGetSettlementBalanceQuery,
  type PayoutDestination,
  type Payout,
} from '@/services/api/settlementApi';
import { BANK_NOT_PAID_YET, PayoutDestinationDialog } from './balances/PayoutDestinationDialog';

const PAGE_SIZE = 25;

const columns: ColumnDef<Payout>[] = [
  { accessorKey: 'amount', header: 'Amount', cell: ({ row }) => <Money amount={row.original.amount} currency={row.original.currency} className="font-medium" /> },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  {
    accessorKey: 'destination',
    header: 'Sent to',
    cell: ({ row }) => <span className="font-mono text-xs text-muted-foreground">{row.original.destination ?? '—'}</span>,
    meta: { hideOnMobile: true },
  },
  { accessorKey: 'createdAt', header: 'Created', cell: ({ row }) => <DateTime value={row.original.createdAt} /> },
];

export default function SettlementsList() {
  const { user, isTest } = useSession();
  const can = useCan();
  const merchantId = user?.merchantId ?? '';
  const [page, setPage] = useState(1);
  const [editing, setEditing] = useState<PayoutDestination | 'new' | null>(null);

  const balance = useGetSettlementBalanceQuery();
  const payouts = useGetPayoutsQuery({ page, limit: PAGE_SIZE });
  const showDestinations = can('payouts.read') && Boolean(merchantId);
  const destinations = useGetPayoutDestinationsQuery(merchantId, { skip: !showDestinations });
  const providers = useGetProvidersQuery(undefined, { skip: !can('payouts.manage') });

  const balances = balancesByCurrency(balance.data?.balances);
  const destinationFor = new Map((destinations.data ?? []).map((d) => [d.currency, d]));
  const providerName = new Map((providers.data ?? []).map((p) => [p.code, p.name]));
  // Money is waiting in a currency nobody can pay out to: worth a warning.
  const unpaid = showDestinations && destinations.isSuccess ? balances.filter(([c, b]) => b.available > 0 && !destinationFor.has(c)).map(([c]) => c) : [];

  return (
    <>
      <PageHeader
        title="Balances & payouts"
        description={isTest ? 'Test data: balances and payouts are simulated.' : 'Your funds per currency and the payouts sent to you.'}
      />

      <section aria-label="Balances" className="mb-6">
        {balance.isLoading ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <StatCard label="Available" value="" loading />
          </div>
        ) : balance.isError ? (
          <Panel>
            <ErrorState error={balance.error} title="Could not load your balances" onRetry={balance.refetch} />
          </Panel>
        ) : balances.length === 0 ? (
          <Panel>
            <EmptyState icon={Wallet} title="No balance yet" description="Successful payments add to your balance once they are recorded in the ledger." />
          </Panel>
        ) : (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {balances.map(([currency, b]) => (
              <StatCard
                key={currency}
                label={`${currency} available`}
                icon={Wallet}
                value={<Money amount={b.available} currency={currency} />}
                hint={
                  b.reserved > 0 ? (
                    <>
                      <Money amount={b.reserved} currency={currency} /> reserved for a payout in progress
                    </>
                  ) : (
                    'Nothing reserved for payouts'
                  )
                }
              />
            ))}
          </div>
        )}
      </section>

      {unpaid.length > 0 && (
        <div role="status" className="mb-6 flex items-start gap-3 rounded-xl border border-warning/40 bg-warning/10 p-4 text-sm">
          <AlertTriangle className="mt-0.5 size-4 shrink-0 text-warning" aria-hidden />
          <p>
            No payout destination for {unpaid.join(', ')}. Funds in {unpaid.length === 1 ? 'this currency' : 'these currencies'} can’t be paid out
            {can('payouts.manage') ? ' until you add one below.' : '. Ask the account owner to add one.'}
          </p>
        </div>
      )}

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <Panel title="Payouts" description="Newest first" flush>
            <DataTable
              columns={columns}
              data={payouts.data?.data}
              loading={payouts.isLoading || (payouts.isFetching && !payouts.data)}
              error={payouts.error}
              onRetry={payouts.refetch}
              getRowId={(p) => p.id}
              pagination={{ page, pageCount: payouts.data?.totalPages || 1, total: payouts.data?.total, onPageChange: setPage }}
              empty={{ title: 'No payouts yet', description: 'Payouts of your available balance show up here.' }}
              className="rounded-none border-0"
            />
          </Panel>
        </div>

        {showDestinations && (
          <Panel
            title="Payout destinations"
            description="Where each currency is paid out"
            actions={
              can('payouts.manage') && (
                <Button size="sm" variant="outline" onClick={() => setEditing('new')} disabled={!providers.data}>
                  <Plus /> Add
                </Button>
              )
            }
            flush
          >
            {destinations.isLoading ? (
              <div className="space-y-2 p-4">
                <Skeleton className="h-5 w-2/3" />
                <Skeleton className="h-5 w-1/2" />
              </div>
            ) : destinations.isError ? (
              <ErrorState error={destinations.error} onRetry={destinations.refetch} className="py-6" />
            ) : !destinations.data?.length ? (
              <p className="p-4 text-sm text-muted-foreground sm:px-5">No payout destination yet.</p>
            ) : (
              <ul className="divide-y">
                {destinations.data.map((d) => (
                  <li key={d.currency} className="flex items-start justify-between gap-3 px-4 py-3 sm:px-5">
                    <div className="min-w-0 space-y-0.5">
                      <p className="flex items-center gap-2 text-sm font-medium">
                        {d.method === 'BANK' ? (
                          <Landmark className="size-4 text-muted-foreground" aria-hidden />
                        ) : (
                          <Smartphone className="size-4 text-muted-foreground" aria-hidden />
                        )}
                        {d.currency} · {d.method === 'BANK' ? `Bank account${d.bankCode ? ` at ${d.bankCode}` : ''}` : (providerName.get(d.providerCode) ?? d.providerCode)}
                      </p>
                      <p className="font-mono text-xs text-muted-foreground">{d.accountRef}</p>
                      <p className="text-xs text-muted-foreground">
                        {d.accountName ? `${d.accountName} · ` : ''}Updated {formatDateTime(d.updatedAt)}
                      </p>
                      {d.method === 'BANK' && <p className="text-xs text-muted-foreground">{BANK_NOT_PAID_YET}</p>}
                    </div>
                    {can('payouts.manage') && (
                      <Button size="icon-sm" variant="ghost" aria-label={`Change ${d.currency} destination`} onClick={() => setEditing(d)} disabled={!providers.data}>
                        <Pencil />
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            )}
            {!can('payouts.manage') && (
              <p className="border-t px-4 py-3 text-xs text-muted-foreground sm:px-5">Only the account owner can change payout destinations.</p>
            )}
          </Panel>
        )}
      </div>

      {editing && providers.data && (
        <PayoutDestinationDialog
          open
          onOpenChange={(o) => !o && setEditing(null)}
          merchantId={merchantId}
          providers={providers.data}
          existing={editing === 'new' ? undefined : editing}
        />
      )}
    </>
  );
}
