import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { DataTable, PageHeader, Panel } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { useSession } from '@/hooks/useSession';
import { isCountryCode, REPORT_KINDS, reportLabel } from '@/lib/compliance';
import { saveText } from '@/lib/download';
import { describeError } from '@/lib/errors';
import { useExportComplianceReportMutation, useGetCompliancePolicyQuery, useSaveReportFormatMutation, type CompliancePolicy, type ReportFormat } from '@/services/api/complianceApi';
import { ComplianceTabs, Field, FormDialog, SelectField } from './shared';

const DELIMITERS = [
  { value: ',', label: 'Comma' },
  { value: ';', label: 'Semicolon' },
  { value: '|', label: 'Bar' },
  { value: '\t', label: 'Tab' },
];
const DATES = [
  { value: 'ISO', label: '2026-12-31' },
  { value: 'DMY', label: '31/12/2026' },
  { value: 'YMD', label: '20261231' },
];
const day = (d: Date) => d.toISOString().slice(0, 10);

/** The whole month before this one. */
function lastMonth() {
  const now = new Date();
  const first = (back: number) => new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - back, 1));
  return { from: day(first(1)), to: day(new Date(first(0).getTime() - 86_400_000)) };
}

export default function Reports() {
  const policy = useGetCompliancePolicyQuery();
  const [format, setFormat] = useState<ReportFormat | 'new' | null>(null);
  const columns: ColumnDef<ReportFormat>[] = [
    { id: 'what', header: 'Report', accessorFn: (f) => f.country + f.kind, meta: { primary: true }, cell: ({ row }) => <span className="font-medium">{`${row.original.country}, ${reportLabel(row.original.kind).toLowerCase()}`}</span> },
    { id: 'columns', header: 'Columns', enableSorting: false, cell: ({ row }) => <span className="block max-w-96 text-sm whitespace-normal">{row.original.columns.map((c) => c.header + (c.required ? ' *' : '')).join(', ')}</span> },
    {
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row }) => (
        <Button variant="outline" size="sm" onClick={() => setFormat(row.original)}>
          Edit
        </Button>
      ),
    },
  ];
  return (
    <>
      <PageHeader title="Reports" description="For the authority or your licensee in a country. Who took out a report is kept, as it may say who paid." />
      <ComplianceTabs current="reports" />
      <div className="grid gap-6">
        <ExportPanel />
        <Panel
          title="Formats"
          description="The columns each country wants. A country without a format gets all fields with their own names."
          actions={
            <Button variant="outline" disabled={!policy.data} onClick={() => setFormat('new')}>
              Add a format
            </Button>
          }
          flush
        >
          <DataTable columns={columns} data={policy.data?.formats} loading={policy.isLoading} error={policy.error} onRetry={policy.refetch} getRowId={(f) => f.country + f.kind} className="rounded-none border-0" empty={{ title: 'No formats yet', description: 'Ask each licensee for the file it expects.' }} />
        </Panel>
      </div>
      {format && policy.data && <FormatDialog format={format === 'new' ? null : format} fields={policy.data.reportFields} onClose={() => setFormat(null)} />}
    </>
  );
}

function ExportPanel() {
  const { environment } = useSession();
  const [run, { isLoading }] = useExportComplianceReportMutation();
  const [f, setF] = useState({ country: '', kind: REPORT_KINDS[0].value, ...lastMonth() });
  const [problems, setProblems] = useState<string[]>([]);
  const set = (k: keyof typeof f, v: string) => setF((x) => ({ ...x, [k]: v }));
  const ready = isCountryCode(f.country) && !!f.from && !!f.to && f.from <= f.to;

  const submit = async () => {
    setProblems([]);
    try {
      // Both days count, in UTC.
      const to = new Date(`${f.to}T00:00:00Z`);
      to.setUTCDate(to.getUTCDate() + 1);
      const out = await run({ environment, country: f.country, kind: f.kind, from: `${f.from}T00:00:00Z`, to: to.toISOString() }).unwrap();
      if (out.problems.length) return setProblems(out.problems);
      saveText(out.content, out.fileName);
      toast.success(`${out.rows.toLocaleString()} rows.`);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Panel title="Take out a report" description={REPORT_KINDS.find((k) => k.value === f.kind)?.hint}>
      <div className="grid items-end gap-4 sm:grid-cols-2 lg:grid-cols-[2fr_1fr_1fr_1fr_auto]">
        <SelectField id="cx-kind" label="Report" value={f.kind} onChange={(v) => set('kind', v)} items={REPORT_KINDS} />
        <Field id="cx-country" label="Country" value={f.country} maxLength={2} onChange={(e) => set('country', e.target.value.toUpperCase())} placeholder="KE" />
        <Field id="cx-from" label="From" type="date" value={f.from} onChange={(e) => set('from', e.target.value)} />
        <Field id="cx-to" label="To" type="date" value={f.to} onChange={(e) => set('to', e.target.value)} />
        <Button onClick={submit} disabled={!ready || isLoading}>
          {isLoading ? 'Working…' : 'Download'}
        </Button>
      </div>
      {problems.length > 0 && (
        <div role="alert" className="mt-4 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
          <p className="font-medium">The file would not meet its format, so it was not made:</p>
          <ul className="mt-1 list-disc pl-4">
            {problems.map((p) => (
              <li key={p}>{p}</li>
            ))}
          </ul>
        </div>
      )}
    </Panel>
  );
}

/** One column per line: "Header = field", with * after a field that must not be empty. */
const toLines = (columns: ReportFormat['columns']) => columns.map((c) => `${c.header} = ${c.field}${c.required ? '*' : ''}`).join('\n');
function fromLines(text: string): ReportFormat['columns'] | null {
  const lines = text.split('\n').map((l) => l.trim()).filter(Boolean);
  const columns = lines.map((l) => /^(.+?)\s*=\s*(\w+)(\*?)$/.exec(l));
  return lines.length && columns.every(Boolean) ? columns.map((m) => ({ header: m![1], field: m![2], required: m![3] === '*' })) : null;
}

function FormatDialog({ format, fields, onClose }: { format: ReportFormat | null; fields: CompliancePolicy['reportFields']; onClose: () => void }) {
  const [save, { isLoading }] = useSaveReportFormatMutation();
  const [f, setF] = useState({ country: format?.country ?? '', kind: format?.kind ?? REPORT_KINDS[0].value, delimiter: format?.delimiter ?? ',', dateFormat: format?.dateFormat ?? 'ISO', columns: format ? toLines(format.columns) : '' });
  const set = (k: keyof typeof f, v: string) => setF((x) => ({ ...x, [k]: v }));
  const columns = fromLines(f.columns);
  const usable = Object.entries(fields).filter(([, kinds]) => kinds.split(/[\s,]+/).includes(f.kind)).map(([name]) => name).sort();
  return (
    <FormDialog
      title={format ? `${format.country}, ${reportLabel(format.kind).toLowerCase()}` : 'Add a format'}
      description="A report that lacks a value it must have is not made; you are told which rows."
      busy={isLoading}
      ready={isCountryCode(f.country) && columns !== null}
      save={() => save({ country: f.country, kind: f.kind, delimiter: f.delimiter, dateFormat: f.dateFormat, columns: columns! }).unwrap()}
      saved="Format saved."
      onClose={onClose}
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <Field id="cf-country" label="Country" value={f.country} maxLength={2} disabled={format !== null} onChange={(e) => set('country', e.target.value.toUpperCase())} placeholder="KE" />
        <SelectField id="cf-kind" label="Report" value={f.kind} disabled={format !== null} onChange={(v) => set('kind', v)} items={REPORT_KINDS} />
        <SelectField id="cf-delimiter" label="Between columns" value={f.delimiter} onChange={(v) => set('delimiter', v)} items={DELIMITERS} />
        <SelectField id="cf-dates" label="Dates" value={f.dateFormat} onChange={(v) => set('dateFormat', v)} items={DATES} />
        <div className="grid gap-1.5 sm:col-span-2">
          <Label htmlFor="cf-columns">Columns, one per line: header = field, with * if it must be there</Label>
          <Textarea id="cf-columns" rows={7} className="font-mono text-xs" value={f.columns} onChange={(e) => set('columns', e.target.value)} placeholder={'Reference = paymentId*\nCustomer = payerName*'} aria-describedby="cf-fields" />
          <p id="cf-fields" className="text-xs text-muted-foreground">
            Fields: {usable.join(', ')}
          </p>
        </div>
      </div>
    </FormDialog>
  );
}
