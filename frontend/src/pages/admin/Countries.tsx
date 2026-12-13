import type { ColumnDef } from '@tanstack/react-table';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { useSearchParams } from 'react-router-dom';
import { ANY, DataTable, DateTime, FilterBar, FilterSelect, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Textarea } from '@/components/ui/textarea';
import { describeError } from '@/lib/errors';
import type { Tone } from '@/lib/status';
import { useGetCountriesQuery, useGetCountryHistoryQuery, useUpdateCountryMutation, type Country, type CountryStatus } from '@/services/api/adminApi';

const MIN_REASON = 5;
const MAX_REASON = 500;
const MAX_NOTE = 2000;
const HISTORY_LIMIT = 20;

type Option = { value: string; label: string };

const STATUSES: (Option & { value: CountryStatus; tone: Tone })[] = [
  { value: 'DISABLED', label: 'Off', tone: 'neutral' },
  { value: 'TEST_ONLY', label: 'Test only', tone: 'warning' },
  { value: 'LIVE', label: 'Live', tone: 'success' },
];
const NOT_REVIEWED: Option = { value: 'UNKNOWN', label: 'Not reviewed' };
const PAPSS: Option[] = [NOT_REVIEWED, { value: 'NONE', label: 'Not a member' }, { value: 'ONBOARDING', label: 'Onboarding' }, { value: 'LIVE', label: 'Live' }];
const FX_REGIMES: Option[] = [NOT_REVIEWED, { value: 'FREE', label: 'Free' }, { value: 'MANAGED', label: 'Managed' }, { value: 'CONTROLLED', label: 'Controlled' }];
const LICENCES: Option[] = [NOT_REVIEWED, { value: 'PARTNER', label: 'Licensed partner' }, { value: 'OWN', label: 'Own licence' }, { value: 'SPONSOR_BANK', label: 'Sponsor bank' }];
const RESIDENCY: Option[] = [NOT_REVIEWED, { value: 'NONE', label: 'No restriction' }, { value: 'REGION', label: 'Within the region' }, { value: 'IN_COUNTRY', label: 'In the country' }];

const WEEK_DAYS: Option[] = [
  { value: 'MON', label: 'Mon' },
  { value: 'TUE', label: 'Tue' },
  { value: 'WED', label: 'Wed' },
  { value: 'THU', label: 'Thu' },
  { value: 'FRI', label: 'Fri' },
  { value: 'SAT', label: 'Sat' },
  { value: 'SUN', label: 'Sun' },
];

type Holiday = Country['holidays'][number];
const holidayText = (list: Holiday[]) => list.map((h) => `${h.date} ${h.name}`).join('\n');

/** One holiday per line: the date, then its name. null: a line is not readable. */
function parseHolidays(text: string): Holiday[] | null {
  const lines = text.split('\n').map((l) => l.trim()).filter(Boolean);
  const list = lines.map((l) => /^(\d{4}-\d{2}-\d{2})\s+(.+)$/.exec(l));
  return list.every((m) => m !== null) ? list.map((m) => ({ date: m[1], name: m[2] })) : null;
}

/** What must be known before a country can go live (routing-service enforces it). */
function missingForLive(c: Pick<Country, 'fxRegime' | 'licenceRoute' | 'licensee' | 'dataResidency' | 'holidays'>): string[] {
  const today = new Date().toISOString().slice(0, 10);
  return [
    c.fxRegime === NOT_REVIEWED.value ? 'FX regime' : null,
    c.licenceRoute === NOT_REVIEWED.value ? 'licence route' : null,
    !c.licensee.trim() ? 'licensee' : null,
    c.dataResidency === NOT_REVIEWED.value ? 'data residency' : null,
    !c.holidays.some((h) => h.date >= today) ? 'coming holidays' : null,
  ].filter((x): x is string => x !== null);
}

const FIELDS: { key: keyof Country; label: string; options?: Option[] }[] = [
  { key: 'status', label: 'Status', options: STATUSES },
  { key: 'currencies', label: 'Currencies' },
  { key: 'languages', label: 'Languages' },
  { key: 'regulator', label: 'Regulator' },
  { key: 'papssStatus', label: 'PAPSS', options: PAPSS },
  { key: 'fxRegime', label: 'FX regime', options: FX_REGIMES },
  { key: 'officialRateSource', label: 'Official rate source' },
  { key: 'fxNotes', label: 'FX notes' },
  { key: 'repatriationRules', label: 'Repatriation rules' },
  { key: 'licenceRoute', label: 'Licence route', options: LICENCES },
  { key: 'licensee', label: 'Licensee' },
  { key: 'dataResidency', label: 'Data residency', options: RESIDENCY },
  { key: 'businessDays', label: 'Business days' },
  { key: 'holidays', label: 'Holidays' },
];

function show(c: Country, f: (typeof FIELDS)[number]): string {
  const v = f.key === 'holidays' ? c.holidays.map((h) => `${h.date} ${h.name}`) : c[f.key];
  const text = Array.isArray(v) ? v.join(', ') : String(v ?? '');
  return f.options?.find((o) => o.value === text)?.label ?? (text || 'empty');
}

const splitCodes = (v: string) => v.split(/[\s,]+/).filter(Boolean);

function Status({ value }: { value: CountryStatus }) {
  const s = STATUSES.find((x) => x.value === value);
  return <StatusBadge status={s?.label ?? value} tone={s?.tone ?? 'neutral'} />;
}

export default function Countries() {
  const [params, setParams] = useSearchParams();
  const countries = useGetCountriesQuery();
  const [editing, setEditing] = useState<Country | null>(null);
  const status = params.get('status') ?? ANY;
  const q = params.get('q') ?? '';

  const setParam = (key: string, value: string) => {
    const next = new URLSearchParams(params);
    if (value && value !== ANY) next.set(key, value);
    else next.delete(key);
    setParams(next, { replace: true });
  };

  const rows = useMemo(() => {
    const term = q.trim().toLowerCase();
    return countries.data?.filter(
      (c) => (status === ANY || c.status === status) && (!term || [c.name, c.iso2, c.iso3, ...c.currencies].some((v) => v.toLowerCase().includes(term))),
    );
  }, [countries.data, status, q]);

  const columns = useMemo<ColumnDef<Country>[]>(
    () => [
      {
        accessorKey: 'name',
        header: 'Country',
        meta: { primary: true },
        cell: ({ row }) => (
          <span className="grid">
            <span className="font-medium">{row.original.name}</span>
            <span className="font-mono text-xs text-muted-foreground">
              {row.original.iso2} · +{row.original.phoneCode}
            </span>
          </span>
        ),
      },
      { accessorKey: 'status', header: 'Status', cell: ({ row }) => <Status value={row.original.status} /> },
      { id: 'currencies', header: 'Currencies', accessorFn: (c) => c.currencies.join(', '), cell: ({ getValue }) => <span className="text-sm">{getValue<string>()}</span> },
      {
        accessorKey: 'regulator',
        header: 'Regulator',
        meta: { hideOnMobile: true },
        cell: ({ row }) => <span className="text-sm">{row.original.regulator || '—'}</span>,
      },
      {
        id: 'ready',
        header: 'To review before live',
        meta: { hideOnMobile: true },
        accessorFn: (c) => missingForLive(c).length,
        cell: ({ row }) => {
          const missing = missingForLive(row.original);
          return <span className="text-sm text-muted-foreground">{missing.length ? missing.join(', ') : 'Nothing'}</span>;
        },
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <Button variant="outline" size="sm" aria-label={`Edit ${row.original.name}`} onClick={() => setEditing(row.original)}>
            Edit
          </Button>
        ),
      },
    ],
    [],
  );

  return (
    <>
      <PageHeader
        title="Countries"
        description="Where cross-border payments may start and end. Off stops every payment at once; Test only allows test payments; Live needs the legal review first."
      />
      <FilterBar
        search={q}
        onSearchChange={(v) => setParam('q', v)}
        searchPlaceholder="Country or currency"
        onReset={q || status !== ANY ? () => setParams({}, { replace: true }) : undefined}
      >
        <FilterSelect label="Status" value={status} onChange={(v) => setParam('status', v)} options={STATUSES} />
      </FilterBar>
      <DataTable
        columns={columns}
        data={rows}
        loading={countries.isLoading}
        error={countries.error}
        onRetry={countries.refetch}
        getRowId={(c) => c.iso2}
        empty={{ title: 'No country matches', description: 'Change the search or the status.' }}
      />
      <History names={countries.data} />
      {editing && <CountryDialog country={editing} onClose={() => setEditing(null)} />}
    </>
  );
}

function History({ names }: { names: Country[] | undefined }) {
  const history = useGetCountryHistoryQuery({ limit: HISTORY_LIMIT });
  const changes = history.data ?? [];
  return (
    <Panel title="Recent changes" description={`The last ${HISTORY_LIMIT} changes, newest first. Kept permanently.`} className="mt-6" flush>
      {history.error ? (
        <p className="p-4 text-sm text-muted-foreground sm:px-5">The history could not be loaded.</p>
      ) : changes.length === 0 ? (
        <p className="p-4 text-sm text-muted-foreground sm:px-5">{history.isLoading ? 'Loading…' : 'No changes recorded yet.'}</p>
      ) : (
        <ul className="divide-y">
          {changes.map((c) => {
            const diffs = FIELDS.filter((f) => show(c.before, f) !== show(c.after, f));
            return (
              <li key={c.id} className="grid gap-0.5 px-4 py-3 text-sm break-words sm:px-5">
                <span className="font-medium">{names?.find((n) => n.iso2 === c.country)?.name ?? c.country}</span>
                {diffs.length === 0 && <span className="text-muted-foreground">No field changed</span>}
                {diffs.map((f) => (
                  <span key={f.key}>
                    <span className="text-muted-foreground">{f.label}:</span> {show(c.before, f)} → {show(c.after, f)}
                  </span>
                ))}
                <span className="text-xs text-muted-foreground">
                  <DateTime value={c.changedAt} /> · by {c.actorId.slice(0, 8)} · {c.reason}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </Panel>
  );
}

function CountryDialog({ country, onClose }: { country: Country; onClose: () => void }) {
  const [save, { isLoading }] = useUpdateCountryMutation();
  const [f, setF] = useState({ ...country, currencies: country.currencies.join(', '), languages: country.languages.join(', '), holidays: holidayText(country.holidays) });
  const [reason, setReason] = useState('');
  const set = (key: keyof typeof f, value: string) => setF((x) => ({ ...x, [key]: value }));

  const holidays = parseHolidays(f.holidays);
  const missing = f.status === 'LIVE' ? missingForLive({ ...f, holidays: holidays ?? [] }) : [];
  const problem = !splitCodes(f.currencies).length
    ? 'At least one currency is required'
    : !splitCodes(f.languages).length
      ? 'At least one language is required'
      : !f.businessDays.length
        ? 'At least one business day is required'
        : !holidays
          ? 'Write each holiday on its own line, e.g. 2026-12-25 Christmas Day'
          : missing.length
        ? `Before going live, fill in: ${missing.join(', ')}`
        : reason.trim().length < MIN_REASON
          ? 'Give a reason'
          : null;

  const submit = async () => {
    try {
      await save({
        iso2: f.iso2,
        status: f.status,
        currencies: splitCodes(f.currencies),
        languages: splitCodes(f.languages),
        regulator: f.regulator,
        papssStatus: f.papssStatus,
        fxRegime: f.fxRegime,
        officialRateSource: f.officialRateSource.trim(),
        fxNotes: f.fxNotes,
        repatriationRules: f.repatriationRules,
        licenceRoute: f.licenceRoute,
        licensee: f.licensee,
        dataResidency: f.dataResidency,
        businessDays: f.businessDays,
        holidays: holidays ?? [],
        version: f.version,
        reason: reason.trim(),
      }).unwrap();
      toast.success(`${country.name} saved.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const select = (key: 'status' | 'papssStatus' | 'fxRegime' | 'licenceRoute' | 'dataResidency', label: string, options: Option[]) => (
    <div className="grid gap-1.5">
      <Label htmlFor={`co-${key}`}>{label}</Label>
      <Select value={f[key]} onValueChange={(v) => set(key, String(v))} items={options}>
        <SelectTrigger id={`co-${key}`} className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {options.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
  const input = (key: 'currencies' | 'languages' | 'regulator' | 'licensee' | 'officialRateSource', label: string, placeholder: string) => (
    <div className="grid gap-1.5">
      <Label htmlFor={`co-${key}`}>{label}</Label>
      <Input id={`co-${key}`} value={f[key]} maxLength={200} onChange={(e) => set(key, e.target.value)} placeholder={placeholder} />
    </div>
  );
  const note = (key: 'fxNotes' | 'repatriationRules', label: string) => (
    <div className="grid gap-1.5 sm:col-span-2">
      <Label htmlFor={`co-${key}`}>{label}</Label>
      <Textarea id={`co-${key}`} value={f[key]} maxLength={MAX_NOTE} rows={2} onChange={(e) => set(key, e.target.value)} />
    </div>
  );

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{country.name}</DialogTitle>
          <DialogDescription>
            {country.iso2} / {country.iso3} · +{country.phoneCode} · {country.timezone}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          {select('status', 'Status', STATUSES)}
          {select('papssStatus', 'PAPSS', PAPSS)}
          {input('currencies', 'Currencies, main first', 'KES, USD')}
          {input('languages', 'Languages, main first', 'en, sw')}
          {input('regulator', 'Regulator', 'Central bank')}
          {select('fxRegime', 'FX regime', FX_REGIMES)}
          {input('officialRateSource', 'Official rate to show, from', 'Not required')}
          {select('licenceRoute', 'Licence route', LICENCES)}
          {input('licensee', 'Licensee', 'Who holds the licence')}
          {select('dataResidency', 'Data residency', RESIDENCY)}
          <fieldset className="grid gap-1.5 sm:col-span-2">
            <legend className="mb-1.5 text-sm font-medium">Days banks work</legend>
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {WEEK_DAYS.map((d) => (
                <label key={d.value} className="flex items-center gap-2 text-sm">
                  <Checkbox
                    checked={f.businessDays.includes(d.value)}
                    onCheckedChange={(on) => setF((x) => ({ ...x, businessDays: on ? [...x.businessDays, d.value] : x.businessDays.filter((v) => v !== d.value) }))}
                  />
                  {d.label}
                </label>
              ))}
            </div>
          </fieldset>
          <div className="grid gap-1.5 sm:col-span-2">
            <Label htmlFor="co-holidays">Bank holidays, one per line</Label>
            <Textarea id="co-holidays" value={f.holidays} rows={4} onChange={(e) => set('holidays', e.target.value)} placeholder={'2026-12-25 Christmas Day\n2027-01-01 New Year'} />
            <p className="text-xs text-muted-foreground">No money is moved between banks on these days. Add the next year's before it starts.</p>
          </div>
          {note('fxNotes', 'FX notes')}
          {note('repatriationRules', 'Repatriation rules')}
          <div className="grid gap-1.5 sm:col-span-2">
            <Label htmlFor="co-reason">Reason</Label>
            <Textarea id="co-reason" value={reason} maxLength={MAX_REASON} rows={2} onChange={(e) => setReason(e.target.value)} placeholder="e.g. Legal review finished" />
            <p className="text-xs text-muted-foreground">At least {MIN_REASON} characters. Kept in the history with your user ID.</p>
          </div>
        </div>
        {problem && <p className="text-sm text-muted-foreground">{problem}.</p>}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={problem !== null || isLoading}>
            {isLoading ? 'Saving…' : 'Save'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
