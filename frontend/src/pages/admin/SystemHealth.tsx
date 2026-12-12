import type { ColumnDef } from '@tanstack/react-table';
import { AlertTriangle, CheckCircle2, RefreshCcw, XCircle } from 'lucide-react';
import { useMemo } from 'react';
import { DataTable, DateTime, ErrorState, PageHeader, PageLoader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { useGetSystemHealthQuery, type ComponentHealth, type HealthStatus } from '@/services/api/adminApi';

const REFRESH_MS = 30_000;

const STATUS: Record<HealthStatus, { label: string; tone: 'success' | 'warning' | 'danger' | 'neutral'; rank: number }> = {
  down: { label: 'Down', tone: 'danger', rank: 0 },
  slow: { label: 'Slow', tone: 'warning', rank: 1 },
  unchecked: { label: 'Not checked', tone: 'neutral', rank: 2 },
  ok: { label: 'Up', tone: 'success', rank: 3 },
};

const CHECK: Record<ComponentHealth['check'], string> = {
  postgres: 'Runs a query',
  redis: 'Ping',
  http: 'Health endpoint',
  tcp: 'Port accepts connections',
  none: 'None',
};

const GROUPS: { group: ComponentHealth['group']; title: string; description: string }[] = [
  { group: 'infrastructure', title: 'Infrastructure', description: 'Storage and messaging every service depends on.' },
  { group: 'service', title: 'Services', description: 'Port checks show a service is listening, not that it works end to end.' },
  { group: 'worker', title: 'Workers', description: 'Background consumers.' },
];

function Summary({ components, slowMs }: { components: ComponentHealth[]; slowMs: number }) {
  const of = (s: HealthStatus) => components.filter((c) => c.status === s);
  const down = of('down');
  const criticalDown = down.filter((c) => c.critical);
  const slow = of('slow');
  const unchecked = of('unchecked');
  const names = (cs: ComponentHealth[]) => cs.map((c) => c.name).join(', ');

  const state = criticalDown.length
    ? { tone: 'danger', Icon: XCircle, title: 'Payments are affected', text: `${names(criticalDown)} ${criticalDown.length === 1 ? 'is' : 'are'} down, and payments depend on ${criticalDown.length === 1 ? 'it' : 'them'}.` }
    : down.length
      ? { tone: 'warning', Icon: AlertTriangle, title: 'Partly degraded', text: `${names(down)} ${down.length === 1 ? 'is' : 'are'} down. Payments are not affected.` }
      : slow.length
        ? { tone: 'warning', Icon: AlertTriangle, title: 'Up, some slow', text: `${names(slow)} took longer than ${slowMs} ms to answer.` }
        : { tone: 'success', Icon: CheckCircle2, title: 'All systems up', text: `${components.length - unchecked.length} components answered.` };

  return (
    <div
      role="status"
      className={cn(
        'flex items-start gap-3 rounded-xl border p-4',
        state.tone === 'danger' && 'border-destructive/30 bg-destructive/5',
        state.tone === 'warning' && 'border-warning/40 bg-warning/10',
        state.tone === 'success' && 'border-success/30 bg-success/5',
      )}
    >
      <state.Icon
        className={cn('mt-0.5 size-5 shrink-0', state.tone === 'danger' ? 'text-destructive' : state.tone === 'warning' ? 'text-warning' : 'text-success')}
        aria-hidden
      />
      <div className="grid gap-0.5">
        <p className="font-medium">{state.title}</p>
        <p className="text-sm text-muted-foreground">
          {state.text}
          {unchecked.length > 0 && ` ${names(unchecked)} cannot be checked from here.`}
        </p>
      </div>
    </div>
  );
}

export default function SystemHealth() {
  const health = useGetSystemHealthQuery(undefined, { pollingInterval: REFRESH_MS, refetchOnFocus: true });

  const columns = useMemo<ColumnDef<ComponentHealth>[]>(
    () => [
      {
        accessorKey: 'name',
        header: 'Component',
        meta: { primary: true },
        cell: ({ row }) => (
          <span className="grid">
            <span className="font-medium">{row.original.name}</span>
            {row.original.critical && <span className="text-xs text-muted-foreground">Payments depend on it</span>}
          </span>
        ),
      },
      {
        accessorKey: 'status',
        header: 'Status',
        cell: ({ row }) => {
          const c = row.original;
          return (
            <span className="grid justify-items-start gap-1">
              <StatusBadge status={STATUS[c.status].label} tone={STATUS[c.status].tone} />
              {c.detail && c.status === 'down' && <span className="font-mono text-xs text-muted-foreground">{c.detail}</span>}
            </span>
          );
        },
      },
      {
        accessorKey: 'latencyMs',
        header: 'Answered in',
        cell: ({ row }) =>
          row.original.latencyMs === null ? <span className="text-muted-foreground">—</span> : <span className="tabular-nums">{row.original.latencyMs} ms</span>,
      },
      {
        accessorKey: 'check',
        header: 'Check',
        meta: { hideOnMobile: true },
        cell: ({ row }) => <span className="text-sm text-muted-foreground">{row.original.check === 'none' ? row.original.detail : CHECK[row.original.check]}</span>,
      },
    ],
    [],
  );

  if (health.isLoading) return <PageLoader />;
  if (health.error || !health.data) return <ErrorState error={health.error} onRetry={health.refetch} />;
  const { components, checkedAt, slowMs } = health.data;
  const sorted = [...components].sort((a, b) => STATUS[a.status].rank - STATUS[b.status].rank);

  return (
    <>
      <PageHeader
        title="System health"
        description={
          <>
            Checked <DateTime value={checkedAt} />. Refreshes every {REFRESH_MS / 1000} s.
          </>
        }
        actions={
          <Button variant="outline" onClick={health.refetch} disabled={health.isFetching}>
            <RefreshCcw className={cn('size-4', health.isFetching && 'animate-spin')} aria-hidden /> {health.isFetching ? 'Checking…' : 'Check now'}
          </Button>
        }
      />
      <Summary components={components} slowMs={slowMs} />
      {GROUPS.map(({ group, title, description }) => {
        const rows = sorted.filter((c) => c.group === group);
        if (!rows.length) return null;
        return (
          <Panel key={group} title={title} description={description} className="mt-6" flush>
            <DataTable columns={columns} data={rows} getRowId={(c) => c.id} className="rounded-none border-0" />
          </Panel>
        );
      })}
    </>
  );
}
