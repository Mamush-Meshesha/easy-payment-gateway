import type { ColumnDef } from '@tanstack/react-table';
import { useMemo, useState } from 'react';
import toast from 'react-hot-toast';
import { useSearchParams } from 'react-router-dom';
import { DataTable, DateTime, PageHeader, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { useSession } from '@/hooks/useSession';
import { DEFAULT_RANGE, RANGE_OPTIONS, rangeFor } from '@/lib/dates';
import { describeError } from '@/lib/errors';
import { formatNumber, formatPercent } from '@/lib/format';
import { providerRate } from '@/lib/payments';
import { humanizeStatus } from '@/lib/status';
import { useGetProvidersQuery, useSetProviderStatusMutation, type AdminProvider } from '@/services/api/adminApi';
import { useGetPaymentStatsQuery, type PaymentStats } from '@/services/api/paymentApi';

const MIN_REASON = 5;
const MAX_REASON = 500;

type Outcomes = PaymentStats['providers'][number];
type Row = AdminProvider & { outcomes: Outcomes | undefined };

/** A rail for many countries would fill the table with its currencies. */
const currencyList = (list: string[]) => (list.length > MAX_CURRENCIES ? `${list.length} currencies` : list.join(', ') || '—');
const MAX_CURRENCIES = 5;

const statusLabel = (p: AdminProvider) => (p.status === 'ACTIVE' ? 'Active' : 'Paused');

export default function ProvidersManagement() {
  const [params, setParams] = useSearchParams();
  const { isTest } = useSession();
  const rangeValue = params.get('range') ?? DEFAULT_RANGE;
  const { current } = useMemo(() => rangeFor(rangeValue), [rangeValue]);
  const providers = useGetProvidersQuery();
  const stats = useGetPaymentStatsQuery({ from: current.from.toISOString(), to: current.to.toISOString() });
  const [target, setTarget] = useState<AdminProvider | null>(null);

  const rows = useMemo<Row[] | undefined>(
    () => providers.data?.map((p) => ({ ...p, outcomes: stats.data?.providers.find((s) => s.providerId === p.id) })),
    [providers.data, stats.data],
  );

  const columns = useMemo<ColumnDef<Row>[]>(
    () => [
      {
        accessorKey: 'name',
        header: 'Provider',
        meta: { primary: true },
        cell: ({ row }) => (
          <span className="grid">
            <span className="font-medium">{row.original.name}</span>
            <span className="font-mono text-xs text-muted-foreground">{row.original.code}</span>
          </span>
        ),
      },
      {
        accessorKey: 'status',
        header: 'Status',
        cell: ({ row }) => {
          const p = row.original;
          return (
            <span className="grid justify-items-start gap-1">
              <StatusBadge status={statusLabel(p)} tone={p.status === 'ACTIVE' ? 'success' : 'warning'} />
              {p.status === 'INACTIVE' && p.statusReason && <span className="max-w-56 text-xs text-muted-foreground">{p.statusReason}</span>}
            </span>
          );
        },
      },
      {
        id: 'serving',
        header: 'Live · Test',
        enableSorting: false,
        meta: { hideOnMobile: true },
        cell: ({ row }) => (
          <span className="grid text-xs">
            <span className={row.original.liveEnabled ? 'font-medium' : 'text-muted-foreground'}>{row.original.liveEnabled ? 'Live enabled' : 'Live not configured'}</span>
            <span className="text-muted-foreground">{row.original.sandbox ? 'Test: own sandbox' : 'Test: simulated'}</span>
            {row.original.operations.length > 0 && (
              <span className="max-w-56 whitespace-normal text-muted-foreground">{row.original.operations.map(humanizeStatus).join(', ')}</span>
            )}
          </span>
        ),
      },
      {
        id: 'currencies',
        header: 'Currencies',
        enableSorting: false,
        meta: { hideOnMobile: true },
        accessorFn: (p) => p.currencies.join(' '),
        cell: ({ row }) => <span className="text-sm">{currencyList(row.original.currencies)}</span>,
      },
      {
        id: 'payments',
        header: 'Payments',
        accessorFn: (p) => p.outcomes?.totalCount ?? 0,
        cell: ({ row }) => <span className="tabular-nums">{formatNumber(row.original.outcomes?.totalCount ?? 0)}</span>,
      },
      {
        id: 'rate',
        header: 'Success rate',
        accessorFn: (p) => (p.outcomes ? (providerRate(p.outcomes) ?? -1) : -1),
        cell: ({ row }) => <span className="font-medium tabular-nums">{row.original.outcomes ? formatPercent(providerRate(row.original.outcomes)) : '—'}</span>,
      },
      {
        id: 'actions',
        header: '',
        enableSorting: false,
        cell: ({ row }) => (
          <Button
            variant="outline"
            size="sm"
            onClick={(e) => {
              e.stopPropagation();
              setTarget(row.original);
            }}
          >
            {row.original.status === 'ACTIVE' ? 'Pause' : 'Resume'}
          </Button>
        ),
      },
    ],
    [],
  );

  return (
    <>
      <PageHeader
        title="Providers"
        description={`The schemes that move the money. Payments and success rate: all merchants${isTest ? ', test data' : ', live'}.`}
        actions={
          <Tabs value={rangeValue} onValueChange={(v) => setParams({ range: String(v) }, { replace: true })}>
            <TabsList>
              {RANGE_OPTIONS.map((r) => (
                <TabsTrigger key={r.value} value={r.value} className="px-3">
                  {r.value}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
        }
      />
      <DataTable
        columns={columns}
        data={rows}
        loading={providers.isLoading}
        error={providers.error}
        onRetry={providers.refetch}
        getRowId={(p) => p.id}
        empty={{ title: 'No providers', description: 'provider-service seeds its catalog at startup.' }}
      />
      {stats.error && <p className="mt-3 text-sm text-muted-foreground">Payment numbers could not be loaded; the provider list is still current.</p>}
      {target && <StatusDialog provider={target} onClose={() => setTarget(null)} />}
    </>
  );
}

function StatusDialog({ provider, onClose }: { provider: AdminProvider; onClose: () => void }) {
  const [reason, setReason] = useState('');
  const [setStatus, { isLoading }] = useSetProviderStatusMutation();
  const pausing = provider.status === 'ACTIVE';
  const valid = reason.trim().length >= MIN_REASON;

  const submit = async () => {
    try {
      await setStatus({ id: provider.id, status: pausing ? 'INACTIVE' : 'ACTIVE', reason: reason.trim() }).unwrap();
      toast.success(`${provider.name} ${pausing ? 'paused' : 'resumed'}.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {pausing ? 'Pause' : 'Resume'} {provider.name}?
          </DialogTitle>
          <DialogDescription>
            {pausing
              ? 'New payments and payouts through it are refused, for every merchant, in test and live. Refunds and checks on pending payments still go through.'
              : 'It takes new payments and payouts again.'}
          </DialogDescription>
        </DialogHeader>
        {!pausing && provider.statusChangedAt && (
          <p className="text-sm text-muted-foreground">
            Paused <DateTime value={provider.statusChangedAt} />: {provider.statusReason}
          </p>
        )}
        <div className="grid gap-1.5">
          <Label htmlFor="provider-reason">Reason</Label>
          <Textarea
            id="provider-reason"
            value={reason}
            maxLength={MAX_REASON}
            rows={3}
            onChange={(e) => setReason(e.target.value)}
            placeholder={pausing ? 'e.g. Provider reports an outage' : 'e.g. Provider confirmed the outage is resolved'}
          />
          <p className="text-xs text-muted-foreground">At least {MIN_REASON} characters. Kept with the provider.</p>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button variant={pausing ? 'destructive' : 'default'} onClick={submit} disabled={!valid || isLoading}>
            {isLoading ? 'Saving…' : pausing ? 'Pause' : 'Resume'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
