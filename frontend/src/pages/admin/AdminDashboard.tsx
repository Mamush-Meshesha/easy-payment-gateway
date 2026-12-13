import type { ColumnDef } from '@tanstack/react-table';
import { Building2, CheckCircle2, CircleDollarSign, FileCheck, Percent } from 'lucide-react';
import { useMemo } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { VolumeChart } from '@/components/charts/VolumeChart';
import { AttentionItem, DataTable, EmptyState, ErrorState, Money, PageHeader, Panel, StatCard } from '@/components/patterns';
import { Skeleton } from '@/components/ui/skeleton';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useSession } from '@/hooks/useSession';
import { change, daysIn, DEFAULT_RANGE, RANGE_OPTIONS, rangeFor } from '@/lib/dates';
import { formatNumber, formatPercent } from '@/lib/format';
import { getPaymentMethodDescriptor } from '@/lib/paymentMethods';
import { NEEDS_CONFIRMATION_STATUSES, providerRate, TERMINAL_STATUSES } from '@/lib/payments';
import { useGetFxPositionsQuery, useGetKycQueueQuery, useGetLiquidityPoolsQuery, useGetSettlementInstructionsQuery, useGetMerchantCountQuery, useGetSystemHealthQuery } from '@/services/api/adminApi';
import { useGetPaymentStatsQuery, type PaymentStats } from '@/services/api/paymentApi';

type MethodRow = PaymentStats['methods'][number];


const methodColumns: ColumnDef<MethodRow>[] = [
  {
    accessorKey: 'method',
    header: 'Method',
    meta: { primary: true },
    cell: ({ row }) => <span className="font-medium">{row.original.method ? getPaymentMethodDescriptor(row.original.method).label : 'Not chosen yet'}</span>,
  },
  { accessorKey: 'totalCount', header: 'Payments', cell: ({ row }) => <span className="tabular-nums">{formatNumber(row.original.totalCount)}</span> },
  { accessorKey: 'succeededCount', header: 'Succeeded', cell: ({ row }) => <span className="tabular-nums">{formatNumber(row.original.succeededCount)}</span>, meta: { hideOnMobile: true } },
  { accessorKey: 'failedCount', header: 'Failed', cell: ({ row }) => <span className="tabular-nums">{formatNumber(row.original.failedCount)}</span>, meta: { hideOnMobile: true } },
  {
    id: 'rate',
    header: 'Success rate',
    accessorFn: (m) => providerRate(m) ?? -1,
    cell: ({ row }) => {
      const rate = providerRate(row.original);
      return <span className="font-medium tabular-nums">{formatPercent(rate)}</span>;
    },
  },
];

function totals(stats: PaymentStats | undefined, currency: string) {
  const c = stats?.currencies.find((x) => x.currency === currency);
  const count = (pred: (s: string) => boolean) => (stats?.statuses ?? []).filter((s) => pred(s.status)).reduce((n, s) => n + s.count, 0);
  const terminal = count((s) => TERMINAL_STATUSES.has(s));
  const succeeded = count((s) => s === 'SUCCEEDED');
  return {
    gross: c?.succeededAmount ?? 0,
    succeeded,
    successRate: terminal > 0 ? succeeded / terminal : null,
    failed: count((s) => s === 'FAILED'),
    confirming: count((s) => NEEDS_CONFIRMATION_STATUSES.has(s)),
  };
}

export default function AdminDashboard() {
  const [params, setParams] = useSearchParams();
  const { environment, isTest } = useSession();
  const rangeValue = params.get('range') ?? DEFAULT_RANGE;
  const { current, previous } = useMemo(() => rangeFor(rangeValue), [rangeValue]);

  const stats = useGetPaymentStatsQuery({ from: current.from.toISOString(), to: current.to.toISOString() });
  const prevStats = useGetPaymentStatsQuery({ from: previous.from.toISOString(), to: previous.to.toISOString() });
  const merchants = useGetMerchantCountQuery();
  const kycQueue = useGetKycQueueQuery({ status: 'UNDER_REVIEW', limit: 1 });
  const health = useGetSystemHealthQuery();
  const positions = useGetFxPositionsQuery(environment);
  const liquidity = useGetLiquidityPoolsQuery(environment);
  const instructions = useGetSettlementInstructionsQuery(environment);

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
  const loading = stats.isLoading;
  const awaitingReview = kycQueue.data?.total ?? 0;
  const down = (health.data?.components ?? []).filter((c) => c.status === 'down');
  const exposed = (positions.data ?? []).filter((p) => p.state === 'OVER' || p.state === 'NEAR');
  const treasury = [
    ...(liquidity.isError || instructions.isError ? ['Liquidity could not be checked'] : []),
    ...(liquidity.data?.pools ?? [])
      .filter((p) => p.state === 'LOW' || p.state === 'STALE')
      .map((p) => `${p.country} ${p.currency} at ${p.partner} ${p.state === 'LOW' ? 'is below its minimum' : 'has no recent balance and pays nothing'}`),
    ...(liquidity.data?.waiting ?? []).map((w) => `${formatNumber(w.payments)} ${w.payments === 1 ? 'payment waits' : 'payments wait'} for ${w.currency} in ${w.country}`),
  ];
  const openInstructions = (instructions.data ?? []).filter((i) => i.status === 'OPEN').length;
  if (openInstructions > 0) treasury.push(`${formatNumber(openInstructions)} settlement ${openInstructions === 1 ? 'instruction is' : 'instructions are'} open`);

  return (
    <>
      <PageHeader
        title="Overview"
        description={`All merchants${isTest ? ' · test data' : ' · live'}`}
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
            <StatCard
              label="Gross volume"
              icon={CircleDollarSign}
              loading={loading}
              value={currency ? <Money amount={now.gross} currency={currency} /> : '—'}
              delta={change(now.gross, before.gross)}
              hint={`vs previous ${current.days} days`}
            />
            <StatCard label="Success rate" icon={Percent} loading={loading} value={formatPercent(now.successRate)} hint={`${formatNumber(now.succeeded)} successful payments`} />
            <StatCard label="Merchants" icon={Building2} loading={merchants.isLoading} value={merchants.isError ? '—' : formatNumber(merchants.data ?? 0)} hint="on the platform" />
            <StatCard label="Awaiting KYC review" icon={FileCheck} loading={kycQueue.isLoading} value={kycQueue.isError ? '—' : formatNumber(awaitingReview)} hint="submitted businesses" />
          </div>

          <div className="grid gap-6 lg:grid-cols-3">
            <Panel className="lg:col-span-2" title="Volume" description={currency ? `Successful payments in ${currency}, ${rangeLabel} (UTC days)` : rangeLabel}>
              {loading ? (
                <Skeleton className="h-64 w-full" />
              ) : currencies.length === 0 ? (
                <EmptyState title="No payments in this period" description={isTest ? 'TEST payments from any merchant show up here.' : 'Live payments from any merchant show up here.'} />
              ) : (
                <VolumeChart data={series} currency={currency} />
              )}
            </Panel>

            <Panel title="Needs attention" flush>
              {loading || health.isLoading || kycQueue.isLoading ? (
                <div className="space-y-2 p-4">
                  <Skeleton className="h-5 w-3/4" />
                  <Skeleton className="h-5 w-1/2" />
                </div>
              ) : awaitingReview + down.length + exposed.length + treasury.length + now.confirming + now.failed === 0 && !health.isError && !positions.isError ? (
                <p className="flex items-center gap-2 p-4 text-sm text-muted-foreground sm:px-5">
                  <CheckCircle2 className="size-4 text-success" aria-hidden /> Nothing needs your attention.
                </p>
              ) : (
                <ul className="divide-y">
                  {awaitingReview > 0 && <AttentionItem to="/admin/kyc" text={`${formatNumber(awaitingReview)} ${awaitingReview === 1 ? 'business is' : 'businesses are'} waiting for KYC review`} />}
                  {treasury.map((text) => (
                    <AttentionItem key={text} to="/admin/liquidity" text={text} />
                  ))}
                  {positions.isError && <AttentionItem to="/admin/corridors" text="Currency positions could not be checked" />}
                  {exposed.map((p) => (
                    <AttentionItem key={p.currency} to="/admin/corridors" text={p.state === 'OVER' ? `${p.currency} is at its position limit: conversions that add to it are paused` : `${p.currency} is near its position limit`} />
                  ))}
                  {health.isError && <AttentionItem to="/admin/health" text="System health could not be checked" />}
                  {down.length > 0 && <AttentionItem to="/admin/health" text={`${down.length} ${down.length === 1 ? 'service is' : 'services are'} not responding`} />}
                  {now.confirming > 0 && (
                    <AttentionItem to="/admin/payments?status=UNKNOWN" text={`${formatNumber(now.confirming)} payments are being confirmed with the provider`} />
                  )}
                  {now.failed > 0 && <AttentionItem to="/admin/payments?status=FAILED" text={`${formatNumber(now.failed)} failed ${now.failed === 1 ? 'payment' : 'payments'} ${rangeLabel}`} />}
                </ul>
              )}
            </Panel>
          </div>

          <Panel
            title="By payment method"
            description="Success rate counts succeeded and failed payments only; cancelled and expired ones are the payer's choice."
            flush
            className="overflow-hidden"
          >
            <DataTable
              columns={methodColumns}
              data={stats.data?.methods}
              loading={loading}
              getRowId={(m) => m.method || 'none'}
              empty={{ title: 'No payments in this period' }}
              className="rounded-none border-0 shadow-none"
            />
          </Panel>

          <p className="text-xs text-muted-foreground">
            Figures are for {isTest ? 'TEST' : 'LIVE'} mode. <Link to="/admin/payments" className="font-medium text-primary hover:underline">See all payments</Link>
          </p>
        </div>
      )}
    </>
  );
}
