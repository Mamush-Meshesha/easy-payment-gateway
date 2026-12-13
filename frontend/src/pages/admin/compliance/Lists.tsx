import type { ColumnDef } from '@tanstack/react-table';
import { useRef, useState, type FormEvent } from 'react';
import toast from 'react-hot-toast';
import { DataTable, DateTime, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Switch } from '@/components/ui/switch';
import { isCountryCode, LIST_FORMATS, wholeNumber } from '@/lib/compliance';
import { describeError } from '@/lib/errors';
import {
  useGetScreeningListsQuery,
  useRefreshScreeningListMutation,
  useSaveScreeningListMutation,
  useSearchScreeningNameMutation,
  type ListMatch,
  type ScreeningList,
} from '@/services/api/complianceApi';
import { ComplianceTabs, Field, FormDialog, SelectField } from './shared';

const MIN_THRESHOLD = 70;

function state(l: ScreeningList) {
  if (!l.enabled) return <StatusBadge status="Off" tone="neutral" />;
  if (l.stale) return <StatusBadge status="Too old: live payments stop" tone="danger" />;
  return <StatusBadge status={l.lastError ? 'Last read failed' : 'Up to date'} tone={l.lastError ? 'warning' : 'success'} />;
}

/** The lists names are compared with. */
export default function Lists() {
  const { data, isLoading, error, refetch } = useGetScreeningListsQuery();
  const [refresh, refreshing] = useRefreshScreeningListMutation();
  const [editing, setEditing] = useState<ScreeningList | 'new' | null>(null);
  const [uploading, setUploading] = useState<ScreeningList | null>(null);

  const read = async (l: ScreeningList) => {
    try {
      const out = await refresh({ code: l.code }).unwrap();
      toast.success(`${out.name}: ${out.entries.toLocaleString()} entries.`);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const columns: ColumnDef<ScreeningList>[] = [
    {
      accessorKey: 'code',
      header: 'List',
      meta: { primary: true },
      cell: ({ row: { original: l } }) => (
        <span className="grid max-w-80 whitespace-normal">
          <span className="font-medium">{l.code}</span>
          <span className="text-xs text-muted-foreground">
            {l.name}
            {l.countries.length > 0 && `, for ${l.countries.join(', ')}`}
          </span>
        </span>
      ),
    },
    { accessorKey: 'entries', header: 'Entries', cell: ({ row }) => <span className="tabular-nums">{row.original.entries.toLocaleString()}</span> },
    {
      id: 'state',
      header: 'Status',
      enableSorting: false,
      cell: ({ row: { original: l } }) => (
        <span className="grid max-w-72 justify-items-start gap-1 whitespace-normal">
          {state(l)}
          <span className="text-xs text-muted-foreground">{l.checkedAt ? <DateTime value={l.checkedAt} /> : 'Never read'}</span>
          {l.lastError && <span className="text-xs text-destructive">{l.lastError}</span>}
        </span>
      ),
    },
    { accessorKey: 'threshold', header: 'Likeness from', meta: { hideOnMobile: true }, cell: ({ row }) => `${row.original.threshold} of 100` },
    {
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row: { original: l } }) => {
        const busy = refreshing.isLoading && refreshing.originalArgs?.code === l.code;
        return (
          <span className="flex flex-wrap gap-2">
            {l.url && (
              <Button variant="outline" size="sm" disabled={refreshing.isLoading} onClick={() => read(l)}>
                {busy ? 'Reading…' : 'Read now'}
              </Button>
            )}
            <Button variant="outline" size="sm" onClick={() => setUploading(l)}>
              Upload
            </Button>
            <Button variant="outline" size="sm" onClick={() => setEditing(l)}>
              Edit
            </Button>
          </span>
        );
      },
    },
  ];

  return (
    <>
      <PageHeader
        title="Screening lists"
        description="Every payer who gives a name and every merchant is compared with these. They are read again every day; live payments stop when a list gets too old."
        actions={<Button onClick={() => setEditing('new')}>Add a list</Button>}
      />
      <ComplianceTabs current="lists" />
      <DataTable columns={columns} data={data} loading={isLoading} error={error} onRetry={refetch} getRowId={(l) => l.code} empty={{ title: 'No lists', description: 'Without a list no live payment is made.' }} />
      <SearchPanel />
      {editing && <ListDialog list={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}
      {uploading && <UploadDialog list={uploading} onClose={() => setUploading(null)} />}
    </>
  );
}

const matchColumns: ColumnDef<ListMatch>[] = [
  { accessorKey: 'name', header: 'Listed name', meta: { primary: true } },
  { accessorKey: 'list', header: 'List' },
  { id: 'born', header: 'Born', enableSorting: false, cell: ({ row }) => row.original.birthYears.join(', ') || 'Not given' },
  { accessorKey: 'score', header: 'Likeness', cell: ({ row }) => `${row.original.score} of 100` },
];

function SearchPanel() {
  const [search, { data, isLoading, error }] = useSearchScreeningNameMutation();
  const [f, setF] = useState({ name: '', birthDate: '' });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (f.name.trim()) void search({ name: f.name.trim(), birthDate: f.birthDate || undefined });
  };
  return (
    <Panel title="Look up a name" description="As a payment would. A birth date leaves out people born in other years." className="mt-6">
      <form onSubmit={submit} className="grid items-end gap-3 sm:grid-cols-[2fr_1fr_auto]">
        <Field id="cs-name" label="Name" value={f.name} maxLength={200} onChange={(e) => setF((x) => ({ ...x, name: e.target.value }))} />
        <Field id="cs-birth" label="Birth date (optional)" type="date" value={f.birthDate} onChange={(e) => setF((x) => ({ ...x, birthDate: e.target.value }))} />
        <Button type="submit" variant="outline" disabled={!f.name.trim() || isLoading}>
          {isLoading ? 'Looking…' : 'Look up'}
        </Button>
      </form>
      {(data || error) && (
        <div className="mt-4">
          <DataTable columns={matchColumns} data={data} error={error} getRowId={(m) => m.list + m.ref + m.name} empty={{ title: 'No name like this', description: 'A payment by this person would not be held for its name.' }} />
        </div>
      )}
    </Panel>
  );
}

function ListDialog({ list, onClose }: { list: ScreeningList | null; onClose: () => void }) {
  const [save, { isLoading }] = useSaveScreeningListMutation();
  const [f, setF] = useState({
    code: list?.code ?? '',
    name: list?.name ?? '',
    kind: list?.kind ?? 'SANCTIONS',
    format: list?.format ?? 'CSV',
    url: list?.url ?? '',
    countries: list?.countries.join(', ') ?? '',
    maxAgeHours: String(list?.maxAgeHours ?? 72),
    threshold: String(list?.threshold ?? 85),
    enabled: list?.enabled ?? true,
  });
  const set = (k: keyof typeof f, v: string | boolean) => setF((x) => ({ ...x, [k]: v }));
  const countries = f.countries.split(/[\s,]+/).filter(Boolean);
  const [age, threshold] = [wholeNumber(f.maxAgeHours), wholeNumber(f.threshold)];
  const ready = /^[A-Z0-9_]{1,20}$/.test(f.code) && !!f.name.trim() && countries.every(isCountryCode) && !!age && threshold !== null && threshold >= MIN_THRESHOLD && threshold <= 100 && (!f.url || f.url.startsWith('https://'));
  return (
    <FormDialog
      title={list ? list.code : 'Add a list'}
      description="For example a national list, or a provider's list of people in political office."
      busy={isLoading}
      ready={ready}
      save={() => save({ code: f.code, name: f.name.trim(), kind: f.kind as ScreeningList['kind'], format: f.format, url: f.url.trim() || null, countries, maxAgeHours: age!, threshold: threshold!, enabled: f.enabled }).unwrap()}
      saved="List saved."
      onClose={onClose}
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <Field id="cl-code" label="Code" value={f.code} maxLength={20} disabled={list !== null} onChange={(e) => set('code', e.target.value.toUpperCase())} placeholder="KE_NATIONAL" />
        <Field id="cl-name" label="Name" value={f.name} maxLength={120} onChange={(e) => set('name', e.target.value)} />
        <SelectField id="cl-kind" label="What it lists" value={f.kind} onChange={(v) => set('kind', v)} items={[{ value: 'SANCTIONS', label: 'Sanctioned people' }, { value: 'PEP', label: 'People in political office' }]} />
        <SelectField id="cl-format" label="File format" value={f.format} onChange={(v) => set('format', v)} items={LIST_FORMATS} />
        <Field id="cl-url" className="sm:col-span-2" label="Address of the file" value={f.url} onChange={(e) => set('url', e.target.value)} placeholder="https://" hint="Empty: you upload the file by hand." />
        <Field id="cl-age" label="Too old after (hours)" inputMode="numeric" value={f.maxAgeHours} onChange={(e) => set('maxAgeHours', e.target.value)} />
        <Field id="cl-threshold" label="Likeness from" inputMode="numeric" value={f.threshold} onChange={(e) => set('threshold', e.target.value)} hint={`${MIN_THRESHOLD} to 100. Lower finds more, also more people who are not meant.`} />
        <Field id="cl-countries" className="sm:col-span-2" label="Countries" value={f.countries} onChange={(e) => set('countries', e.target.value.toUpperCase())} placeholder="KE, UG" hint="Only their payments wait for this list when it is too old. Empty: all payments." />
        <label className="flex items-center gap-2 text-sm">
          <Switch checked={f.enabled} onCheckedChange={(v) => set('enabled', v)} /> In use
        </label>
      </div>
    </FormDialog>
  );
}

function UploadDialog({ list, onClose }: { list: ScreeningList; onClose: () => void }) {
  const [refresh, { isLoading }] = useRefreshScreeningListMutation();
  const file = useRef<HTMLInputElement>(null);
  const [chosen, setChosen] = useState(false);
  const [smaller, setSmaller] = useState(false);
  return (
    <FormDialog
      title={`Upload ${list.code}`}
      description={`The whole list, as ${LIST_FORMATS.find((f) => f.value === list.format)?.label ?? list.format}. It replaces the ${list.entries.toLocaleString()} entries in use.`}
      busy={isLoading}
      ready={chosen}
      save={async () => refresh({ code: list.code, content: await file.current!.files![0].text(), acceptSmaller: smaller }).unwrap()}
      saved="List read."
      submitLabel="Upload"
      onClose={onClose}
    >
      <div className="grid gap-4">
        <Field id="cu-file" ref={file} label="File" type="file" accept=".xml,.csv,.txt" onChange={(e) => setChosen(Boolean(e.target.files?.length))} />
        <label className="flex items-start gap-2 text-sm">
          <Checkbox checked={smaller} onCheckedChange={(v) => setSmaller(v === true)} className="mt-0.5" />
          <span>It may be much smaller than the one in use. Otherwise such a file is refused, because it is usually cut off.</span>
        </label>
      </div>
    </FormDialog>
  );
}
