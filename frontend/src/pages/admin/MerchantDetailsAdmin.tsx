import { ArrowLeft } from 'lucide-react';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { Link, useParams } from 'react-router-dom';
import { CopyableText, DateTime, ErrorState, KeyValueList, PageHeader, PageLoader, Panel, StatusBadge, Timeline } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { describeError } from '@/lib/errors';
import { humanizeStatus } from '@/lib/status';
import {
  useChangeMerchantStatusMutation,
  useGetAdminMerchantQuery,
  useGetCorridorsQuery,
  useSetMerchantCorridorMutation,
  type AdminMerchant,
} from '@/services/api/adminApi';

const MIN_REASON = 5;

/** What each allowed move is called, and what it does, from the current status. */
function actionFor(from: string, to: string) {
  if (to === 'SUSPENDED')
    return { label: 'Suspend', destructive: true, effect: 'Its API keys and checkout stop working and its ledger accounts are frozen until it is reactivated.' };
  if (from === 'SUSPENDED') return { label: 'Reactivate', destructive: false, effect: 'Its API keys and checkout work again and its ledger accounts are unfrozen.' };
  return { label: 'Approve', destructive: false, effect: 'It can use its API keys and checkout. Live mode still needs a verified business.' };
}

export default function MerchantDetailsAdmin() {
  const { id = '' } = useParams();
  const { data: m, isLoading, error, refetch } = useGetAdminMerchantQuery(id);
  const [target, setTarget] = useState<string | null>(null);

  if (isLoading) return <PageLoader />;
  if (error || !m) return <ErrorState error={error} onRetry={refetch} />;

  return (
    <>
      <Link to="/admin/merchants" className="mb-3 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
        <ArrowLeft className="size-4" aria-hidden /> Merchants
      </Link>
      <PageHeader
        title={m.displayName || m.legalName}
        description={<StatusBadge status={m.status} />}
        actions={m.allowedStatuses.map((to) => {
          const a = actionFor(m.status, to);
          return (
            <Button key={to} variant={a.destructive ? 'destructive' : 'default'} onClick={() => setTarget(to)}>
              {a.label}
            </Button>
          );
        })}
      />

      <div className="grid gap-6 lg:grid-cols-2">
        <Panel title="Business">
          <KeyValueList
            items={[
              { label: 'Legal name', value: m.legalName },
              { label: 'Name at checkout', value: m.displayName || '—' },
              { label: 'Merchant ID', value: <CopyableText value={m.id} /> },
              { label: 'Country', value: m.country },
              { label: 'Default currency', value: m.defaultCurrency },
              { label: 'Joined', value: <DateTime value={m.createdAt} /> },
            ]}
          />
        </Panel>

        <Panel title="Verification and integration">
          <KeyValueList
            items={[
              {
                label: 'Business verification',
                value: m.kyc ? (
                  <span className="flex flex-wrap items-center gap-2">
                    <StatusBadge status={m.kyc.status} />
                    <Link to={`/admin/kyc/${m.kyc.id}`} className="text-xs font-medium text-primary hover:underline">
                      Open review
                    </Link>
                  </span>
                ) : (
                  'Not started'
                ),
              },
              { label: 'Live mode', value: m.liveEnabled ? `Allowed, tier ${m.kycTier}` : 'Not allowed until verified' },
              { label: 'Active API keys', value: `${m.integration.activeKeys.TEST} test · ${m.integration.activeKeys.LIVE} live` },
              { label: 'Webhooks', value: `${m.integration.webhooks.TEST} test · ${m.integration.webhooks.LIVE} live` },
            ]}
          />
        </Panel>
      </div>

      <MerchantCorridors merchantId={m.id} kycTier={m.kycTier} />

      <Panel title="Status history" description="Every status change, with who made it and why." className="mt-6">
        {m.history.length === 0 ? (
          <p className="text-sm text-muted-foreground">No status changes recorded yet.</p>
        ) : (
          <Timeline
            events={m.history.map((h) => ({
              id: h.id,
              title: `${humanizeStatus(h.fromStatus)} → ${humanizeStatus(h.toStatus)}`,
              at: h.createdAt,
              status: h.toStatus,
              description: (
                <>
                  {h.reason}
                  <span className="block text-xs text-muted-foreground">By {h.actorId}</span>
                </>
              ),
            }))}
          />
        )}
      </Panel>

      {target && <StatusDialog merchant={m} to={target} onClose={() => setTarget(null)} />}
    </>
  );
}

function StatusDialog({ merchant, to, onClose }: { merchant: AdminMerchant; to: string; onClose: () => void }) {
  const [reason, setReason] = useState('');
  const [change, { isLoading }] = useChangeMerchantStatusMutation();
  const action = actionFor(merchant.status, to);
  const valid = reason.trim().length >= MIN_REASON;

  const submit = async () => {
    try {
      await change({ id: merchant.id, status: to, reason: reason.trim() }).unwrap();
      toast.success(`${merchant.displayName || merchant.legalName}: ${humanizeStatus(to).toLowerCase()}`);
      onClose();
    } catch (e) {
      toast.error(describeError(e).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {action.label} {merchant.displayName || merchant.legalName}?
          </DialogTitle>
          <DialogDescription>{action.effect}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-1.5">
          <Label htmlFor="status-reason">Reason</Label>
          <Textarea id="status-reason" value={reason} onChange={(e) => setReason(e.target.value)} rows={3} placeholder="Recorded in the merchant's status history" />
          <p className="text-xs text-muted-foreground">At least {MIN_REASON} characters.</p>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button variant={action.destructive ? 'destructive' : 'default'} onClick={submit} disabled={!valid || isLoading}>
            {isLoading ? 'Saving…' : action.label}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** Which cross-border corridors this merchant may take payments on (none by default). */
function MerchantCorridors({ merchantId, kycTier }: { merchantId: string; kycTier: AdminMerchant['kycTier'] }) {
  const all = useGetCorridorsQuery();
  const mine = useGetCorridorsQuery({ merchantId });
  const [setCorridor, { isLoading }] = useSetMerchantCorridorMutation();
  const enabled = new Set((mine.data ?? []).map((c) => c.id));

  const toggle = async (corridorId: string, on: boolean, label: string) => {
    try {
      await setCorridor({ corridorId, merchantId, enabled: on }).unwrap();
      toast.success(`${label} ${on ? 'enabled' : 'disabled'} for this merchant.`);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Panel
      title="Cross-border corridors"
      description={
        <>
          Payments from abroad are refused unless the corridor is enabled here. Manage corridors in{' '}
          <Link to="/admin/corridors" className="text-primary hover:underline">
            Corridors & FX
          </Link>
          .
        </>
      }
      className="mt-6"
      flush
    >
      {all.error || mine.error ? (
        <ErrorState error={all.error ?? mine.error} onRetry={() => (all.refetch(), mine.refetch())} />
      ) : (all.data ?? []).length === 0 ? (
        <p className="p-4 text-sm text-muted-foreground sm:px-5">{all.isLoading ? 'Loading…' : 'No corridors exist yet.'}</p>
      ) : (
        <ul className="divide-y">
          {(all.data ?? []).map((c) => {
            const label = `${c.srcCountry} → ${c.dstCountry} (${c.srcCurrency} → ${c.dstCurrency})`;
            return (
              <li key={c.id} className="flex items-center justify-between gap-3 px-4 py-3 sm:px-5">
                <span className="grid">
                  <span className="text-sm font-medium">{label}</span>
                  {!c.enabled && <span className="text-xs text-muted-foreground">The corridor itself is disabled</span>}
                  {kycTier < c.minKycTier && (
                    <span className="text-xs text-muted-foreground">Test payments only: live needs tier {c.minKycTier}, this merchant {kycTier ? `has tier ${kycTier}` : 'is not verified'}</span>
                  )}
                </span>
                <Switch
                  aria-label={`Enable ${label}`}
                  checked={enabled.has(c.id)}
                  disabled={isLoading || mine.isFetching}
                  onCheckedChange={(on) => toggle(c.id, on, label)}
                />
              </li>
            );
          })}
        </ul>
      )}
    </Panel>
  );
}
