import type { ColumnDef } from '@tanstack/react-table';
import { CheckCheck, Hourglass, ShieldCheck, TriangleAlert } from 'lucide-react';
import { useMemo, useState } from 'react';
import { DataTable, FilterBar, PageHeader, StatCard, StatusBadge } from '@/components/patterns';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useSession } from '@/hooks/useSession';
import { DEFAULT_RANGE, RANGE_OPTIONS, rangeFor } from '@/lib/dates';
import { formatNumber, formatPercent } from '@/lib/format';
import { useGetCorridorsQuery } from '@/services/api/adminApi';
import { useGetProofQuery, type ProofRow } from '@/services/api/reconciliationApi';
import { ReconciliationTabs } from './shared';

/** Of the payments collected each day, how many the partners' statements confirm end to end. */
export default function Proof() {
  const { environment, isTest } = useSession();
  const [range, setRange] = useState<string>(DEFAULT_RANGE);
  const { current } = rangeFor(range);
  const { data, isLoading, error, refetch } = useGetProofQuery({ environment, from: current.from.toISOString(), to: current.to.toISOString() });
  const { data: corridors } = useGetCorridorsQuery();

  const total = useMemo(() => {
    const sum = (k: 'payments' | 'reconciled' | 'clean' | 'broken' | 'waiting') => (data ?? []).reduce((n, r) => n + r[k], 0);
    return { payments: sum('payments'), reconciled: sum('reconciled'), clean: sum('clean'), broken: sum('broken'), waiting: sum('waiting') };
  }, [data]);
  const share = (n: number) => (total.payments ? `${formatPercent(n / total.payments)} of ${formatNumber(total.payments)}` : undefined);

  const columns: ColumnDef<ProofRow>[] = [
    { accessorKey: 'day', header: 'Collected on', enableSorting: false, meta: { primary: true }, cell: ({ row }) => <span className="font-medium tabular-nums">{row.original.day}</span> },
    {
      id: 'corridor',
      header: 'Corridor',
      enableSorting: false,
      cell: ({ row }) => {
        const c = corridors?.find((x) => x.id === row.original.corridorId);
        return row.original.corridorId ? (c ? `${c.srcCountry} → ${c.dstCountry}, ${c.srcCurrency} to ${c.dstCurrency}` : row.original.corridorId.slice(0, 8)) : 'Domestic';
      },
    },
    { accessorKey: 'payments', header: 'Payments', enableSorting: false, cell: ({ row }) => <span className="tabular-nums">{formatNumber(row.original.payments)}</span> },
    {
      accessorKey: 'reconciled',
      header: 'Reconciled',
      enableSorting: false,
      cell: ({ row: { original: r } }) => (
        <span className="tabular-nums">
          {formatNumber(r.reconciled)} <span className="text-muted-foreground">({formatPercent(r.reconciled / r.payments)})</span>
        </span>
      ),
    },
    { accessorKey: 'clean', header: 'Without a break', enableSorting: false, meta: { hideOnMobile: true }, cell: ({ row }) => <span className="tabular-nums">{formatNumber(row.original.clean)}</span> },
    {
      id: 'state',
      header: 'Left',
      enableSorting: false,
      cell: ({ row: { original: r } }) =>
        r.broken || r.waiting ? (
          <span className="flex flex-wrap gap-1.5">
            {r.broken > 0 && <StatusBadge status={`${formatNumber(r.broken)} with a break`} tone="warning" />}
            {r.waiting > 0 && <StatusBadge status={`${formatNumber(r.waiting)} waiting`} tone="neutral" />}
          </span>
        ) : (
          <StatusBadge status="Complete" tone="success" />
        ),
    },
  ];

  return (
    <>
      <PageHeader title="Proof" description={`${isTest ? 'Test' : 'Live'} payments that the partners confirm in every leg: collected, settled between the countries, and paid out.`} />
      <ReconciliationTabs current="proof" />
      <FilterBar>
        <Select value={range} onValueChange={(v) => setRange(String(v))} items={[...RANGE_OPTIONS]}>
          <SelectTrigger aria-label="Period" className="min-w-36">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {RANGE_OPTIONS.map((r) => (
              <SelectItem key={r.value} value={r.value}>
                {r.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </FilterBar>
      <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard label="Reconciled" icon={CheckCheck} value={formatNumber(total.reconciled)} hint={share(total.reconciled)} loading={isLoading} />
        <StatCard label="Without any break" icon={ShieldCheck} value={formatNumber(total.clean)} hint={share(total.clean)} loading={isLoading} />
        <StatCard label="With an open break" icon={TriangleAlert} value={formatNumber(total.broken)} hint={share(total.broken)} loading={isLoading} />
        <StatCard label="Waiting for a statement" icon={Hourglass} value={formatNumber(total.waiting)} hint={share(total.waiting)} loading={isLoading} />
      </div>
      <DataTable
        columns={columns}
        data={data}
        loading={isLoading}
        error={error}
        onRetry={refetch}
        getRowId={(r) => `${r.day}:${r.corridorId}`}
        empty={{ title: 'No payments', description: 'Nothing was collected in this period.' }}
      />
    </>
  );
}
