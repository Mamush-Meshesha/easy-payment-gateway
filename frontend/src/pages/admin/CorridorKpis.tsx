import type { ColumnDef } from '@tanstack/react-table';
import { AlertTriangle, ArrowRight, Download } from 'lucide-react';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { useSearchParams } from 'react-router-dom';
import { ConfirmDialog, DataTable, EmptyState, ErrorState, PageHeader, PageLoader, Panel } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useSession } from '@/hooks/useSession';
import { DEFAULT_RANGE, RANGE_OPTIONS, rangeFor } from '@/lib/dates';
import { describeError } from '@/lib/errors';
import { formatNumber, formatPercent, toMajorUnits, toMinorUnits } from '@/lib/format';
import { bpsToRatio, costDelta, formatBand, formatDuration, kpiCsv, percentToBps, ppmToRatio, timeDelta } from '@/lib/kpi';
import { cn } from '@/lib/utils';
import {
  useDeleteKpiBaselineMutation,
  useGetCorridorKpisQuery,
  useSaveKpiBaselineMutation,
  type Corridor,
  type KpiBaseline,
  type KpiSample,
} from '@/services/api/adminApi';

type Row = { kind: 'gateway'; sample: KpiSample } | { kind: 'baseline'; baseline: KpiBaseline; sample: KpiSample };

const TIME_UNITS = [
  { value: '1', label: 'minutes' },
  { value: '60', label: 'hours' },
  { value: '1440', label: 'days' },
];

function Delta({ better, text }: { better: boolean; text: string }) {
  return <span className={cn('text-xs font-medium tabular-nums', better ? 'text-success' : 'text-destructive')}>{text}</span>;
}

/** The gateway's settlement time: measured only once payments are paid out. */
function GatewayTime({ sample, baseline }: { sample: KpiSample; baseline?: KpiBaseline }) {
  if (!sample.settlementSeconds) {
    return <span className="text-sm text-muted-foreground">{sample.payments ? 'Not measured: none paid out yet' : 'No payments'}</span>;
  }
  const { median, p90 } = sample.settlementSeconds;
  return (
    <span className="grid">
      <span className="text-sm tabular-nums">
        {formatDuration(median)} <span className="text-muted-foreground">· p90 {formatDuration(p90)}</span>
      </span>
      {baseline && <Delta {...timeDelta(median, baseline.settlementTimeMinutes)} />}
    </span>
  );
}

function GatewayCost({ sample, baseline }: { sample: KpiSample; baseline?: KpiBaseline }) {
  if (!sample.costPpm) return <span className="text-sm text-muted-foreground">{sample.payments ? 'Not measured' : 'No payments'}</span>;
  const { median, p90 } = sample.costPpm;
  return (
    <span className="grid">
      <span className="text-sm tabular-nums">
        {formatPercent(ppmToRatio(median), 2)} <span className="text-muted-foreground">· p90 {formatPercent(ppmToRatio(p90), 2)}</span>
      </span>
      {sample.costActual < sample.costKnown && (
        <span className="text-xs text-muted-foreground">{sample.costActual ? `Expected cost on ${formatNumber(sample.costKnown - sample.costActual)}` : 'Expected costs'}</span>
      )}
      {baseline && <Delta {...costDelta(median, baseline.totalCostBps)} />}
    </span>
  );
}

/** " · expected margin 644.00 ETB (1.20%) on 12 of them", before the partners' shares. */
function marginText({ margin, payments }: KpiSample, currency: string): string {
  if (!margin) return '';
  const on = margin.payments < payments ? ` on ${formatNumber(margin.payments)} of them` : '';
  return ` · expected margin ${toMajorUnits(margin.total, currency)} ${currency} (${formatPercent(ppmToRatio(margin.ppm), 2)})${on}`;
}

export default function CorridorKpis() {
  const [params, setParams] = useSearchParams();
  const { isTest } = useSession();
  const rangeValue = params.get('range') ?? DEFAULT_RANGE;
  const range = useMemo(() => rangeFor(rangeValue).current, [rangeValue]);
  const kpis = useGetCorridorKpisQuery({ from: range.from.toISOString(), to: range.to.toISOString() });
  const [editing, setEditing] = useState<{ corridor: Corridor; baseline: KpiBaseline | null } | null>(null);
  const [deleting, setDeleting] = useState<KpiBaseline | null>(null);
  const [remove, removing] = useDeleteKpiBaselineMutation();

  const exportCsv = () => {
    if (!kpis.data) return;
    const href = URL.createObjectURL(new Blob([kpiCsv(kpis.data)], { type: 'text/csv' }));
    const a = document.createElement('a');
    a.href = href;
    a.download = `corridor-kpis-${kpis.data.environment.toLowerCase()}-${range.from.toISOString().slice(0, 10)}.csv`;
    a.click();
    URL.revokeObjectURL(href);
  };

  const onDelete = async () => {
    if (!deleting) return;
    try {
      await remove(deleting.id).unwrap();
      toast.success(`Baseline "${deleting.routeName}" deleted.`);
      setDeleting(null);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const columnsFor = (corridor: Corridor): ColumnDef<Row>[] => [
    {
      id: 'route',
      header: 'Route',
      meta: { primary: true },
      cell: ({ row }) => {
        const r = row.original;
        if (r.kind === 'gateway') {
          return (
            <span className="grid">
              <span className="font-medium">EasyPay</span>
              <span className="text-xs text-muted-foreground">All amounts · {formatNumber(r.sample.payments)} collected</span>
            </span>
          );
        }
        return (
          <span className="grid">
            <span className="font-medium">{r.baseline.routeName}</span>
            <span className="text-xs text-muted-foreground">
              {formatBand(r.baseline, corridor.srcCurrency)} · {r.baseline.source}, {r.baseline.measuredOn}
            </span>
          </span>
        );
      },
    },
    {
      id: 'baselineTime',
      header: 'Current route takes',
      cell: ({ row }) =>
        row.original.kind === 'baseline' ? <span className="text-sm tabular-nums">{formatDuration(row.original.baseline.settlementTimeMinutes * 60)}</span> : <span className="text-muted-foreground">—</span>,
    },
    {
      id: 'gatewayTime',
      header: 'EasyPay takes',
      cell: ({ row }) => <GatewayTime sample={row.original.sample} baseline={row.original.kind === 'baseline' ? row.original.baseline : undefined} />,
    },
    {
      id: 'baselineCost',
      header: 'Current route costs',
      cell: ({ row }) =>
        row.original.kind === 'baseline' ? <span className="text-sm tabular-nums">{formatPercent(bpsToRatio(row.original.baseline.totalCostBps), 2)}</span> : <span className="text-muted-foreground">—</span>,
    },
    {
      id: 'gatewayCost',
      header: 'EasyPay costs',
      cell: ({ row }) => <GatewayCost sample={row.original.sample} baseline={row.original.kind === 'baseline' ? row.original.baseline : undefined} />,
    },
    {
      id: 'actions',
      header: '',
      cell: ({ row }) => {
        const r = row.original;
        if (r.kind === 'gateway') return null;
        return (
          <span className="flex justify-end gap-2">
            <Button variant="outline" size="sm" onClick={() => setEditing({ corridor, baseline: r.baseline })}>
              Edit
            </Button>
            <Button variant="ghost" size="sm" onClick={() => setDeleting(r.baseline)}>
              Delete
            </Button>
          </span>
        );
      },
    },
  ];

  if (kpis.isLoading) return <PageLoader />;
  if (kpis.error || !kpis.data) return <ErrorState error={kpis.error} onRetry={kpis.refetch} />;
  const data = kpis.data;

  return (
    <>
      <PageHeader
        title="Corridor KPIs"
        description={`EasyPay against the current route, per corridor · ${isTest ? 'test data' : 'live'}`}
        actions={
          <>
            <Tabs
              value={rangeValue}
              onValueChange={(v) => {
                const next = new URLSearchParams(params);
                next.set('range', String(v));
                setParams(next, { replace: true });
              }}
            >
              <TabsList>
                {RANGE_OPTIONS.map((r) => (
                  <TabsTrigger key={r.value} value={r.value} className="px-3">
                    {r.value}
                  </TabsTrigger>
                ))}
              </TabsList>
            </Tabs>
            <Button variant="outline" onClick={exportCsv} disabled={!data.corridors.length}>
              <Download className="size-4" aria-hidden /> Export CSV
            </Button>
          </>
        }
      />

      {(data.truncated || data.unknownCorridorPayments > 0) && (
        <div role="alert" className="mb-6 flex items-start gap-2 rounded-lg border border-warning/40 bg-warning/10 p-3 text-sm">
          <AlertTriangle className="mt-0.5 size-4 shrink-0 text-warning" aria-hidden />
          <span>
            {data.truncated && 'Too many payments for one view: figures cover the oldest ones only. Choose a shorter range. '}
            {data.unknownCorridorPayments > 0 && `${formatNumber(data.unknownCorridorPayments)} payments are on a corridor that no longer exists and are left out.`}
          </span>
        </div>
      )}

      {data.corridors.length === 0 ? (
        <Panel>
          <EmptyState title="No corridors yet" description="Add a corridor on Corridors & FX to measure it here." />
        </Panel>
      ) : (
        data.corridors.map(({ corridor, sample, baselines }) => (
          <Panel
            key={corridor.id}
            title={
              <span className="inline-flex items-center gap-1">
                {corridor.srcCountry} <ArrowRight className="size-3.5 text-muted-foreground" aria-label="to" /> {corridor.dstCountry}
                <span className="font-normal text-muted-foreground">
                  · {corridor.srcCurrency} → {corridor.dstCurrency}
                </span>
              </span>
            }
            description={`${formatNumber(sample.payments)} payments collected · ${formatNumber(sample.paidOut)} settled end to end${
              sample.payments > sample.costKnown ? ` · cost measured on ${formatNumber(sample.costKnown)}` : ''
            }${marginText(sample, corridor.srcCurrency)}`}
            actions={
              <Button variant="outline" size="sm" onClick={() => setEditing({ corridor, baseline: null })}>
                Add baseline
              </Button>
            }
            className="mb-6"
            flush
          >
            <DataTable
              columns={columnsFor(corridor)}
              data={[{ kind: 'gateway', sample } as Row, ...baselines.map((b) => ({ kind: 'baseline', ...b }) as Row)]}
              getRowId={(r) => (r.kind === 'gateway' ? 'gateway' : r.baseline.id)}
              className="rounded-none border-0"
            />
            {baselines.length === 0 && (
              <p className="border-t px-4 py-3 text-sm text-muted-foreground">
                No baseline yet. Add the current route&apos;s measured settlement time and cost to compare against.
              </p>
            )}
          </Panel>
        ))
      )}

      <p className="text-xs text-muted-foreground">
        Settlement time runs from the start of collection to the payout reaching the merchant. All-in cost is the provider fees and FX spread recorded on a payment&apos;s legs, as a
        share of what the payer paid; costs in the settlement currency are converted at the payment&apos;s locked rate. Median and p90 use the nearest rank.
        Where a partner has not told its cost, the expected cost from Pricing counts. The expected margin is the fee and FX margin less those costs, without tax and before the partners&apos; shares.
      </p>

      {editing && <BaselineDialog corridor={editing.corridor} baseline={editing.baseline} onClose={() => setEditing(null)} />}
      {deleting && (
        <ConfirmDialog
          title="Delete this baseline?"
          description={`"${deleting.routeName}" will no longer be compared against. Exports already taken keep it.`}
          confirmLabel="Delete baseline"
          destructive
          busy={removing.isLoading}
          onConfirm={onDelete}
          onClose={() => setDeleting(null)}
        />
      )}
    </>
  );
}

function BaselineDialog({ corridor, baseline, onClose }: { corridor: Corridor; baseline: KpiBaseline | null; onClose: () => void }) {
  const [save, { isLoading }] = useSaveKpiBaselineMutation();
  const currency = corridor.srcCurrency;
  const initialUnit = baseline ? (baseline.settlementTimeMinutes % 1440 === 0 ? '1440' : baseline.settlementTimeMinutes % 60 === 0 ? '60' : '1') : '1440';
  const [f, setF] = useState({
    routeName: baseline?.routeName ?? '',
    min: baseline?.minAmount ? toMajorUnits(baseline.minAmount, currency) : '',
    max: baseline?.maxAmount ? toMajorUnits(baseline.maxAmount, currency) : '',
    time: baseline ? String(baseline.settlementTimeMinutes / Number(initialUnit)) : '',
    unit: initialUnit,
    cost: baseline ? String(baseline.totalCostBps / 100) : '',
    source: baseline?.source ?? '',
    measuredOn: baseline?.measuredOn ?? '',
  });
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((x) => ({ ...x, [k]: v }));

  const amount = (v: string) => (v.trim() === '' ? 0 : toMinorUnits(v, currency));
  const [min, max] = [amount(f.min), amount(f.max)];
  const timeValue = /^\d+$/.test(f.time.trim()) ? Number(f.time) * Number(f.unit) : null;
  const costBps = percentToBps(f.cost);
  const today = new Date().toISOString().slice(0, 10);

  const problems = [
    f.routeName.trim().length < 2 ? 'Name the current route' : null,
    min === null || max === null ? `Amounts are in ${currency}, e.g. 20000` : null,
    max && min !== null && max <= min ? 'The band’s upper bound must be above its lower bound' : null,
    !timeValue ? 'Settlement time is a whole number' : null,
    costBps === null ? 'Cost is a percentage from 0 to 100, at most 2 decimals' : null,
    f.source.trim().length < 2 ? 'Say where the measurement comes from' : null,
    !f.measuredOn || f.measuredOn > today ? 'Give the date it was measured' : null,
  ].filter(Boolean) as string[];

  const submit = async () => {
    try {
      await save({
        id: baseline?.id,
        corridorId: corridor.id,
        minAmount: min ?? 0,
        maxAmount: max ?? 0,
        routeName: f.routeName.trim(),
        settlementTimeMinutes: timeValue ?? 0,
        totalCostBps: costBps ?? 0,
        source: f.source.trim(),
        measuredOn: f.measuredOn,
      }).unwrap();
      toast.success('Baseline saved.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>
            {baseline ? 'Edit baseline' : 'Add a baseline'} · {corridor.srcCountry} → {corridor.dstCountry}
          </DialogTitle>
          <DialogDescription>What sending this money takes and costs today, without EasyPay. Leave the band empty to cover all amounts.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5 sm:col-span-2">
            <Label htmlFor="b-route">Current route</Label>
            <Input id="b-route" value={f.routeName} maxLength={200} onChange={(e) => set('routeName', e.target.value)} placeholder="e.g. Bank wire via correspondent" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="b-min">Amounts from ({currency})</Label>
            <Input id="b-min" inputMode="decimal" value={f.min} onChange={(e) => set('min', e.target.value)} placeholder="0" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="b-max">Up to, not including ({currency})</Label>
            <Input id="b-max" inputMode="decimal" value={f.max} onChange={(e) => set('max', e.target.value)} placeholder="No upper bound" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="b-time">Settlement time</Label>
            <div className="flex gap-2">
              <Input id="b-time" inputMode="numeric" value={f.time} onChange={(e) => set('time', e.target.value)} placeholder="3" />
              <Select value={f.unit} onValueChange={(v) => set('unit', String(v))} items={TIME_UNITS}>
                <SelectTrigger className="w-28" aria-label="Unit">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {TIME_UNITS.map((u) => (
                    <SelectItem key={u.value} value={u.value}>
                      {u.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="b-cost">All-in cost (% of amount)</Label>
            <Input id="b-cost" inputMode="decimal" value={f.cost} onChange={(e) => set('cost', e.target.value)} placeholder="e.g. 8.5" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="b-source">Source</Label>
            <Input id="b-source" value={f.source} maxLength={200} onChange={(e) => set('source', e.target.value)} placeholder="e.g. Immersion week 2 survey" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="b-date">Measured on</Label>
            <Input id="b-date" type="date" max={today} value={f.measuredOn} onChange={(e) => set('measuredOn', e.target.value)} />
          </div>
        </div>
        {problems.length > 0 && <p className="text-sm text-muted-foreground">{problems[0]}.</p>}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={problems.length > 0 || isLoading}>
            {isLoading ? 'Saving…' : 'Save baseline'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
