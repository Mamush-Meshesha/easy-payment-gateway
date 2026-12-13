import { ArrowLeft, FileText } from 'lucide-react';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { Link, useParams } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { DateTime, ErrorState, KeyValueList, Money, PageHeader, PageLoader, Panel, StatusBadge } from '@/components/patterns';
import { useCan } from '@/hooks/useSession';
import { disputeReason } from '@/lib/disputes';
import { describeError } from '@/lib/errors';
import { formatDateTime, formatMoney } from '@/lib/format';
import { OPEN_DISPUTE_STATUSES, useAcceptDisputeMutation, useGetDisputeQuery, type DisputeDetail } from '@/services/api/disputeApi';
import { RespondBy } from './disputes/RespondBy';

const backLink = (
  <Link to="/dashboard/disputes" className="inline-flex items-center gap-1 hover:text-foreground">
    <ArrowLeft className="size-4" aria-hidden /> Disputes
  </Link>
);

/** What happens next, per status. */
const OUTCOME: Record<string, string> = {
  NEEDS_RESPONSE: 'The disputed amount is held from your balance as soon as it covers it. If nothing happens before the deadline, the dispute is lost.',
  UNDER_REVIEW: 'Your evidence is with the payer’s bank. The amount stays held until they decide.',
  WON: 'The bank decided in your favour. The held amount was released back to your balance.',
  LOST: 'The bank decided for the payer. The disputed amount was returned to them.',
  ACCEPTED: 'You accepted this dispute. The disputed amount was returned to the payer.',
};

export default function DisputeDetails() {
  const { id = '' } = useParams<{ id: string }>();
  const { data: dispute, error, isLoading, refetch } = useGetDisputeQuery(id, { skip: !id });
  const can = useCan();
  const [confirming, setConfirming] = useState(false);

  if (isLoading) return <PageLoader />;
  if (error || !dispute) {
    return (
      <>
        <PageHeader eyebrow={backLink} title="Dispute" />
        <Panel>
          <ErrorState error={error ?? new Error('Dispute not found')} title="Could not load this dispute" onRetry={refetch} />
        </Panel>
      </>
    );
  }

  const reason = disputeReason(dispute.reason);
  const open = OPEN_DISPUTE_STATUSES.has(dispute.status);

  return (
    <>
      <PageHeader
        eyebrow={backLink}
        title={
          <span className="flex flex-wrap items-center gap-3">
            <Money amount={dispute.amount} currency={dispute.currency} />
            <StatusBadge status={dispute.status} />
          </span>
        }
        description={`${reason.label} · opened ${formatDateTime(dispute.createdAt)}`}
        actions={
          open &&
          can('disputes.manage') && (
            <Button variant="outline" onClick={() => setConfirming(true)}>
              Accept dispute
            </Button>
          )
        }
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Panel title="What happens now">
            <p className="text-sm">{OUTCOME[dispute.status] ?? '—'}</p>
            {open && (
              <p className="mt-2 text-sm text-muted-foreground">
                Respond by <RespondBy dispute={dispute} /> ({formatDateTime(dispute.dueBy)}).
              </p>
            )}
          </Panel>

          <Panel title="Details" flush>
            <KeyValueList className="px-4 sm:px-5" items={details(dispute)} />
          </Panel>
        </div>

        <Panel title="Evidence" flush>
          {dispute.evidence.length ? (
            <ul className="divide-y">
              {dispute.evidence.map((e) => (
                <li key={e.id} className="flex items-start gap-3 px-4 py-3 sm:px-5">
                  <FileText className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden />
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium">{e.fileName}</p>
                    <p className="text-xs text-muted-foreground">
                      <DateTime value={e.createdAt} />
                    </p>
                  </div>
                </li>
              ))}
            </ul>
          ) : (
            <p className="p-4 text-sm text-muted-foreground sm:px-5">No evidence submitted.</p>
          )}
        </Panel>
      </div>

      {confirming && <AcceptDialog dispute={dispute} onClose={() => setConfirming(false)} />}
    </>
  );
}

function details(d: DisputeDetail) {
  const reason = disputeReason(d.reason);
  return [
    { label: 'Disputed amount', value: <Money amount={d.amount} currency={d.currency} /> },
    ...(d.hold
      ? [{ label: d.hold.held ? 'Held from your balance' : 'Cost to your balance', value: <Money amount={d.hold.amount} currency={d.hold.currency} /> }]
      : []),
    { label: 'Reason', value: reason.meaning ? <span>{reason.label}: {reason.meaning}</span> : reason.label },
    {
      label: 'Payment',
      value: (
        <Link to={`/dashboard/payments/${d.paymentId}`} className="font-mono text-xs text-primary hover:underline">
          {d.paymentId}
        </Link>
      ),
    },
    { label: 'Respond by', value: formatDateTime(d.dueBy) },
    { label: 'Opened', value: formatDateTime(d.createdAt) },
    { label: 'Last updated', value: formatDateTime(d.updatedAt) },
  ];
}

function AcceptDialog({ dispute, onClose }: { dispute: DisputeDetail; onClose: () => void }) {
  const [accept, { isLoading }] = useAcceptDisputeMutation();
  const amount = formatMoney(dispute.amount, dispute.currency);

  const confirm = async () => {
    try {
      await accept(dispute.id).unwrap();
      toast.success(`Dispute accepted. ${amount} returns to the payer.`);
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Accept this dispute?</DialogTitle>
          <DialogDescription>
            You agree with the payer. {amount} is returned to them and the dispute closes. This cannot be undone.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Keep open
          </Button>
          <Button variant="destructive" onClick={confirm} disabled={isLoading}>
            {isLoading ? 'Accepting…' : `Accept and return ${amount}`}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
