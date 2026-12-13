import type { ColumnDef } from '@tanstack/react-table';
import { AlertTriangle, ArrowRight } from 'lucide-react';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { DataTable, DateTime, Money, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { CurrencySelect } from '@/components/common/CurrencySelect';
import { KycTierSelect } from '@/components/common/KycTierSelect';
import { saidDone } from '@/lib/approvals';
import { describeError } from '@/lib/errors';
import { formatDateTime, formatPercent, toMajorUnits, toMinorUnits } from '@/lib/format';
import {
  useGetCorridorsQuery,
  useGetCountriesQuery,
  useGetFxRatesQuery,
  useGetProvidersQuery,
  useSetFxRateMutation,
  useSetCorridorSpreadMutation,
  useRemoveFxRateSourceMutation,
  useUpsertCorridorMutation,
  type Corridor,
  type CorridorInput,
  type CorridorSpread,
  type FxRate,
  type FxRates,
  type FxRateSource,
} from '@/services/api/adminApi';
import { CurrencyPositions } from './network/CurrencyPositions';

/** A new rate this far from the current one needs an explicit confirmation (typo guard). */
const LARGE_RATE_CHANGE = 0.1;
const COUNTRY = /^[A-Z]{2}$/;
const DECIMAL = /^\d+(\.\d+)?$/;

/** The state of the FX rate a corridor converts at, as fx-service decides it: the pair itself, else through the pivot. */
function rateFor(c: Pick<Corridor, 'srcCurrency' | 'dstCurrency'>, fx: FxRates | undefined): { state: 'none' | 'missing' | 'stale' | 'ok'; pivot?: string } {
  if (c.srcCurrency === c.dstCurrency) return { state: 'none' };
  const pair = (a: string, b: string) => {
    const r = fx?.rates.find((x) => x.sourceCurrency === a && x.targetCurrency === b) ?? fx?.rates.find((x) => x.sourceCurrency === b && x.targetCurrency === a);
    return !r ? 'missing' : r.stale ? 'stale' : 'ok';
  };
  const direct = pair(c.srcCurrency, c.dstCurrency);
  if (direct !== 'missing' || !fx?.pivot) return { state: direct };
  const legs = [pair(c.srcCurrency, fx.pivot), pair(fx.pivot, c.dstCurrency)];
  return { state: legs.includes('missing') ? 'missing' : legs.includes('stale') ? 'stale' : 'ok', pivot: fx.pivot };
}

export default function NetworkConfig() {
  const corridors = useGetCorridorsQuery();
  const fx = useGetFxRatesQuery();
  const countries = useGetCountriesQuery();
  const [editing, setEditing] = useState<Corridor | 'new' | null>(null);
  const [rateEdit, setRateEdit] = useState<FxRate | 'new' | null>(null);

  const corridorColumns = useMemo<ColumnDef<Corridor>[]>(
    () => [
      {
        id: 'route',
        header: 'Route',
        meta: { primary: true },
        accessorFn: (c) => `${c.srcCountry}${c.dstCountry}`,
        cell: ({ row }) => {
          const c = row.original;
          return (
            <span className="grid">
              <span className="inline-flex items-center gap-1 font-medium">
                {c.srcCountry} <ArrowRight className="size-3.5 text-muted-foreground" aria-label="to" /> {c.dstCountry}
              </span>
              <span className="text-xs text-muted-foreground">
                {c.srcCurrency} → {c.dstCurrency}
              </span>
            </span>
          );
        },
      },
      {
        id: 'providers',
        header: 'Collect → pay out',
        enableSorting: false,
        meta: { hideOnMobile: true },
        cell: ({ row }) => (
          <span className="font-mono text-xs">
            {row.original.collectProvider} → {row.original.payoutProvider}
          </span>
        ),
      },
      {
        accessorKey: 'enabled',
        header: 'Status',
        cell: ({ row }) => {
          const c = row.original;
          const ends = countries.data?.filter((x) => x.iso2 === c.srcCountry || x.iso2 === c.dstCountry) ?? [];
          const off = ends.filter((x) => x.status === 'DISABLED');
          const today = new Date().toISOString().slice(0, 10);
          const unapproved = ends.some((x) => x.fxRegime === 'CONTROLLED') && (!c.fxApprovalRef || (c.fxApprovedUntil !== null && c.fxApprovedUntil < today));
          const note = unapproved
            ? 'Live payments stopped: the currency route has no valid approval'
            : off.length
            ? `Stopped: ${off.map((x) => x.name).join(' and ')} is switched off`
            : ends.some((x) => x.status === 'TEST_ONLY')
              ? 'Test payments only'
              : null;
          return (
            <span className="grid justify-items-start gap-1">
              <StatusBadge status={c.enabled ? 'Enabled' : 'Disabled'} tone={!c.enabled ? 'neutral' : off.length || unapproved ? 'danger' : 'success'} />
              {c.enabled && note && <span className="text-xs text-muted-foreground">{note}</span>}
            </span>
          );
        },
      },
      {
        id: 'fx',
        header: 'FX rate',
        enableSorting: false,
        cell: ({ row }) => {
          const r = rateFor(row.original, fx.data);
          if (r.state === 'none') return <span className="text-muted-foreground">Not needed</span>;
          if (r.state === 'missing') return <StatusBadge status="Missing" tone="danger" />;
          if (r.state === 'stale') return <StatusBadge status="Refused" tone="danger" />;
          const spread = fx.data?.spreads.find((x) => x.corridorId === row.original.id);
          if (!spread) return <StatusBadge status="No spread: refused" tone="danger" />;
          return (
            <span className="grid justify-items-start gap-1">
              <StatusBadge status="Current" tone="success" />
              <span className="text-xs text-muted-foreground">{formatPercent(spread.spreadBps / 10000, 2)} spread{r.pivot && `, via ${r.pivot}`}</span>
            </span>
          );
        },
      },
      {
        id: 'limits',
        header: 'Per payment',
        enableSorting: false,
        meta: { hideOnMobile: true },
        cell: ({ row }) => {
          const c = row.original;
          if (!c.minAmount && !c.maxAmount) return <span className="text-muted-foreground">Any amount</span>;
          return (
            <span className="text-sm">
              {c.minAmount ? <Money amount={c.minAmount} currency={c.srcCurrency} /> : 'Any'} – {c.maxAmount ? <Money amount={c.maxAmount} currency={c.srcCurrency} /> : 'any'}
            </span>
          );
        },
      },
      {
        id: 'today',
        header: 'Used today',
        accessorFn: (c) => (c.dailyLimit ? c.usedToday / c.dailyLimit : -1),
        cell: ({ row }) => {
          const c = row.original;
          if (!c.dailyLimit) return <span className="text-sm"><Money amount={c.usedToday} currency={c.srcCurrency} /> <span className="text-muted-foreground">· no limit</span></span>;
          const share = Math.min(c.usedToday / c.dailyLimit, 1);
          return (
            <span className="grid min-w-32 gap-1">
              <span className="text-sm">
                <Money amount={c.usedToday} currency={c.srcCurrency} /> <span className="text-muted-foreground">of <Money amount={c.dailyLimit} currency={c.srcCurrency} /></span>
              </span>
              <span className="h-1.5 rounded-full bg-muted" role="meter" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(share * 100)} aria-label="Daily limit used">
                <span className={`block h-full rounded-full ${share >= 0.9 ? 'bg-destructive' : 'bg-primary'}`} style={{ width: `${share * 100}%` }} />
              </span>
            </span>
          );
        },
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <Button variant="outline" size="sm" onClick={() => setEditing(row.original)}>
            Edit
          </Button>
        ),
      },
    ],
    [fx.data, countries.data],
  );

  const rateColumns = useMemo<ColumnDef<FxRate>[]>(
    () => [
      {
        id: 'pair',
        header: 'Pair',
        meta: { primary: true },
        accessorFn: (r) => `${r.sourceCurrency}${r.targetCurrency}`,
        cell: ({ row }) => (
          <span className="font-medium">
            {row.original.sourceCurrency} → {row.original.targetCurrency}
          </span>
        ),
      },
      { accessorKey: 'rate', header: 'Base rate', enableSorting: false, cell: ({ row }) => <span className="font-mono tabular-nums">{row.original.rate}</span> },
      {
        accessorKey: 'updatedAt',
        header: 'Set',
        cell: ({ row }) => (
          <span className="grid justify-items-start gap-1">
            <DateTime value={row.original.updatedAt} className="text-sm" />
            {row.original.stale && <StatusBadge status="Quotes refused" tone="danger" />}
            {row.original.reason && <span className="max-w-64 text-xs whitespace-normal text-muted-foreground">{row.original.reason}</span>}
          </span>
        ),
      },
      {
        accessorKey: 'source',
        header: 'Sources',
        enableSorting: false,
        meta: { hideOnMobile: true },
        cell: ({ row }) => <RateSources sources={row.original.sources} />,
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <Button variant="outline" size="sm" onClick={() => setRateEdit(row.original)}>
            Update
          </Button>
        ),
      },
    ],
    [],
  );

  const maxAgeHours = fx.data ? fx.data.maxRateAgeSeconds / 3600 : null;

  return (
    <>
      <PageHeader title="Corridors & FX" description="Cross-border routes, their limits, and the exchange rates they convert at. Enable a corridor for a merchant from the merchant's page." />

      <Panel
        title="Corridors"
        description="A payer in the first country pays in the first currency; the merchant is settled in the second. Limits are in the payer's currency."
        actions={<Button onClick={() => setEditing('new')}>Add corridor</Button>}
        flush
      >
        <DataTable
          columns={corridorColumns}
          data={corridors.data}
          loading={corridors.isLoading}
          error={corridors.error}
          onRetry={corridors.refetch}
          getRowId={(c) => c.id}
          empty={{ title: 'No corridors yet', description: 'Add one to accept payments across a border or currency.' }}
          className="rounded-none border-0"
        />
      </Panel>

      <Panel
        title="Exchange rates"
        description={
          fx.data
            ? `Payments get the base rate less their corridor's spread. The base rate is the median of the sources: at least ${fx.data.minSources} must be less than ${maxAgeHours} h old and within ${formatPercent(fx.data.outlierBandBps / 10000, 2)} of it, or cross-border payments on the pair are refused.${fx.data.pivot ? ` A pair no source gives is priced through ${fx.data.pivot}.` : ''}`
            : 'Base rates and their sources.'
        }
        actions={
          <Button variant="outline" onClick={() => setRateEdit('new')}>
            Set a rate
          </Button>
        }
        className="mt-6"
        flush
      >
        <DataTable
          columns={rateColumns}
          data={fx.data?.rates}
          loading={fx.isLoading}
          error={fx.error}
          onRetry={fx.refetch}
          getRowId={(r) => `${r.sourceCurrency}_${r.targetCurrency}`}
          empty={{ title: 'No rates yet', description: 'Cross-border payments need a rate for their currency pair.' }}
          className="rounded-none border-0"
        />
      </Panel>

      <CurrencyPositions />

      {editing && <CorridorDialog corridor={editing === 'new' ? null : editing} spread={editing === 'new' ? undefined : fx.data?.spreads.find((x) => x.corridorId === editing.id)} onClose={() => setEditing(null)} />}
      {rateEdit && fx.data && <RateDialog current={rateEdit === 'new' ? null : rateEdit} rates={fx.data.rates} onClose={() => setRateEdit(null)} />}
    </>
  );
}

/** Corridor times are stored in minutes and shown in hours. */
const hours = (minutes: number | undefined) => (minutes ? String(minutes / 60) : '');
const minutes = (h: string) => (h.trim() === '' ? 0 : Math.round(Number(h) * 60));

function CorridorDialog({ corridor, spread, onClose }: { corridor: Corridor | null; spread?: CorridorSpread; onClose: () => void }) {
  const providers = useGetProvidersQuery();
  const countries = useGetCountriesQuery();
  const [save, { isLoading: savingCorridor }] = useUpsertCorridorMutation();
  const [saveSpread, { isLoading: savingSpread }] = useSetCorridorSpreadMutation();
  const isLoading = savingCorridor || savingSpread;
  const editing = corridor !== null;
  const major = (minor: number | undefined, currency: string) => (minor ? toMajorUnits(minor, currency) : '');
  const [f, setF] = useState({
    srcCountry: corridor?.srcCountry ?? '',
    dstCountry: corridor?.dstCountry ?? '',
    srcCurrency: corridor?.srcCurrency ?? '',
    dstCurrency: corridor?.dstCurrency ?? '',
    collectProvider: corridor?.collectProvider ?? '',
    payoutProvider: corridor?.payoutProvider ?? '',
    enabled: corridor?.enabled ?? false,
    nettingEnabled: corridor?.nettingEnabled ?? false,
    minKycTier: corridor?.minKycTier ?? 1,
    min: major(corridor?.minAmount, corridor?.srcCurrency ?? ''),
    max: major(corridor?.maxAmount, corridor?.srcCurrency ?? ''),
    daily: major(corridor?.dailyLimit, corridor?.srcCurrency ?? ''),
    collectTimeout: hours(corridor?.collectTimeoutMin),
    payoutTimeout: hours(corridor?.payoutTimeoutMin),
    payoutRetries: String(corridor?.payoutRetries ?? 0),
    returnAfter: hours(corridor?.returnAfterMin),
    approval: corridor?.fxApprovalRef ?? '',
    approvedUntil: corridor?.fxApprovedUntil ?? '',
    spread: spread ? String(spread.spreadBps / 100) : '',
    minMargin: major(spread?.minMargin, corridor?.dstCurrency ?? ''),
    maxMargin: major(spread?.maxMargin, corridor?.dstCurrency ?? ''),
  });
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((x) => ({ ...x, [k]: v }));
  const amount = (v: string) => (v.trim() === '' ? 0 : toMinorUnits(v, f.srcCurrency));
  const [min, max, daily] = [amount(f.min), amount(f.max), amount(f.daily)];

  const [collectTimeoutMin, payoutTimeoutMin, returnAfterMin] = [f.collectTimeout, f.payoutTimeout, f.returnAfter].map(minutes);
  const payoutRetries = Number(f.payoutRetries);
  const converts = Boolean(f.srcCurrency && f.dstCurrency && f.srcCurrency !== f.dstCurrency);
  const spreadBps = DECIMAL.test(f.spread.trim()) ? Math.round(Number(f.spread) * 100) : null;
  const margin = (v: string) => (v.trim() === '' ? 0 : toMinorUnits(v, f.dstCurrency));
  const [minMargin, maxMargin] = [margin(f.minMargin), margin(f.maxMargin)];

  const controlled = (countries.data ?? []).filter((c) => c.fxRegime === 'CONTROLLED' && (c.iso2 === f.srcCountry || c.iso2 === f.dstCountry));

  const problems = [
    !COUNTRY.test(f.srcCountry) || !COUNTRY.test(f.dstCountry) ? 'Countries are two-letter codes, e.g. KE' : null,
    !f.srcCurrency || !f.dstCurrency ? 'Choose both currencies' : null,
    f.srcCountry && f.srcCountry === f.dstCountry && f.srcCurrency === f.dstCurrency ? 'A corridor crosses a border or a currency' : null,
    !f.collectProvider || !f.payoutProvider ? 'Choose both providers' : null,
    [min, max, daily].some((a) => a === null || a < 0) ? `Amounts are in ${f.srcCurrency || 'the payer currency'}, e.g. 1500.50` : null,
    min && max && min > max ? 'The minimum is above the maximum' : null,
    [collectTimeoutMin, payoutTimeoutMin, returnAfterMin].some((m) => !(m >= 0)) ? 'Times are in hours, e.g. 24' : null,
    converts && (spreadBps === null || spreadBps >= 10000) ? 'The FX spread is a percentage, e.g. 1.8 (0 for none)' : null,
    converts && [minMargin, maxMargin].some((m) => m === null || m < 0) ? `Margins are in ${f.dstCurrency}, e.g. 25.00` : null,
    converts && minMargin && maxMargin && minMargin > maxMargin ? 'The minimum margin is above the maximum' : null,
    f.enabled && controlled.length && !f.approval.trim() ? `The currency of ${controlled.map((c) => c.name).join(' and ')} is controlled: enter the approval of this route, or switch the corridor off` : null,
    !Number.isInteger(payoutRetries) || payoutRetries < 0 || payoutRetries > 20 ? 'Payout retries are 0 to 20' : null,
  ].filter(Boolean) as string[];

  const providerItems = (providers.data ?? []).map((p) => ({ value: p.code, label: `${p.name} (${p.code})${p.status === 'ACTIVE' ? '' : ' · paused'}` }));

  const submit = async () => {
    const body: CorridorInput = {
      srcCountry: f.srcCountry,
      dstCountry: f.dstCountry,
      srcCurrency: f.srcCurrency,
      dstCurrency: f.dstCurrency,
      collectProvider: f.collectProvider,
      payoutProvider: f.payoutProvider,
      enabled: f.enabled,
      nettingEnabled: f.nettingEnabled,
      minKycTier: f.minKycTier,
      minAmount: min ?? 0,
      maxAmount: max ?? 0,
      dailyLimit: daily ?? 0,
      collectTimeoutMin,
      payoutTimeoutMin,
      payoutRetries,
      returnAfterMin,
      fxApprovalRef: f.approval.trim(),
      fxApprovedUntil: f.approvedUntil || null,
    };
    try {
      const saved = await save(body).unwrap();
      if (converts) await saveSpread({ corridorId: saved.id, spreadBps: spreadBps ?? 0, minMargin: minMargin ?? 0, maxMargin: maxMargin ?? 0 }).unwrap();
      toast.success(`Corridor ${f.srcCountry} → ${f.dstCountry} saved.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const providerSelect = (id: string, key: 'collectProvider' | 'payoutProvider') => (
    <Select value={f[key]} onValueChange={(v) => set(key, String(v))} items={providerItems}>
      <SelectTrigger id={id} className="w-full">
        <SelectValue placeholder="Provider" />
      </SelectTrigger>
      <SelectContent>
        {providerItems.map((p) => (
          <SelectItem key={p.value} value={p.value}>
            {p.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{editing ? `Edit ${corridor.srcCountry} → ${corridor.dstCountry}` : 'Add a corridor'}</DialogTitle>
          <DialogDescription>
            {editing ? 'The route itself cannot change; add another corridor for a different route.' : 'Merchants cannot use it until you enable it for them on their page.'}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 *:min-w-0 *:grid-cols-1 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="c-src-country">Payer country</Label>
            <Input id="c-src-country" value={f.srcCountry} maxLength={2} disabled={editing} onChange={(e) => set('srcCountry', e.target.value.toUpperCase())} placeholder="KE" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-dst-country">Merchant country</Label>
            <Input id="c-dst-country" value={f.dstCountry} maxLength={2} disabled={editing} onChange={(e) => set('dstCountry', e.target.value.toUpperCase())} placeholder="ET" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-src-cur">Payer pays in</Label>
            <CurrencySelect id="c-src-cur" value={f.srcCurrency} onChange={(v) => set('srcCurrency', v)} disabled={editing} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-dst-cur">Merchant settled in</Label>
            <CurrencySelect id="c-dst-cur" value={f.dstCurrency} onChange={(v) => set('dstCurrency', v)} disabled={editing} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-collect">Collects from the payer</Label>
            {providerSelect('c-collect', 'collectProvider')}
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-payout">Pays out to the merchant</Label>
            {providerSelect('c-payout', 'payoutProvider')}
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-min">Minimum per payment</Label>
            <Input id="c-min" inputMode="decimal" value={f.min} onChange={(e) => set('min', e.target.value)} placeholder="No minimum" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-max">Maximum per payment</Label>
            <Input id="c-max" inputMode="decimal" value={f.max} onChange={(e) => set('max', e.target.value)} placeholder="No maximum" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-tier">Merchant tier for live payments</Label>
            <KycTierSelect id="c-tier" value={f.minKycTier} onChange={(v) => set('minKycTier', v)} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-daily">Daily limit (all merchants, UTC day)</Label>
            <Input id="c-daily" inputMode="decimal" value={f.daily} onChange={(e) => set('daily', e.target.value)} placeholder="No limit" />
          </div>
          {converts && (
            <div className="flex flex-wrap gap-4 sm:col-span-2">
              <div className="grid min-w-32 flex-1 gap-1.5">
                <Label htmlFor="c-spread">FX spread (%)</Label>
                <Input id="c-spread" inputMode="decimal" value={f.spread} onChange={(e) => set('spread', e.target.value)} placeholder="e.g. 1.8" />
              </div>
              <div className="grid min-w-32 flex-1 gap-1.5">
                <Label htmlFor="c-min-margin">Smallest margin ({f.dstCurrency})</Label>
                <Input id="c-min-margin" inputMode="decimal" value={f.minMargin} onChange={(e) => set('minMargin', e.target.value)} placeholder="None" />
              </div>
              <div className="grid min-w-32 flex-1 gap-1.5">
                <Label htmlFor="c-max-margin">Largest margin ({f.dstCurrency})</Label>
                <Input id="c-max-margin" inputMode="decimal" value={f.maxMargin} onChange={(e) => set('maxMargin', e.target.value)} placeholder="None" />
              </div>
            </div>
          )}
          {(controlled.length > 0 || f.approval) && (
            <>
              <div className="grid gap-1.5">
                <Label htmlFor="c-approval">Currency route approval</Label>
                <Input id="c-approval" value={f.approval} maxLength={100} onChange={(e) => set('approval', e.target.value)} placeholder="Reference of the approval" />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="c-approved-until">Approved until (empty = no end)</Label>
                <Input id="c-approved-until" type="date" value={f.approvedUntil} onChange={(e) => set('approvedUntil', e.target.value)} />
              </div>
            </>
          )}
          <div className="grid gap-1.5">
            <Label htmlFor="c-collect-timeout">Wait for a collection (hours)</Label>
            <Input id="c-collect-timeout" inputMode="decimal" value={f.collectTimeout} onChange={(e) => set('collectTimeout', e.target.value)} placeholder="24" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-payout-timeout">Wait for a payout (hours)</Label>
            <Input id="c-payout-timeout" inputMode="decimal" value={f.payoutTimeout} onChange={(e) => set('payoutTimeout', e.target.value)} placeholder="24" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-retries">Retries of a failed payout</Label>
            <Input id="c-retries" inputMode="numeric" value={f.payoutRetries} onChange={(e) => set('payoutRetries', e.target.value)} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="c-return">Return to the payer after (hours)</Label>
            <Input id="c-return" inputMode="decimal" value={f.returnAfter} onChange={(e) => set('returnAfter', e.target.value)} placeholder="72" />
          </div>
          <label className="flex items-center gap-2 text-sm">
            <Switch checked={f.enabled} onCheckedChange={(v) => set('enabled', v)} /> Enabled
          </label>
          <label className="flex items-center gap-2 text-sm">
            <Switch checked={f.nettingEnabled} onCheckedChange={(v) => set('nettingEnabled', v)} /> Settle by netting first
          </label>
        </div>
        {problems.length > 0 && <p className="text-sm text-muted-foreground">{problems[0]}.</p>}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={problems.length > 0 || isLoading}>
            {isLoading ? 'Saving…' : 'Save corridor'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

const SOURCE_STATE: Record<FxRateSource['state'], string | null> = { USED: null, STALE: 'too old', OUTLIER: 'too far from the others' };

function RateSources({ sources, onRemove }: { sources: FxRateSource[]; onRemove?: (s: FxRateSource) => void }) {
  return (
    <ul className="grid gap-1 text-sm">
      {sources.map((s) => (
        <li key={s.source} className="flex items-center justify-between gap-3">
          <span className={s.state === 'USED' ? undefined : 'text-muted-foreground'}>
            {s.source} <span className="font-mono tabular-nums">{s.rate}</span>
            <span className="block text-xs text-muted-foreground">
              {s.updatedBy ? 'set by an admin' : 'feed'}, {formatDateTime(s.observedAt)}
              {SOURCE_STATE[s.state] && `, not used: ${SOURCE_STATE[s.state]}`}
            </span>
          </span>
          {onRemove && (
            <Button type="button" variant="ghost" size="sm" onClick={() => onRemove(s)} aria-label={`Remove ${s.source}`}>
              Remove
            </Button>
          )}
        </li>
      ))}
    </ul>
  );
}

function RateDialog({ current, rates, onClose }: { current: FxRate | null; rates: FxRate[]; onClose: () => void }) {
  const [save, { isLoading }] = useSetFxRateMutation();
  const [source, setSource] = useState(current?.sourceCurrency ?? '');
  const [target, setTarget] = useState(current?.targetCurrency ?? '');
  const [rate, setRate] = useState('');
  const [from, setFrom] = useState('');
  const [remove, { isLoading: removing }] = useRemoveFxRateSourceMutation();
  const [confirmed, setConfirmed] = useState(false);

  const existing = rates.find((r) => r.sourceCurrency === source && r.targetCurrency === target) ?? null;
  const valid = DECIMAL.test(rate.trim()) && Number(rate) > 0;
  // Display only: the server does the exact math.
  const change = valid && existing ? Number(rate) / Number(existing.rate) - 1 : null;
  const large = change !== null && Math.abs(change) > LARGE_RATE_CHANGE;
  const ready = Boolean(source && target && source !== target && valid && from.trim() && (!large || confirmed));

  const removeSource = async (s: FxRateSource) => {
    if (!existing || removing) return;
    try {
      await remove({ source, target, name: s.source }).unwrap();
      toast.success(`${s.source} no longer counts for ${source} → ${target}.`);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const submit = async () => {
    try {
      saidDone(await save({ source, target, rate: rate.trim(), from: from.trim() }).unwrap(), `1 ${source} = ${rate.trim()} ${target} saved.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{current ? `Update ${current.sourceCurrency} → ${current.targetCurrency}` : 'Set an exchange rate'}</DialogTitle>
          <DialogDescription>The base (mid-market) rate one source gives. Payments use the median of the sources, from the next quote on; rates already locked for a payment keep theirs.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="r-src">From</Label>
            <CurrencySelect id="r-src" value={source} onChange={(v) => { setSource(v); setConfirmed(false); }} disabled={current !== null} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="r-tgt">To</Label>
            <CurrencySelect id="r-tgt" value={target} onChange={(v) => { setTarget(v); setConfirmed(false); }} disabled={current !== null} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="r-rate">1 {source || 'source'} =</Label>
            <Input id="r-rate" inputMode="decimal" value={rate} onChange={(e) => { setRate(e.target.value); setConfirmed(false); }} placeholder={existing?.rate ?? 'e.g. 0.8571'} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="r-from">Source of the rate</Label>
            <Input id="r-from" value={from} onChange={(e) => setFrom(e.target.value)} placeholder="e.g. nbe-indicative" />
          </div>
        </div>
        <div className="grid gap-1 text-sm text-muted-foreground">
          {existing && <p>Current: {existing.rate}{existing.stale ? ' (quotes refused)' : ''}.</p>}
        </div>
        {existing && existing.sources.length > 0 && <RateSources sources={existing.sources} onRemove={removeSource} />}
        {large && (
          <div role="alert" className="grid gap-2 rounded-lg border border-warning/40 bg-warning/10 p-3 text-sm">
            <p className="flex items-center gap-2 font-medium">
              <AlertTriangle className="size-4 text-warning" aria-hidden /> {change > 0 ? '+' : ''}
              {formatPercent(change, 1)} from the current rate
            </p>
            <label className="flex items-center gap-2">
              <Checkbox checked={confirmed} onCheckedChange={(v) => setConfirmed(Boolean(v))} /> I have checked this rate
            </label>
          </div>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={!ready || isLoading}>
            {isLoading ? 'Saving…' : 'Save rate'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
