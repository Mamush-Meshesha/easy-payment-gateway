import type { ColumnDef } from '@tanstack/react-table';
import { ArrowUp, X } from 'lucide-react';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { ANY, DataTable, FilterBar, FilterSelect, Money, PageHeader, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { describeError } from '@/lib/errors';
import { formatDateTime, toMajorUnits, toMinorUnits } from '@/lib/format';
import { humanizeStatus, type Tone } from '@/lib/status';
import { CAPABILITIES, useCertifyRailMutation, useGetProvidersQuery, useGetSchemesQuery, useSaveSchemeMutation, type CertifyResult, type Scheme, type SchemeRail } from '@/services/api/adminApi';
import { Field, FormDialog, SelectField } from './compliance/shared';

const MIN_REASON = 5;

const key = (s: Scheme) => `${s.code}/${s.currency}`;

/** Ready for real money: switched on, with a rail that is on and passed its conformance run. */
function readiness(s: Scheme): { value: string; label: string; tone: Tone } {
  if (!s.enabled) return { value: 'OFF', label: 'Off', tone: 'neutral' };
  if (s.rails.some((r) => r.enabled && r.certifiedAt)) return { value: 'LIVE', label: 'Ready for live', tone: 'success' };
  return { value: 'TEST', label: s.rails.length ? 'Rail not certified' : 'No rail yet', tone: 'warning' };
}
const READINESS = [
  { value: 'LIVE', label: 'Ready for live' },
  { value: 'TEST', label: 'Test only' },
  { value: 'OFF', label: 'Off' },
];

/** Every way to pay per country, and the partner connections (rails) that serve it. */
export default function Schemes() {
  const { data, isLoading, error, refetch } = useGetSchemesQuery();
  const [search, setSearch] = useState('');
  const [country, setCountry] = useState(ANY);
  const [state, setState] = useState(ANY);
  const [openKey, setOpenKey] = useState('');
  const open = data?.find((s) => key(s) === openKey); // the newest version of it

  const countries = useMemo(() => [...new Set((data ?? []).map((s) => s.country))].sort().map((c) => ({ value: c, label: c })), [data]);
  const words = search.trim().toLowerCase();
  const shown = data?.filter(
    (s) => (country === ANY || s.country === country) && (state === ANY || readiness(s).value === state) && (!words || `${s.name} ${s.code} ${s.rails.map((r) => r.rail).join(' ')}`.toLowerCase().includes(words)),
  );

  const columns: ColumnDef<Scheme>[] = [
    {
      accessorKey: 'name',
      header: 'Scheme',
      meta: { primary: true },
      cell: ({ row: { original: s } }) => (
        <span className="grid">
          <span className="font-medium">{s.name}</span>
          <span className="text-xs text-muted-foreground">
            {s.country} · {s.currency} · {humanizeStatus(s.type)}
          </span>
        </span>
      ),
    },
    { id: 'state', header: 'Status', accessorFn: (s) => readiness(s).label, cell: ({ row: { original: s } }) => <StatusBadge status={readiness(s).label} tone={readiness(s).tone} /> },
    {
      id: 'rails',
      header: 'Rails, best first',
      enableSorting: false,
      cell: ({ row: { original: s } }) =>
        s.rails.length ? (
          <span className="grid gap-0.5 text-xs">
            {s.rails.map((r) => (
              <span key={r.rail} className={r.enabled ? undefined : 'text-muted-foreground line-through'}>
                <span className="font-mono">{r.rail}</span> <span className="text-muted-foreground">{r.certifiedAt ? 'certified' : 'not certified'}</span>
              </span>
            ))}
          </span>
        ) : (
          <span className="text-xs text-muted-foreground">None</span>
        ),
    },
    {
      id: 'limits',
      header: 'Per payment',
      enableSorting: false,
      meta: { hideOnMobile: true },
      cell: ({ row: { original: s } }) =>
        s.minAmount || s.maxAmount ? (
          <span className="text-xs">
            {s.minAmount ? <Money amount={s.minAmount} currency={s.currency} /> : '0'} to {s.maxAmount ? <Money amount={s.maxAmount} currency={s.currency} /> : 'no limit'}
          </span>
        ) : (
          <span className="text-xs text-muted-foreground">No limit set</span>
        ),
    },
    {
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row: { original: s } }) => (
        <span className="flex justify-end">
          <Button variant="outline" size="sm" aria-label={`Edit ${s.name} in ${s.country}`} onClick={() => setOpenKey(key(s))}>
            Edit
          </Button>
        </span>
      ),
    },
  ];

  const filtered = search !== '' || country !== ANY || state !== ANY;
  return (
    <>
      <PageHeader title="Schemes & rails" description="Every wallet, bank and card scheme per country, and the partner connections that serve it. Live payments need a rail that passed its conformance run." />
      <FilterBar
        search={search}
        onSearchChange={setSearch}
        searchPlaceholder="Scheme or rail"
        onReset={
          filtered
            ? () => {
                setSearch('');
                setCountry(ANY);
                setState(ANY);
              }
            : undefined
        }
      >
        <FilterSelect label="Country" value={country} onChange={setCountry} options={countries} />
        <FilterSelect label="Status" value={state} onChange={setState} options={READINESS} />
      </FilterBar>
      <DataTable columns={columns} data={shown} loading={isLoading} error={error} onRetry={refetch} getRowId={key} empty={{ title: 'No scheme matches', description: 'Try another country or word.' }} />
      {open && <SchemeDialog scheme={open} onClose={() => setOpenKey('')} />}
    </>
  );
}

function SchemeDialog({ scheme, onClose }: { scheme: Scheme; onClose: () => void }) {
  const [save, { isLoading }] = useSaveSchemeMutation();
  const providers = useGetProvidersQuery().data ?? [];
  const [enabled, setEnabled] = useState(scheme.enabled);
  const [min, setMin] = useState(scheme.minAmount ? toMajorUnits(scheme.minAmount, scheme.currency) : '');
  const [max, setMax] = useState(scheme.maxAmount ? toMajorUnits(scheme.maxAmount, scheme.currency) : '');
  const [cutOff, setCutOff] = useState(scheme.cutOff ?? '');
  const [days, setDays] = useState(String(scheme.disputeResponseDays));
  const [capabilities, setCapabilities] = useState(scheme.capabilities);
  const [rails, setRails] = useState<SchemeRail[]>(scheme.rails);
  const [reason, setReason] = useState('');

  const minor = (v: string) => (v.trim() === '' ? 0 : toMinorUnits(v, scheme.currency));
  const minAmount = minor(min);
  const maxAmount = minor(max);
  const amountsOk = minAmount !== null && maxAmount !== null && (maxAmount === 0 || minAmount <= maxAmount);
  const ready = amountsOk && /^\d{1,3}$/.test(days) && Number(days) > 0 && reason.trim().length >= MIN_REASON;
  const free = providers.filter((p) => !rails.some((r) => r.rail === p.code));

  const submit = () =>
    save({
      ...scheme,
      enabled,
      minAmount: minAmount!,
      maxAmount: maxAmount!,
      cutOff: cutOff || null,
      disputeResponseDays: Number(days),
      capabilities,
      // A rail can do no more than the scheme.
      rails: rails.map((r) => ({ ...r, capabilities: r.capabilities.filter((c) => capabilities.includes(c)) })),
      reason: reason.trim(),
    }).unwrap();

  return (
    <FormDialog title={`${scheme.name}, ${scheme.country}`} description={`Paid in ${scheme.currency}. Changes apply to new payments at once.`} busy={isLoading} ready={ready} save={submit} saved={`${scheme.name} saved.`} onClose={onClose}>
      <div className="-mx-1 grid max-h-[60dvh] gap-4 overflow-y-auto px-1">
        <label className="flex items-center gap-2 text-sm font-medium">
          <Checkbox checked={enabled} onCheckedChange={(v) => setEnabled(v === true)} /> Switched on
        </label>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id="sc-min" label={`Least per payment (${scheme.currency})`} inputMode="decimal" value={min} placeholder="No limit" onChange={(e) => setMin(e.target.value)} />
          <Field id="sc-max" label={`Most per payment (${scheme.currency})`} inputMode="decimal" value={max} placeholder="No limit" onChange={(e) => setMax(e.target.value)} />
          <Field id="sc-cut" label="Cut-off, local time" type="time" value={cutOff} hint="Empty: day and night" onChange={(e) => setCutOff(e.target.value)} />
          <Field id="sc-days" label="Days to answer a dispute" inputMode="numeric" value={days} onChange={(e) => setDays(e.target.value)} />
        </div>
        <fieldset className="grid gap-2">
          <legend className="mb-2 text-sm font-medium">What it can do</legend>
          <div className="flex flex-wrap gap-x-4 gap-y-2">
            {CAPABILITIES.map((c) => (
              <label key={c} className="flex items-center gap-2 text-sm">
                <Checkbox checked={capabilities.includes(c)} onCheckedChange={(v) => setCapabilities((x) => (v === true ? [...x, c] : x.filter((y) => y !== c)))} /> {humanizeStatus(c)}
              </label>
            ))}
          </div>
        </fieldset>
        <section aria-label="Rails" className="grid gap-2">
          <h3 className="text-sm font-medium">Rails, best first</h3>
          {rails.length === 0 && <p className="text-sm text-muted-foreground">No partner serves it yet, so it works in the sandbox only.</p>}
          {rails.map((r, i) => {
            const saved = scheme.rails.find((x) => x.rail === r.rail);
            return (
            <div key={r.rail} className="grid gap-2 rounded-lg border p-3">
              <div className="flex items-center gap-2">
                <label className="flex min-w-0 flex-1 items-center gap-2 text-sm">
                  <Checkbox checked={r.enabled} onCheckedChange={(v) => setRails((x) => x.map((y) => (y.rail === r.rail ? { ...y, enabled: v === true } : y)))} />
                  <span className="truncate font-mono">{r.rail}</span>
                </label>
                <StatusBadge status={saved?.certifiedAt ? 'Certified' : 'Not certified'} tone={saved?.certifiedAt ? 'success' : 'warning'} />
                {i > 0 && (
                  <Button type="button" size="icon-sm" variant="ghost" aria-label={`Use ${r.rail} first`} onClick={() => setRails((x) => [r, ...x.filter((y) => y !== r)])}>
                    <ArrowUp />
                  </Button>
                )}
                <Button type="button" size="icon-sm" variant="ghost" aria-label={`Remove ${r.rail}`} onClick={() => setRails((x) => x.filter((y) => y !== r))}>
                  <X />
                </Button>
              </div>
              <p className="text-xs text-muted-foreground">
                {r.capabilities.map(humanizeStatus).join(', ') || 'Nothing'}
                {saved?.certifiedAt && ` · certified ${formatDateTime(saved.certifiedAt)}`}
              </p>
              {saved && <Certify scheme={scheme} rail={r.rail} />}
            </div>
            );
          })}
          {free.length > 0 && (
            <SelectField
              id="sc-add"
              label="Add a rail"
              value=""
              onChange={(rail) => rail && setRails((x) => [...x, { rail, capabilities, enabled: true, certifiedAt: null }])}
              items={free.map((p) => ({ value: p.code, label: `${p.name} (${p.code})` }))}
            />
          )}
        </section>
        <Field id="sc-reason" label="Reason" value={reason} maxLength={500} hint="Kept permanently with the change." onChange={(e) => setReason(e.target.value)} />
      </div>
    </FormDialog>
  );
}

/** Runs the conformance kit against answers captured from the partner; only its result certifies a rail. */
function Certify({ scheme, rail }: { scheme: Scheme; rail: string }) {
  const [certify, { isLoading }] = useCertifyRailMutation();
  const [result, setResult] = useState<CertifyResult | null>(null);
  const run = async () => {
    try {
      const r = await certify({ code: scheme.code, currency: scheme.currency, rail, reason: 'Conformance run from the admin console' }).unwrap();
      setResult(r);
      toast[r.certified ? 'success' : 'error'](r.certified ? `${rail} is certified.` : `${rail} is not certified.`);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };
  const problems = result?.checks.filter((c) => c.outcome !== 'PASS' || !c.recorded) ?? [];
  return (
    <div className="grid justify-items-start gap-2">
      <Button type="button" size="sm" variant="outline" disabled={isLoading} onClick={run}>
        {isLoading ? 'Checking…' : 'Run the conformance check'}
      </Button>
      {result && (
        <div role="status" className="text-xs text-muted-foreground">
          <p>{result.summary}</p>
          {problems.length > 0 && (
            <ul className="mt-1 list-disc ps-4">
              {problems.map((c) => (
                <li key={c.name + c.capability}>
                  {humanizeStatus(c.name)}: {c.outcome === 'PASS' ? 'passed, but not on an answer of the partner' : humanizeStatus(c.outcome).toLowerCase()}
                  {c.detail && `, ${c.detail}`}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}
