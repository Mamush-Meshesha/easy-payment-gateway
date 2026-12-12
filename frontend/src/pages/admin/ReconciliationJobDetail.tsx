import type { ColumnDef } from '@tanstack/react-table';
import { ArrowLeft } from 'lucide-react';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { Link, useParams } from 'react-router-dom';
import { ANY, DataTable, DateTime, ErrorState, FilterBar, FilterSelect, KeyValueList, Money, PageHeader, PageLoader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { describeError } from '@/lib/errors';
import { formatNumber } from '@/lib/format';
import { EXCEPTION_HELP, isRunning, jobTone, REFRESH_WHILE_RUNNING_MS } from '@/lib/reconciliation';
import { humanizeStatus } from '@/lib/status';
import {
  useGetProvidersQuery,
  useGetReconciliationExceptionsQuery,
  useGetReconciliationJobQuery,
  useResolveReconciliationExceptionMutation,
  type ReconciliationException,
} from '@/services/api/adminApi';

const PAGE_SIZE = 50;
const MIN_REASON = 5;
const MAX_REASON = 1000;
/** Opens on what still needs someone. */
const DEFAULT_STATUS = 'UNRESOLVED';
const STATUSES = ['UNRESOLVED', 'RESOLVED'] as const;

function Amount({ amount, currency }: { amount: number | null; currency: string | null }) {
  if (amount === null || !currency) return <span className="text-muted-foreground">Not recorded</span>;
  return <Money amount={amount} currency={currency} />;
}

export default function ReconciliationJobDetail() {
  const { jobId = '' } = useParams();
  const [polling, setPolling] = useState(0);
  const job = useGetReconciliationJobQuery(jobId, { pollingInterval: polling });
  const running = Boolean(job.data && isRunning(job.data));
  if ((running ? REFRESH_WHILE_RUNNING_MS : 0) !== polling) setPolling(running ? REFRESH_WHILE_RUNNING_MS : 0);
  const providers = useGetProvidersQuery();
  const [status, setStatus] = useState<string>(DEFAULT_STATUS);
  const [page, setPage] = useState(1);
  const filter = status === ANY ? undefined : (status as ReconciliationException['status']);
  const exceptions = useGetReconciliationExceptionsQuery({ jobId, status: filter, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }, { skip: !job.data || running });
  const [resolving, setResolving] = useState<ReconciliationException | null>(null);

  const columns = useMemo<ColumnDef<ReconciliationException>[]>(
    () => [
      {
        id: 'transaction',
        header: 'Transaction',
        meta: { primary: true },
        cell: ({ row }) => (
          <span className="grid">
            <span className="font-mono text-xs break-all">{row.original.providerTransactionId}</span>
            <span className="text-xs text-muted-foreground">{humanizeStatus(row.original.exceptionType)}</span>
          </span>
        ),
      },
      {
        id: 'why',
        header: 'What does not match',
        meta: { hideOnMobile: true },
        cell: ({ row }) => <span className="text-sm text-muted-foreground">{EXCEPTION_HELP[row.original.exceptionType] ?? humanizeStatus(row.original.exceptionType)}</span>,
      },
      { id: 'provider', header: 'Provider says', cell: ({ row }) => <Amount amount={row.original.providerAmount} currency={row.original.providerCurrency} /> },
      { id: 'ledger', header: 'Ledger says', cell: ({ row }) => <Amount amount={row.original.ledgerAmount} currency={row.original.ledgerCurrency} /> },
      {
        accessorKey: 'status',
        header: 'Status',
        cell: ({ row }) => {
          const e = row.original;
          if (e.status === 'UNRESOLVED') {
            return (
              <Button variant="outline" size="sm" onClick={() => setResolving(e)}>
                Resolve
              </Button>
            );
          }
          return (
            <span className="grid justify-items-start gap-1">
              <StatusBadge status="Resolved" tone="success" />
              {e.resolution && (
                <span className="text-xs text-muted-foreground">
                  {e.resolution.reason}
                  {e.resolution.reference && ` · ${e.resolution.reference}`} · <DateTime value={e.resolution.at} />
                </span>
              )}
            </span>
          );
        },
      },
    ],
    [],
  );

  if (job.isLoading) return <PageLoader />;
  if (job.error || !job.data) return <ErrorState error={job.error} onRetry={job.refetch} />;
  const j = job.data;
  const provider = providers.data?.find((p) => p.id === j.providerId);

  return (
    <>
      <Link to="/admin/reconciliation" className="mb-3 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft className="size-4" aria-hidden /> Reconciliation
      </Link>
      <PageHeader title={<span className="break-all">{j.fileName}</span>} description={<StatusBadge status={running ? 'Matching' : humanizeStatus(j.status)} tone={jobTone(j.status)} />} />

      <Panel title="Statement">
        <KeyValueList
          items={[
            { label: 'Provider', value: provider ? `${provider.name} (${provider.code})` : 'Unknown provider' },
            { label: 'Uploaded', value: <DateTime value={j.uploadedAt} /> },
            { label: 'Records', value: formatNumber(j.totalRecords) },
            { label: 'Matched', value: running ? 'Matching…' : formatNumber(j.matchedRecords) },
            { label: 'Exceptions', value: running ? 'Matching…' : formatNumber(j.exceptionRecords) },
          ]}
        />
        {j.status === 'FAILED' && <p className="mt-3 text-sm text-destructive">Matching stopped part-way. The exceptions below may be incomplete; upload a corrected statement to run it again.</p>}
      </Panel>

      <Panel title="Exceptions" description="Each needs a reason when resolved. Resolving records who decided and why; it does not move money." className="mt-6" flush>
        <FilterBar
          className="px-4 pt-4"
          onReset={status !== DEFAULT_STATUS ? () => { setStatus(DEFAULT_STATUS); setPage(1); } : undefined}
        >
          <FilterSelect
            label="Status"
            value={status}
            onChange={(v) => { setStatus(v); setPage(1); }}
            options={STATUSES.map((s) => ({ value: s, label: humanizeStatus(s) }))}
          />
        </FilterBar>
        <DataTable
          columns={columns}
          data={running ? undefined : exceptions.data}
          loading={running || exceptions.isLoading}
          error={exceptions.error}
          onRetry={exceptions.refetch}
          getRowId={(e) => e.id}
          pagination={{ page, onPageChange: setPage, hasNext: exceptions.data?.length === PAGE_SIZE }}
          empty={
            status === DEFAULT_STATUS
              ? { title: 'Nothing left to resolve', description: 'Every line of this statement matches the ledger or has been resolved.' }
              : { title: 'No exceptions here' }
          }
          className="rounded-none border-0"
        />
      </Panel>

      {resolving && <ResolveDialog exception={resolving} onClose={() => setResolving(null)} />}
    </>
  );
}

function ResolveDialog({ exception, onClose }: { exception: ReconciliationException; onClose: () => void }) {
  const [resolve, { isLoading }] = useResolveReconciliationExceptionMutation();
  const [reason, setReason] = useState('');
  const [reference, setReference] = useState('');
  const length = reason.trim().length;
  const valid = length >= MIN_REASON && length <= MAX_REASON;

  const submit = async () => {
    try {
      await resolve({ id: exception.id, reason: reason.trim(), reference: reference.trim() }).unwrap();
      toast.success('Exception resolved.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Resolve {humanizeStatus(exception.exceptionType).toLowerCase()}</DialogTitle>
          <DialogDescription>
            <span className="font-mono text-xs break-all">{exception.providerTransactionId}</span>. {EXCEPTION_HELP[exception.exceptionType]} This cannot be undone.
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-1.5">
            <Label htmlFor="resolve-reason">Why it is resolved</Label>
            <Textarea id="resolve-reason" value={reason} maxLength={MAX_REASON} onChange={(e) => setReason(e.target.value)} placeholder="e.g. Provider settled it in the next batch" />
            <p className="text-xs text-muted-foreground">At least {MIN_REASON} characters. Kept with your name.</p>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="resolve-ref">Reference (optional)</Label>
            <Input id="resolve-ref" value={reference} onChange={(e) => setReference(e.target.value)} placeholder="Ticket, adjustment or provider case number" />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={!valid || isLoading}>
            {isLoading ? 'Resolving…' : 'Resolve'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
