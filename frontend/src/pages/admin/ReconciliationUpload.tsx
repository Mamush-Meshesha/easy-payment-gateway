import type { ColumnDef } from '@tanstack/react-table';
import { useMemo, useRef, useState } from 'react';
import toast from 'react-hot-toast';
import { useNavigate } from 'react-router-dom';
import { DataTable, DateTime, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { describeError } from '@/lib/errors';
import { formatNumber } from '@/lib/format';
import { isRunning, jobTone, REFRESH_WHILE_RUNNING_MS, STATEMENT_COLUMNS } from '@/lib/reconciliation';
import { humanizeStatus } from '@/lib/status';
import {
  useGetProvidersQuery,
  useGetReconciliationJobsQuery,
  useUploadStatementMutation,
  type ReconciliationJob,
} from '@/services/api/adminApi';

const PAGE_SIZE = 25;

export default function ReconciliationUpload() {
  const navigate = useNavigate();
  const [page, setPage] = useState(1);
  const providers = useGetProvidersQuery();
  const [polling, setPolling] = useState(0);
  const jobs = useGetReconciliationJobsQuery({ limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }, { pollingInterval: polling });
  const running = Boolean(jobs.data?.some(isRunning));
  if ((running ? REFRESH_WHILE_RUNNING_MS : 0) !== polling) setPolling(running ? REFRESH_WHILE_RUNNING_MS : 0);

  const providerName = useMemo(() => {
    const byId = new Map((providers.data ?? []).map((p) => [p.id, p.name]));
    return (id: string) => byId.get(id) ?? 'Unknown provider';
  }, [providers.data]);

  const columns = useMemo<ColumnDef<ReconciliationJob>[]>(
    () => [
      {
        id: 'statement',
        header: 'Statement',
        meta: { primary: true },
        cell: ({ row }) => (
          <span className="grid">
            <span className="font-medium break-all">{row.original.fileName}</span>
            <span className="text-xs text-muted-foreground">{providerName(row.original.providerId)}</span>
          </span>
        ),
      },
      { accessorKey: 'uploadedAt', header: 'Uploaded', cell: ({ row }) => <DateTime value={row.original.uploadedAt} className="text-sm" /> },
      {
        accessorKey: 'status',
        header: 'Status',
        cell: ({ row }) => <StatusBadge status={isRunning(row.original) ? 'Matching' : humanizeStatus(row.original.status)} tone={jobTone(row.original.status)} />,
      },
      {
        id: 'matched',
        header: 'Matched',
        meta: { hideOnMobile: true },
        cell: ({ row }) => (
          <span className="text-sm tabular-nums">
            {formatNumber(row.original.matchedRecords)} <span className="text-muted-foreground">of {formatNumber(row.original.totalRecords)}</span>
          </span>
        ),
      },
      {
        accessorKey: 'exceptionRecords',
        header: 'Exceptions',
        cell: ({ row }) =>
          row.original.exceptionRecords > 0 ? (
            <StatusBadge status={formatNumber(row.original.exceptionRecords)} tone="danger" />
          ) : (
            <span className="text-sm text-muted-foreground">None</span>
          ),
      },
    ],
    [providerName],
  );

  return (
    <>
      <PageHeader title="Reconciliation" description="Match provider statements against the ledger, then resolve what does not match." />
      <UploadPanel onUploaded={(jobId) => navigate(`/admin/reconciliation/${jobId}`)} />
      <Panel title="Statements" description={running ? 'Matching in progress. This list refreshes on its own.' : 'Newest first. Open one to see its exceptions.'} className="mt-6" flush>
        <DataTable
          columns={columns}
          data={jobs.data}
          loading={jobs.isLoading}
          error={jobs.error}
          onRetry={jobs.refetch}
          getRowId={(j) => j.id}
          onRowClick={(j) => navigate(`/admin/reconciliation/${j.id}`)}
          pagination={{ page, onPageChange: setPage, hasNext: jobs.data?.length === PAGE_SIZE }}
          empty={{ title: 'No statements yet', description: 'Upload a provider statement to reconcile it.' }}
          className="rounded-none border-0"
        />
      </Panel>
    </>
  );
}

function UploadPanel({ onUploaded }: { onUploaded: (jobId: string) => void }) {
  const providers = useGetProvidersQuery();
  const [upload, { isLoading }] = useUploadStatementMutation();
  const [providerId, setProviderId] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const items = (providers.data ?? []).map((p) => ({ value: p.id, label: `${p.name} (${p.code})` }));

  const submit = async () => {
    if (!file) return;
    try {
      const { job_id } = await upload({ providerId, file }).unwrap();
      toast.success(`${file.name} uploaded. Matching has started.`);
      setFile(null);
      if (fileInput.current) fileInput.current.value = '';
      onUploaded(job_id);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Panel title="Upload a statement" description="A CSV export from the provider. The same file is only reconciled once.">
      <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] md:items-end">
        <div className="grid gap-1.5">
          <Label htmlFor="recon-provider">Provider</Label>
          <Select value={providerId} onValueChange={(v) => setProviderId(String(v))} items={items} disabled={providers.isLoading}>
            <SelectTrigger id="recon-provider" className="w-full">
              <SelectValue placeholder={providers.isError ? 'Providers could not be loaded' : 'Choose a provider'} />
            </SelectTrigger>
            <SelectContent>
              {items.map((p) => (
                <SelectItem key={p.value} value={p.value}>
                  {p.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="recon-file">Statement file</Label>
          <Input id="recon-file" ref={fileInput} type="file" accept=".csv,text/csv" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
        </div>
        <Button onClick={submit} disabled={!providerId || !file || isLoading}>
          {isLoading ? 'Uploading…' : 'Upload and match'}
        </Button>
      </div>
      <p className="mt-3 text-sm text-muted-foreground">
        Needs a header row with <code className="font-mono text-xs">{STATEMENT_COLUMNS.required.join(', ')}</code>; may also have{' '}
        <code className="font-mono text-xs">{STATEMENT_COLUMNS.optional.join(', ')}</code>. Amounts are decimals in the statement currency, e.g. 1250.50, without thousands separators.
      </p>
    </Panel>
  );
}
