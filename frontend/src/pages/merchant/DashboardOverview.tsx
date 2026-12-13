import type { ColumnDef } from '@tanstack/react-table';
import { CheckCircle2, CircleDollarSign, CreditCard, Percent, Undo2 } from 'lucide-react';
import { useMemo } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { AttentionItem, DataTable, DateTime, EmptyState, ErrorState, Money, PageHeader, Panel, StatCard, StatusBadge } from '@/components/patterns';
import { buttonVariants } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useCan, useSession } from '@/hooks/useSession';
import { change, daysIn, DEFAULT_RANGE, RANGE_OPTIONS, rangeFor } from '@/lib/dates';
import { formatNumber, formatPercent } from '@/lib/format';
import { NEEDS_CONFIRMATION_STATUSES, TERMINAL_STATUSES } from '@/lib/payments';
import { merchantLabel } from '@/lib/session';
import { useGetPaymentStatsQuery, useGetPaymentsQuery, type Payment, type PaymentStats } from '@/services/api/paymentApi';
import { balancesByCurrency, useGetSettlementBalanceQuery } from '@/services/api/settlementApi';
import { useGetKycQuery } from '@/services/api/kycApi';
import { VolumeChart } from '@/components/charts/VolumeChart';

const RECENT_COUNT = 5;

function totals(stats: PaymentStats | undefined, currency: string) {
  const c = stats?.currencies.find((x) => x.currency === currency);
  const count = (pred: (s: string) => boolean) => (stats?.statuses ?? []).filter((s) => pred(s.status)).reduce((n, s) => n + s.count, 0);
  const terminal = count((s) => TERMINAL_STATUSES.has(s));
  const succeeded = count((s) => s === 'SUCCEEDED');
  return {
    gross: c?.succeededAmount ?? 0,
    net: (c?.succeededAmount ?? 0) - (c?.feeAmount ?? 0) - (c?.refundedAmount ?? 0),
    refunded: c?.refundedAmount ?? 0,
    succeededCount: succeeded,
    successRate: terminal > 0 ? succeeded / terminal : null,
    failed: count((s) => s === 'FAILED'),
    confirming: count((s) => NEEDS_CONFIRMATION_STATUSES.has(s)),
  };
}

const recentColumns: ColumnDef<Payment>[] = [
  { accessorKey: 'amount', header: 'Amount', cell: ({ row }) => <Money amount={row.original.amount} currency={row.original.currency} className="font-medium" />, meta: { primary: true } },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  { accessorKey: 'merchantReference', header: 'Reference', cell: ({ row }) => <span className="font-mono text-xs">{row.original.merchantReference || '—'}</span>, meta: { hideOnMobile: true } },
  { accessorKey: 'createdAt', header: 'Created', cell: ({ row }) => <DateTime value={row.original.createdAt} format="relative" className="text-muted-foreground" /> },
];

export default function DashboardOverview() {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const { membership, isTest, user } = useSession();
  const can = useCan();
  // Only owners and admins can act on verification, so only they are asked.
  const { data: kyc } = useGetKycQuery(user?.merchantId ?? '', { skip: !user?.merchantId || !can('kyc.manage') });
  const kycNote = kycAttention(kyc?.status);
  const rangeValue = params.get('range') ?? DEFAULT_RANGE;
  const { current, previous } = useMemo(() => rangeFor(rangeValue), [rangeValue]);

  const stats = useGetPaymentStatsQuery({ from: current.from.toISOString(), to: current.to.toISOString() });
  const prevStats = useGetPaymentStatsQuery({ from: previous.from.toISOString(), to: previous.to.toISOString() });
  const recent = useGetPaymentsQuery({ limit: RECENT_COUNT });
  const balance = useGetSettlementBalanceQuery();

  const currencies = stats.data?.currencies.map((c) => c.currency) ?? [];
  const currency = (params.get('currency') && currencies.includes(params.get('currency')!) ? params.get('currency') : currencies[0]) ?? '';
  const now = totals(stats.data, currency);
  const before = totals(prevStats.data, currency);

  const byDay = new Map((stats.data?.daily ?? []).filter((d) => d.currency === currency).map((d) => [d.date, d]));
  const series = daysIn(current).map((date) => ({ date, amount: byDay.get(date)?.succeededAmount ?? 0, count: byDay.get(date)?.succeededCount ?? 0 }));

  const setParam = (key: string, value: string) => {
    const next = new URLSearchParams(params);
    next.set(key, value);
    setParams(next, { replace: true });
  };

  const rangeLabel = RANGE_OPTIONS.find((r) => r.value === rangeValue)?.label.toLowerCase() ?? '';
  const vsHint = `vs previous ${current.days} days`;
  const loading = stats.isLoading;
  const empty = !loading && !stats.isError && currencies.length === 0;

  const balances = balancesByCurrency(balance.data?.balances);

  return (
    <>
      <PageHeader
        title="Home"
        description={membership ? `${merchantLabel(membership)}${isTest ? ' · test data' : ''}` : undefined}
        actions={
          <Tabs value={rangeValue} onValueChange={(v) => setParam('range', String(v))}>
            <TabsList>
              {RANGE_OPTIONS.map((r) => (
                <TabsTrigger key={r.value} value={r.value} className="px-3">
                  {r.value}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
        }
      />

      {stats.isError ? (
        <Panel>
          <ErrorState error={stats.error} onRetry={stats.refetch} />
        </Panel>
      ) : (
        <div className="space-y-6">
          {currencies.length > 1 && (
            <div className="flex flex-wrap items-center gap-2 text-sm">
              <span className="text-muted-foreground">Currency</span>
              <Tabs value={currency} onValueChange={(v) => setParam('currency', String(v))}>
                <TabsList>
                  {currencies.map((c) => (
                    <TabsTrigger key={c} value={c} className="px-3">
                      {c}
                    </TabsTrigger>
                  ))}
                </TabsList>
              </Tabs>
            </div>
          )}

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard label="Gross volume" icon={CircleDollarSign} loading={loading} value={currency ? <Money amount={now.gross} currency={currency} /> : '—'} delta={change(now.gross, before.gross)} hint={vsHint} />
            <StatCard label="Net volume" icon={CreditCard} loading={loading} value={currency ? <Money amount={now.net} currency={currency} /> : '—'} hint="after fees and refunds" />
            <StatCard label="Success rate" icon={Percent} loading={loading} value={formatPercent(now.successRate)} hint={`${formatNumber(now.succeededCount)} successful payments`} />
            <StatCard label="Refunded" icon={Undo2} loading={loading} value={currency ? <Money amount={now.refunded} currency={currency} /> : '—'} invertDelta delta={change(now.refunded, before.refunded)} hint={vsHint} />
          </div>

          <div className="grid gap-6 lg:grid-cols-3">
            <Panel className="lg:col-span-2" title="Volume" description={currency ? `Successful payments in ${currency}, ${rangeLabel} (UTC days)` : rangeLabel}>
              {loading ? (
                <Skeleton className="h-64 w-full" />
              ) : empty ? (
                <EmptyState
                  title="No payments in this period"
                  description={isTest ? 'Create a test payment with your TEST API key to see it here.' : 'Payments you accept will show up here.'}
                  action={
                    <Link to="/dashboard/developers" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                      Developer docs
                    </Link>
                  }
                />
              ) : (
                <VolumeChart data={series} currency={currency} />
              )}
            </Panel>

            <div className="space-y-6">
              <Panel title="Balances" description="Per currency, from the ledger" actions={<Link to="/dashboard/settlements" className="text-xs font-medium text-primary hover:underline">Payouts</Link>} flush>
                {balance.isLoading ? (
                  <div className="space-y-2 p-4"><Skeleton className="h-5 w-2/3" /><Skeleton className="h-5 w-1/2" /></div>
                ) : balance.isError ? (
                  <ErrorState error={balance.error} onRetry={balance.refetch} className="py-6" />
                ) : balances.length === 0 ? (
                  <p className="p-4 text-sm text-muted-foreground">No balance yet.</p>
                ) : (
                  <ul className="divide-y">
                    {balances.map(([c, b]) => (
                      <li key={c} className="flex items-baseline justify-between gap-3 px-4 py-3 sm:px-5">
                        <span className="text-sm font-medium">{c}</span>
                        <span className="text-right">
                          <Money amount={b.available} currency={c} className="block font-semibold" />
                          {b.reserved > 0 && <span className="text-xs text-muted-foreground"><Money amount={b.reserved} currency={c} /> reserved for payout</span>}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </Panel>

              <Panel title="Needs attention" flush>
                {loading ? (
                  <div className="space-y-2 p-4"><Skeleton className="h-5 w-3/4" /></div>
                ) : now.failed === 0 && now.confirming === 0 && !kycNote ? (
                  <p className="flex items-center gap-2 p-4 text-sm text-muted-foreground sm:px-5">
                    <CheckCircle2 className="size-4 text-success" aria-hidden /> Nothing needs your attention.
                  </p>
                ) : (
                  <ul className="divide-y">
                    {kycNote && <AttentionItem to="/dashboard/kyc" text={kycNote} />}
                    {now.confirming > 0 && (
                      <AttentionItem to="/dashboard/payments?status=UNKNOWN" text={`${formatNumber(now.confirming)} payments are being confirmed with the provider`} />
                    )}
                    {now.failed > 0 && <AttentionItem to="/dashboard/payments?status=FAILED" text={`${formatNumber(now.failed)} failed payments ${rangeLabel}`} />}
                  </ul>
                )}
              </Panel>
            </div>
          </div>

          <Panel
            title="Recent payments"
            actions={<Link to="/dashboard/payments" className="text-xs font-medium text-primary hover:underline">View all</Link>}
            flush
            className="overflow-hidden"
          >
            <DataTable
              columns={recentColumns}
              data={recent.data?.data}
              loading={recent.isLoading}
              error={recent.error}
              onRetry={recent.refetch}
              getRowId={(p) => p.id}
              onRowClick={(p) => navigate(`/dashboard/payments/${p.id}`)}
              empty={{ title: 'No payments yet' }}
              className="rounded-none border-0 shadow-none"
            />
          </Panel>
        </div>
      )}
    </>
  );
}

/** What to tell an owner about verification, or null once verified. */
function kycAttention(status: string | undefined): string | null {
  switch (status) {
    case 'PENDING':
      return 'Verify your business to take live payments';
    case 'REJECTED':
      return 'Verification needs changes before you can go live';
    case 'UNDER_REVIEW':
      return 'Your business verification is being reviewed';
    default:
      return null;
  }
}
