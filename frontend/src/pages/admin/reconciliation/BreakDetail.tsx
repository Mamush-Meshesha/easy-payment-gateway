import { useState } from 'react';
import toast from 'react-hot-toast';
import { useParams } from 'react-router-dom';
import { CopyableText, DateTime, ErrorState, KeyValueList, Money, PageHeader, PageLoader, Panel, StatusBadge, Timeline } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { usePartnerName } from '@/hooks/usePartnerName';
import { useSession } from '@/hooks/useSession';
import { describeError } from '@/lib/errors';
import { BREAK_KINDS, BREAK_STATUS, breakLabel, movementLabel, resolutionLabel, RESOLUTIONS, type Resolution } from '@/lib/reconciliation';
import { humanizeStatus } from '@/lib/status';
import { useAddBreakNoteMutation, useAssignBreakMutation, useDecideBreakMutation, useGetBreakQuery, type FullBreak } from '@/services/api/reconciliationApi';
import { Actor, FormDialog } from '../compliance/shared';

const MIN_REASON = 5;
const EVENT: Record<string, string> = { OPENED: 'Opened', ASSIGNED: 'Assigned', NOTE: 'Note', PROPOSED: 'First decision', DECIDED: 'Decided', CLOSED: 'Closed' };

/** "COST: why" in words. */
function eventText(text: string) {
  const decision = (Object.keys(RESOLUTIONS) as Resolution[]).find((d) => text.startsWith(`${d}: `));
  return decision ? `${RESOLUTIONS[decision].label}: ${text.slice(decision.length + 2)}` : text || undefined;
}

export default function BreakDetail() {
  const { id = '' } = useParams();
  const { data: b, isLoading, error, refetch } = useGetBreakQuery(id, { refetchOnMountOrArgChange: true });
  if (isLoading) return <PageLoader />;
  if (!b) return <ErrorState error={error} title="This break cannot be shown" onRetry={refetch} />;
  return <BreakView b={b} />;
}

function BreakView({ b }: { b: FullBreak }) {
  const { user } = useSession();
  const partner = usePartnerName();
  const [assign, assigning] = useAssignBreakMutation();
  const [addNote, noting] = useAddBreakNoteMutation();
  const [note, setNote] = useState('');
  const [deciding, setDeciding] = useState<Resolution | null>(null);
  const mine = b.assigneeId === user?.id;
  const status = BREAK_STATUS[b.status];
  const closed = b.status === 'RESOLVED';

  const run = async (work: () => Promise<unknown>) => {
    try {
      await work();
      return true;
    } catch (err) {
      toast.error(describeError(err).message);
      return false;
    }
  };

  return (
    <>
      <PageHeader
        title={`${breakLabel(b.kind)}: ${partner(b.partner)}`}
        description={b.summary}
        actions={
          !closed && (
            <>
              <Button variant="outline" disabled={assigning.isLoading || !user} onClick={() => run(() => assign({ id: b.id, assigneeId: mine ? '' : user!.id }).unwrap())}>
                {mine ? 'Give it back' : 'Take it'}
              </Button>
              {b.decisions.map((d) => (
                <Button key={d} variant={d === (b.proposal ?? 'ACCEPT') ? 'default' : 'outline'} onClick={() => setDeciding(d)}>
                  {RESOLUTIONS[d].label}
                </Button>
              ))}
            </>
          )
        }
      />

      {b.status === 'PROPOSED' && b.proposal && (
        <p role="status" className="mb-4 rounded-lg border border-info/30 bg-info/10 p-3 text-sm">
          “{RESOLUTIONS[b.proposal].label}” proposed by <Actor id={b.proposedBy} />. It is booked when another admin decides the same.
        </p>
      )}

      <div className="grid items-start gap-4 lg:grid-cols-[2fr_1fr]">
        <div className="grid gap-4">
          <Panel title="The two sides" description={closed ? undefined : BREAK_KINDS[b.kind]?.help}>
            <dl className="grid gap-4 sm:grid-cols-3">
              <Side label={b.kind === 'BALANCE' ? 'Balance we expect' : 'We have'} amount={b.ourAmount} b={b} />
              <Side label={b.kind === 'BALANCE' ? 'Balance on the statement' : 'The partner has'} amount={b.theirAmount} b={b} />
              <div>
                <dt className="text-sm text-muted-foreground">Difference</dt>
                <dd className="mt-1 text-xl font-semibold">
                  <Money amount={b.theirAmount - b.ourAmount} currency={b.currency} signed />
                </dd>
              </div>
            </dl>
          </Panel>
          <Panel title="History">
            <Timeline
              events={[...b.events].reverse().map((e, i) => ({
                id: `${e.at}-${i}`,
                at: e.at,
                title: (
                  <>
                    {EVENT[e.kind] ?? humanizeStatus(e.kind)} by <Actor id={e.actorId} />
                  </>
                ),
                description: e.kind === 'ASSIGNED' ? <>To {e.text ? <Actor id={e.text} /> : 'nobody'}</> : eventText(e.text),
              }))}
            />
            {!closed && (
              <div className="mt-5 grid gap-2">
                <Label htmlFor="break-note">Add a note</Label>
                <Textarea id="break-note" value={note} maxLength={1000} onChange={(e) => setNote(e.target.value)} placeholder="What the partner answered, and when" />
                <Button
                  variant="outline"
                  className="justify-self-end"
                  disabled={!note.trim() || noting.isLoading}
                  onClick={async () => (await run(() => addNote({ id: b.id, text: note.trim() }).unwrap())) && setNote('')}
                >
                  Save note
                </Button>
              </div>
            )}
          </Panel>
        </div>

        <Panel title="Break">
          <KeyValueList
            items={[
              { label: 'Status', value: <StatusBadge status={status?.label ?? b.status} tone={status?.tone} /> },
              ...(b.resolution ? [{ label: 'Closed as', value: resolutionLabel(b.resolution) }] : []),
              ...(b.kind === 'BALANCE' ? [] : [{ label: 'What', value: movementLabel(b.movementKind) }, { label: 'Direction', value: b.out ? 'Out of our account' : 'Into our account' }]),
              ...(b.reference ? [{ label: 'Reference', value: <CopyableText value={b.reference} display={b.reference.length > 16 ? `${b.reference.slice(0, 16)}…` : b.reference} /> }] : []),
              ...(b.paymentId ? [{ label: 'Payment', value: <CopyableText value={b.paymentId} display={b.paymentId.slice(0, 8)} /> }] : []),
              { label: 'Account', value: `${b.partner} · ${b.currency}` },
              { label: 'With', value: b.assigneeId ? <Actor id={b.assigneeId} /> : 'Nobody' },
              { label: 'Happened', value: <DateTime value={b.occurredAt} /> },
              { label: 'Found', value: <DateTime value={b.createdAt} /> },
            ]}
          />
        </Panel>
      </div>

      {deciding && <DecideDialog b={b} decision={deciding} onClose={() => setDeciding(null)} />}
    </>
  );
}

function Side({ label, amount, b }: { label: string; amount: number; b: FullBreak }) {
  return (
    <div>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="mt-1 text-xl font-semibold">{amount || b.kind === 'BALANCE' ? <Money amount={amount} currency={b.currency} /> : 'Nothing'}</dd>
    </div>
  );
}

function DecideDialog({ b, decision, onClose }: { b: FullBreak; decision: Resolution; onClose: () => void }) {
  const [decide, { isLoading }] = useDecideBreakMutation();
  const [reason, setReason] = useState('');
  return (
    <FormDialog
      title={RESOLUTIONS[decision].label}
      description={RESOLUTIONS[decision].effect}
      busy={isLoading}
      ready={reason.trim().length >= MIN_REASON}
      save={() => decide({ id: b.id, decision, reason: reason.trim() }).unwrap()}
      saved="Decision saved."
      submitLabel={b.proposal === decision ? 'Confirm' : RESOLUTIONS[decision].label}
      onClose={onClose}
    >
      <div className="grid gap-1.5">
        <Label htmlFor="break-reason">Why</Label>
        <Textarea id="break-reason" value={reason} maxLength={1000} onChange={(e) => setReason(e.target.value)} placeholder="What you found out, and who confirmed it" />
      </div>
    </FormDialog>
  );
}
