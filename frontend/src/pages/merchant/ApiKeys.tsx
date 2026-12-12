import type { ColumnDef } from '@tanstack/react-table';
import { KeyRound, Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { ConfirmDialog, DataTable, DateTime, PageHeader } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { describeError } from '@/lib/errors';
import { formatRelative } from '@/lib/format';
import {
  useCreateApiKeyMutation,
  useGetApiKeysQuery,
  useRevokeApiKeyMutation,
  type ApiKey,
  type CreatedApiKey,
  type Environment,
} from '@/services/api/developerApi';
import { OneTimeSecret } from './developers/OneTimeSecret';

export default function ApiKeys() {
  const { user, environment } = useSession();
  const merchantId = user?.merchantId ?? '';
  const { data, isLoading, error, refetch } = useGetApiKeysQuery(merchantId, { skip: !merchantId });
  const [revoke, { isLoading: revoking }] = useRevokeApiKeyMutation();
  const [creating, setCreating] = useState(false);
  const [created, setCreated] = useState<CreatedApiKey | null>(null);
  const [revoking_, setRevoking] = useState<ApiKey | null>(null);

  const keys = (data ?? []).filter((k) => k.environment === environment);
  const mode = environment === 'TEST' ? 'test' : 'live';

  const columns: ColumnDef<ApiKey>[] = [
    { accessorKey: 'name', header: 'Name', cell: ({ row }) => <span className="font-medium">{row.original.name || 'Unnamed key'}</span> },
    {
      id: 'key',
      header: 'Key',
      cell: ({ row }) => (
        <span className="font-mono text-xs">
          {row.original.keyPrefix}••••{row.original.keyLast4}
        </span>
      ),
    },
    {
      accessorKey: 'lastUsedAt',
      header: 'Last used',
      cell: ({ row }) => <span className="text-muted-foreground">{row.original.lastUsedAt ? formatRelative(row.original.lastUsedAt) : 'Never'}</span>,
    },
    { accessorKey: 'createdAt', header: 'Created', cell: ({ row }) => <DateTime value={row.original.createdAt} />, meta: { hideOnMobile: true } },
    {
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row }) => (
        <Button variant="ghost" size="icon-sm" aria-label={`Revoke ${row.original.name || 'key'}`} onClick={() => setRevoking(row.original)}>
          <Trash2 />
        </Button>
      ),
    },
  ];

  const confirmRevoke = async () => {
    if (!revoking_) return;
    try {
      await revoke({ merchantId, keyId: revoking_.id }).unwrap();
      toast.success('Key revoked. Requests using it are now refused.');
      setRevoking(null);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <>
      <PageHeader
        title="API keys"
        description={`Keys for ${mode} mode. ${environment === 'TEST' ? 'Test keys only reach the sandbox: no real money moves.' : 'Live keys move real money: keep them secret.'}`}
        actions={
          <Button onClick={() => setCreating(true)} disabled={!merchantId}>
            <Plus /> Create {mode} key
          </Button>
        }
      />

      <DataTable
        columns={columns}
        data={keys}
        loading={isLoading}
        error={error}
        onRetry={refetch}
        getRowId={(k) => k.id}
        empty={{
          title: `No ${mode} keys`,
          description: 'Create a key to call the API from your server.',
          action: (
            <Button variant="outline" size="sm" onClick={() => setCreating(true)}>
              <KeyRound /> Create {mode} key
            </Button>
          ),
        }}
      />

      {creating && (
        <CreateKeyDialog
          merchantId={merchantId}
          environment={environment}
          onClose={() => setCreating(false)}
          onCreated={(k) => {
            setCreating(false);
            setCreated(k);
          }}
        />
      )}
      {created && (
        <OneTimeSecret
          title="Your new API key"
          description={`${created.name || 'Key'} · ${created.environment === 'TEST' ? 'test' : 'live'} mode`}
          secret={created.rawKey}
          onClose={() => setCreated(null)}
        />
      )}
      {revoking_ && (
        <ConfirmDialog
          title="Revoke this key?"
          description={
            <>
              Any server using <span className="font-mono">{revoking_.keyPrefix}••••{revoking_.keyLast4}</span> stops working immediately. This cannot be undone.
            </>
          }
          confirmLabel="Revoke key"
          destructive
          busy={revoking}
          onConfirm={confirmRevoke}
          onClose={() => setRevoking(null)}
        />
      )}
    </>
  );
}

function CreateKeyDialog({
  merchantId,
  environment,
  onClose,
  onCreated,
}: {
  merchantId: string;
  environment: Environment;
  onClose: () => void;
  onCreated: (k: CreatedApiKey) => void;
}) {
  const [name, setName] = useState('');
  const [create, { isLoading }] = useCreateApiKeyMutation();

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    try {
      onCreated(await create({ merchantId, name: name.trim(), environment }).unwrap());
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Create {environment === 'TEST' ? 'test' : 'live'} key</DialogTitle>
            <DialogDescription>
              A secret key for your server: it can create payments and refunds, so never put it in a browser or app. Name it after where it is used.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="key-name">Name</Label>
            <Input id="key-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Checkout server" maxLength={100} autoFocus />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose} disabled={isLoading}>
              Cancel
            </Button>
            <Button type="submit" disabled={!name.trim() || isLoading}>
              {isLoading ? 'Creating…' : 'Create key'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
