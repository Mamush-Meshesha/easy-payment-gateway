import type { ColumnDef } from '@tanstack/react-table';
import { Plus, RotateCw, Trash2, Webhook } from 'lucide-react';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { Link } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Skeleton } from '@/components/ui/skeleton';
import { ConfirmDialog, DataTable, DateTime, EmptyState, ErrorState, KeyValueList, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { describeError } from '@/lib/errors';
import { formatDateTime } from '@/lib/format';
import {
  REPLAYABLE_STATUSES,
  useCreateWebhookEndpointMutation,
  useDeleteWebhookEndpointMutation,
  useGetWebhookDeliveriesQuery,
  useGetWebhookEndpointsQuery,
  useReplayWebhookDeliveryMutation,
  type CreatedWebhookEndpoint,
  type Environment,
  type WebhookDelivery,
  type WebhookEndpoint,
} from '@/services/api/developerApi';
import { OneTimeSecret } from './developers/OneTimeSecret';

const PAGE_SIZE = 25;

const columns: ColumnDef<WebhookDelivery>[] = [
  { accessorKey: 'eventType', header: 'Event', cell: ({ row }) => <span className="font-mono text-xs">{row.original.eventType}</span> },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  { accessorKey: 'attemptCount', header: 'Attempts', cell: ({ row }) => <span className="tabular-nums">{row.original.attemptCount}</span>, meta: { hideOnMobile: true } },
  { accessorKey: 'createdAt', header: 'Created', cell: ({ row }) => <DateTime value={row.original.createdAt} /> },
];

export default function WebhooksList() {
  const { user, environment } = useSession();
  const merchantId = user?.merchantId ?? '';
  const mode = environment === 'TEST' ? 'test' : 'live';
  const endpoints = useGetWebhookEndpointsQuery(merchantId, { skip: !merchantId });
  const [page, setPage] = useState(1);
  const deliveries = useGetWebhookDeliveriesQuery({ page, limit: PAGE_SIZE });
  const [deleteEndpoint, { isLoading: deleting }] = useDeleteWebhookEndpointMutation();

  const [adding, setAdding] = useState(false);
  const [created, setCreated] = useState<CreatedWebhookEndpoint | null>(null);
  const [removing, setRemoving] = useState<WebhookEndpoint | null>(null);
  const [opened, setOpened] = useState<WebhookDelivery | null>(null);

  const endpoint = (endpoints.data ?? []).find((e) => e.environment === environment && e.isActive);

  const confirmDelete = async () => {
    if (!removing) return;
    try {
      await deleteEndpoint({ merchantId, id: removing.id }).unwrap();
      toast.success('Endpoint deleted. Events are no longer sent to it.');
      setRemoving(null);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <>
      <PageHeader
        title="Webhooks"
        description={`We send ${mode}-mode events to your endpoint, signed with its secret, and retry until it answers 2xx.`}
        actions={
          <Button variant="outline" nativeButton={false} render={<Link to="/docs/webhooks" />}>
            How to verify signatures
          </Button>
        }
      />

      <Panel title={`${mode === 'test' ? 'Test' : 'Live'} endpoint`} className="mb-6" flush>
        {endpoints.isLoading ? (
          <div className="p-4"><Skeleton className="h-5 w-2/3" /></div>
        ) : endpoints.isError ? (
          <ErrorState error={endpoints.error} onRetry={endpoints.refetch} className="py-6" />
        ) : endpoint ? (
          <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:px-5">
            <div className="min-w-0">
              <p className="truncate font-mono text-sm">{endpoint.url}</p>
              <p className="text-xs text-muted-foreground">Added {formatDateTime(endpoint.createdAt)}</p>
            </div>
            <Button variant="outline" size="sm" onClick={() => setRemoving(endpoint)}>
              <Trash2 /> Delete
            </Button>
          </div>
        ) : (
          <EmptyState
            icon={Webhook}
            title={`No ${mode} endpoint`}
            description="Add the HTTPS URL on your server that should receive payment events."
            action={
              <Button size="sm" onClick={() => setAdding(true)} disabled={!merchantId}>
                <Plus /> Add endpoint
              </Button>
            }
            className="py-8"
          />
        )}
      </Panel>

      <Panel title="Deliveries" description={`Every ${mode}-mode event we sent, newest first`} flush>
        <DataTable
          columns={columns}
          data={deliveries.data?.data}
          loading={deliveries.isLoading || (deliveries.isFetching && !deliveries.data)}
          error={deliveries.error}
          onRetry={deliveries.refetch}
          getRowId={(d) => d.id}
          onRowClick={setOpened}
          pagination={{ page, pageCount: deliveries.data?.totalPages || 1, total: deliveries.data?.total, onPageChange: setPage }}
          empty={{ title: 'No deliveries yet', description: 'Events appear here once your endpoint is set and payments happen.' }}
          className="rounded-none border-0"
        />
      </Panel>

      {adding && (
        <AddEndpointDialog
          merchantId={merchantId}
          environment={environment}
          onClose={() => setAdding(false)}
          onCreated={(e) => {
            setAdding(false);
            setCreated(e);
          }}
        />
      )}
      {created && (
        <OneTimeSecret
          title="Endpoint added"
          description={`Verify each event to ${created.url} with this signing secret.`}
          secret={created.secret}
          onClose={() => setCreated(null)}
        />
      )}
      {removing && (
        <ConfirmDialog
          title="Delete this endpoint?"
          description={<>Events stop being sent to <span className="font-mono break-all">{removing.url}</span>. Its signing secret stops working.</>}
          confirmLabel="Delete endpoint"
          destructive
          busy={deleting}
          onConfirm={confirmDelete}
          onClose={() => setRemoving(null)}
        />
      )}
      {opened && <DeliveryDialog delivery={opened} onClose={() => setOpened(null)} />}
    </>
  );
}

function AddEndpointDialog({
  merchantId,
  environment,
  onClose,
  onCreated,
}: {
  merchantId: string;
  environment: Environment;
  onClose: () => void;
  onCreated: (e: CreatedWebhookEndpoint) => void;
}) {
  const [url, setUrl] = useState('');
  const [create, { isLoading }] = useCreateWebhookEndpointMutation();
  // LIVE endpoints must use HTTPS: events carry payment data. Test endpoints may be local.
  const valid = environment === 'LIVE' ? /^https:\/\/\S+$/i.test(url.trim()) : /^https?:\/\/\S+$/i.test(url.trim());

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!valid) return;
    try {
      onCreated(await create({ merchantId, url: url.trim(), environment }).unwrap());
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Add {environment === 'TEST' ? 'test' : 'live'} endpoint</DialogTitle>
            <DialogDescription>We POST a JSON event here whenever a payment changes state.</DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="endpoint-url">Endpoint URL</Label>
            <Input
              id="endpoint-url"
              type="url"
              inputMode="url"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://example.com/webhooks/easypay"
              aria-invalid={url !== '' && !valid}
              autoFocus
            />
            {url !== '' && !valid && (
              <p className="text-xs text-destructive">{environment === 'LIVE' ? 'Live endpoints must use https://' : 'Enter a full http:// or https:// URL.'}</p>
            )}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose} disabled={isLoading}>
              Cancel
            </Button>
            <Button type="submit" disabled={!valid || isLoading}>
              {isLoading ? 'Adding…' : 'Add endpoint'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function prettyJson(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

function DeliveryDialog({ delivery: d, onClose }: { delivery: WebhookDelivery; onClose: () => void }) {
  const [replay, { isLoading }] = useReplayWebhookDeliveryMutation();
  const canReplay = REPLAYABLE_STATUSES.has(d.status);

  const send = async () => {
    try {
      await replay(d.id).unwrap();
      toast.success('Queued: it will be sent again shortly.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle className="font-mono text-sm">{d.eventType}</DialogTitle>
          <DialogDescription>Delivery {d.id}</DialogDescription>
        </DialogHeader>
        <KeyValueList
          items={[
            { label: 'Status', value: <StatusBadge status={d.status} /> },
            { label: 'Attempts', value: d.attemptCount },
            { label: 'Created', value: formatDateTime(d.createdAt) },
            ...(d.nextRetryAt && d.status === 'RETRY_WAIT' ? [{ label: 'Next retry', value: formatDateTime(d.nextRetryAt) }] : []),
            ...(d.lastError ? [{ label: 'Last error', value: <span className="text-destructive">{d.lastError}</span> }] : []),
          ]}
        />
        <div className="grid gap-1.5">
          <p className="text-xs font-medium text-muted-foreground">Payload</p>
          <pre className="max-h-72 overflow-auto rounded-lg border bg-muted/50 p-3 font-mono text-xs">{prettyJson(d.payload)}</pre>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            Close
          </Button>
          {canReplay && (
            <Button onClick={send} disabled={isLoading}>
              <RotateCw /> {isLoading ? 'Queuing…' : 'Send again'}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
