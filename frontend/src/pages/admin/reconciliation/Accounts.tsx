import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { DataTable, DateTime, Money, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { usePartnerName } from '@/hooks/usePartnerName';
import { useSession } from '@/hooks/useSession';
import { wholeNumber } from '@/lib/compliance';
import { describeError } from '@/lib/errors';
import { formatNumber } from '@/lib/format';
import { periodOf, STATEMENT_COLUMNS, STATEMENT_FILES } from '@/lib/reconciliation';
import {
  useFetchStatementMutation,
  useGetPartnerAccountsQuery,
  useGetStatementsQuery,
  useSavePartnerAccountMutation,
  useUploadStatementMutation,
  type PartnerAccount,
  type PartnerStatement,
} from '@/services/api/reconciliationApi';
import { Actor, Field, FormDialog } from '../compliance/shared';
import { ReconciliationTabs } from './shared';

const STATEMENTS_SHOWN = 50;
const idOf = (a: { partner: string; currency: string }) => `${a.partner}:${a.currency}`;
const said = (s: PartnerStatement) => `${formatNumber(s.matched)} of ${formatNumber(s.lines)} lines match${s.breaks ? `, ${formatNumber(s.breaks)} to explain` : ''}.`;

/** Whether the partner, the statements added up, and our ledger say the same. */
function Balance({ a }: { a: PartnerAccount }) {
  if (!a.startsAt) return <span className="text-sm text-muted-foreground">No statement yet</span>;
  const same = (a.statementBalance ?? a.bookBalance) === a.bookBalance && (a.ledgerBalance ?? a.bookBalance) === a.bookBalance;
  return (
    <span className="grid justify-items-start gap-1">
      <Money amount={a.statementBalance ?? a.bookBalance} currency={a.currency} />
      {same ? (
        <span className="text-xs text-muted-foreground">{a.ledgerBalance === null ? 'Nothing booked yet' : 'Same in the ledger'}</span>
      ) : (
        <StatusBadge status="Differs from the ledger" tone="danger" />
      )}
    </span>
  );
}

export default function Accounts() {
  const { environment, isTest } = useSession();
  const partner = usePartnerName();
  const { data, isLoading, error, refetch } = useGetPartnerAccountsQuery(environment);
  const [fetchStatement, fetching] = useFetchStatementMutation();
  const [uploading, setUploading] = useState<PartnerAccount | null>(null);
  const [editing, setEditing] = useState<PartnerAccount | null>(null);

  const read = async (a: PartnerAccount) => {
    try {
      toast.success(said(await fetchStatement(a).unwrap()));
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const columns: ColumnDef<PartnerAccount>[] = [
    {
      id: 'account',
      header: 'Account',
      enableSorting: false,
      meta: { primary: true },
      cell: ({ row: { original: a } }) => (
        <span className="grid max-w-72 whitespace-normal">
          <span className="font-medium">{partner(a.partner)}</span>
          <span className="text-xs text-muted-foreground">
            {a.partner} · {a.currency}
          </span>
          {a.problem && <span className="text-xs text-destructive">{a.problem}</span>}
        </span>
      ),
    },
    {
      accessorKey: 'coveredTo',
      header: 'Statements until',
      enableSorting: false,
      cell: ({ row: { original: a } }) => (
        <span className="grid text-sm">
          {a.coveredTo ? <DateTime value={a.coveredTo} /> : 'Not started'}
          <span className="text-xs text-muted-foreground">{a.pull ? 'Fetched every day' : 'Uploaded by hand'}</span>
        </span>
      ),
    },
    { id: 'balance', header: 'Balance', enableSorting: false, cell: ({ row }) => <Balance a={row.original} /> },
    {
      accessorKey: 'waiting',
      header: 'Not on a statement',
      enableSorting: false,
      meta: { hideOnMobile: true },
      cell: ({ row: { original: a } }) => (
        <span className="grid text-sm tabular-nums">
          {formatNumber(a.waiting)}
          {a.oldestWaiting && (
            <span className="text-xs text-muted-foreground">
              since <DateTime value={a.oldestWaiting} />
            </span>
          )}
        </span>
      ),
    },
    {
      accessorKey: 'openBreaks',
      header: 'Breaks',
      enableSorting: false,
      cell: ({ row }) => (row.original.openBreaks ? <StatusBadge status={formatNumber(row.original.openBreaks)} tone="warning" /> : <span className="text-sm text-muted-foreground">None</span>),
    },
    {
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row: { original: a } }) => {
        const busy = fetching.isLoading && fetching.originalArgs && idOf(fetching.originalArgs) === idOf(a);
        return (
          <span className="flex flex-wrap gap-2">
            {a.pull && (
              <Button variant="outline" size="sm" disabled={fetching.isLoading} onClick={() => read(a)}>
                {busy ? 'Reading…' : 'Fetch now'}
              </Button>
            )}
            <Button variant="outline" size="sm" onClick={() => setUploading(a)}>
              Upload
            </Button>
            <Button variant="outline" size="sm" onClick={() => setEditing(a)}>
              Edit
            </Button>
          </span>
        );
      },
    },
  ];

  return (
    <>
      <PageHeader title="Accounts at partners" description={`Where our ${isTest ? 'test' : 'live'} money is, as the partners tell it. An account appears with its first payment, and is compared from its first statement on.`} />
      <ReconciliationTabs current="accounts" />
      <DataTable columns={columns} data={data} loading={isLoading} error={error} onRetry={refetch} getRowId={idOf} empty={{ title: 'No accounts', description: 'They appear when a payment goes through a partner.' }} />
      <Statements environment={environment} partner={partner} />
      {uploading && <UploadDialog a={uploading} name={partner(uploading.partner)} onClose={() => setUploading(null)} />}
      {editing && <EditDialog a={editing} name={partner(editing.partner)} onClose={() => setEditing(null)} />}
    </>
  );
}

function Statements({ environment, partner }: { environment: string; partner: (code: string) => string }) {
  const { data, isLoading, error, refetch } = useGetStatementsQuery({ environment, limit: STATEMENTS_SHOWN });
  const columns: ColumnDef<PartnerStatement>[] = [
    {
      id: 'statement',
      header: 'Statement',
      enableSorting: false,
      meta: { primary: true },
      cell: ({ row: { original: s } }) => (
        <span className="grid max-w-72 whitespace-normal">
          <span className="font-medium">
            {partner(s.partner)} · {s.currency}
          </span>
          <span className="text-xs break-all text-muted-foreground">
            {s.source === 'API' ? 'Fetched' : s.fileName || 'Uploaded'} by <Actor id={s.actorId} />
          </span>
        </span>
      ),
    },
    {
      accessorKey: 'from',
      header: 'Period',
      enableSorting: false,
      cell: ({ row: { original: s } }) => (
        <span className="grid text-sm">
          <DateTime value={s.from} />
          <span className="text-muted-foreground">
            to <DateTime value={s.to} />
          </span>
        </span>
      ),
    },
    {
      accessorKey: 'matched',
      header: 'Matched',
      enableSorting: false,
      cell: ({ row: { original: s } }) => (
        <span className="text-sm tabular-nums">
          {formatNumber(s.matched)} <span className="text-muted-foreground">of {formatNumber(s.lines)}</span>
        </span>
      ),
    },
    {
      accessorKey: 'breaks',
      header: 'Breaks found',
      enableSorting: false,
      cell: ({ row }) => (row.original.breaks ? <span className="tabular-nums">{formatNumber(row.original.breaks)}</span> : <span className="text-sm text-muted-foreground">None</span>),
    },
    {
      accessorKey: 'closingBalance',
      header: 'Closing balance',
      enableSorting: false,
      meta: { hideOnMobile: true },
      cell: ({ row: { original: s } }) => (s.closingBalance === null ? <span className="text-sm text-muted-foreground">Not given</span> : <Money amount={s.closingBalance} currency={s.currency} />),
    },
  ];
  return (
    <Panel title="Statements" description="The newest ones." className="mt-6" flush>
      <DataTable
        columns={columns}
        data={data}
        loading={isLoading}
        error={error}
        onRetry={refetch}
        getRowId={(s) => s.id}
        empty={{ title: 'No statements yet', description: 'Fetch or upload one for an account above.' }}
        className="rounded-none border-0"
      />
    </Panel>
  );
}

function UploadDialog({ a, name, onClose }: { a: PartnerAccount; name: string; onClose: () => void }) {
  const [upload, { isLoading }] = useUploadStatementMutation();
  const [file, setFile] = useState<File | null>(null);
  const [f, setF] = useState({ first: '', last: '', opening: '', closing: '' });
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF((x) => ({ ...x, [k]: e.target.value }));
  const halfPeriod = Boolean(f.first) !== Boolean(f.last);
  return (
    <FormDialog
      title={`Statement of ${name}, ${a.currency}`}
      description="CSV, MT940 or camt.053. All of it is used or nothing, and a period can be loaded once."
      busy={isLoading}
      ready={Boolean(file) && !halfPeriod && f.first <= f.last}
      save={async () => {
        const s = await upload({
          environment: a.environment, partner: a.partner, currency: a.currency, file: file!,
          ...periodOf(f.first, f.last), openingBalance: f.opening.trim() || undefined, closingBalance: f.closing.trim() || undefined,
        }).unwrap();
        toast.success(said(s));
      }}
      submitLabel="Load and compare"
      onClose={onClose}
    >
      <div className="grid gap-4">
        <div className="grid gap-1.5">
          <Label htmlFor="st-file">File</Label>
          <Input id="st-file" type="file" accept={STATEMENT_FILES} onChange={(e) => setFile(e.target.files?.[0] ?? null)} aria-describedby="st-file-hint" />
          <p id="st-file-hint" className="text-xs text-muted-foreground">
            {a.format ? (
              'A CSV is read with the columns set for this account.'
            ) : (
              <>
                A CSV needs the columns <code className="font-mono">{STATEMENT_COLUMNS.required.join(', ')}</code> and may have <code className="font-mono">{STATEMENT_COLUMNS.optional.join(', ')}</code>. Amounts like 1250.50.
              </>
            )}
          </p>
        </div>
        <fieldset className="grid grid-cols-2 gap-3">
          <legend className="mb-2 text-sm text-muted-foreground">Only if the file does not say it</legend>
          <Field id="st-first" label="First day (UTC)" type="date" value={f.first} onChange={set('first')} />
          <Field id="st-last" label="Last day (UTC)" type="date" value={f.last} onChange={set('last')} />
          <Field id="st-opening" label="Opening balance" inputMode="decimal" value={f.opening} onChange={set('opening')} />
          <Field id="st-closing" label="Closing balance" inputMode="decimal" value={f.closing} onChange={set('closing')} />
        </fieldset>
      </div>
    </FormDialog>
  );
}

function EditDialog({ a, name, onClose }: { a: PartnerAccount; name: string; onClose: () => void }) {
  const [save, { isLoading }] = useSavePartnerAccountMutation();
  const [f, setF] = useState({ late: String(a.lateAfterHours), pull: a.pull, format: a.format ?? '' });
  const late = wholeNumber(f.late);
  return (
    <FormDialog
      title={`${name}, ${a.currency}`}
      description="How the statements of this account are read."
      busy={isLoading}
      ready={late !== null}
      save={() => save({ environment: a.environment, partner: a.partner, currency: a.currency, lateAfterHours: late!, pull: f.pull, format: f.format.trim() }).unwrap()}
      saved="Account saved."
      onClose={onClose}
    >
      <div className="grid gap-4">
        <Field id="acc-late" label="Missing after (hours)" inputMode="numeric" value={f.late} onChange={(e) => setF((x) => ({ ...x, late: e.target.value }))} hint="How long a payment may take to appear on a statement." />
        <div className="flex items-center justify-between gap-4">
          <Label htmlFor="acc-pull">Fetch the statements every day</Label>
          <Switch id="acc-pull" checked={f.pull} onCheckedChange={(pull) => setF((x) => ({ ...x, pull }))} />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="acc-format">Columns of its CSV</Label>
          <Textarea id="acc-format" rows={6} className="font-mono text-xs" spellCheck={false} value={f.format} onChange={(e) => setF((x) => ({ ...x, format: e.target.value }))} placeholder='{"columns":{"references":["Receipt No."],"in":"Paid In","out":"Withdrawn","date":"Completion Time"},"thousands":",","dateLayout":"DD/MM/YYYY HH:mm:ss","timeZone":"Africa/Nairobi"}' aria-describedby="acc-format-hint" />
          <p id="acc-format-hint" className="text-xs text-muted-foreground">
            As JSON. Leave it empty for the standard columns, MT940 and camt.053.
          </p>
        </div>
      </div>
    </FormDialog>
  );
}
