import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { Link, useParams } from 'react-router-dom';
import { CopyableText, DataTable, DateTime, ErrorState, KeyValueList, Money, PageHeader, PageLoader, Panel, StatusBadge, Timeline } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { useSession } from '@/hooks/useSession';
import { CASE_KINDS, CASE_STATUS, DECISIONS, type Decision } from '@/lib/compliance';
import { describeError } from '@/lib/errors';
import { humanizeStatus } from '@/lib/status';
import { useAddComplianceNoteMutation, useAssignComplianceCaseMutation, useDecideComplianceCaseMutation, useGetComplianceCaseQuery, type FullCase, type ListMatch } from '@/services/api/complianceApi';
import { Actor, FormDialog } from './shared';

const MIN_REASON = 5;

const matchColumns: ColumnDef<ListMatch>[] = [
  {
    accessorKey: 'name',
    header: 'Listed name',
    meta: { primary: true },
    cell: ({ row }) => (
      <span className="grid max-w-80 whitespace-normal">
        <span className="font-medium">{row.original.name}</span>
        {row.original.programme && <span className="text-xs text-muted-foreground">{row.original.programme}</span>}
      </span>
    ),
  },
  { accessorKey: 'list', header: 'List', cell: ({ row }) => `${row.original.list} · ${row.original.ref}` },
  { id: 'born', header: 'Born', enableSorting: false, cell: ({ row }) => row.original.birthYears.join(', ') || 'Not given' },
  { accessorKey: 'score', header: 'Likeness', cell: ({ row }) => <span className="tabular-nums">{row.original.score} of 100</span> },
];

const EVENT: Record<string, string> = { OPENED: 'Opened', ASSIGNED: 'Assigned', NOTE: 'Note', PROPOSED: 'First decision', DECIDED: 'Decided', APPLIED: 'Carried out', VIEWED: 'Looked at' };

/** "RELEASE: why" in words. */
function eventText(text: string) {
  const decision = (Object.keys(DECISIONS) as Decision[]).find((d) => text.startsWith(`${d}: `));
  return decision ? `${DECISIONS[decision].label}: ${text.slice(decision.length + 2)}` : text || undefined;
}

export default function CaseDetail() {
  const { id = '' } = useParams();
  const { data: c, isLoading, error, refetch } = useGetComplianceCaseQuery(id, { refetchOnMountOrArgChange: true });
  if (isLoading) return <PageLoader />;
  if (!c) return <ErrorState error={error} title="This case cannot be shown" onRetry={refetch} />;
  return <CaseView c={c} />;
}

function CaseView({ c }: { c: FullCase }) {
  const { user } = useSession();
  const [assign, assigning] = useAssignComplianceCaseMutation();
  const [addNote, noting] = useAddComplianceNoteMutation();
  const [note, setNote] = useState('');
  const [deciding, setDeciding] = useState<Decision | null>(null);
  const open = c.status === 'OPEN' || c.status === 'PROPOSED';
  // A merchant refused by mistake can still be released.
  const decisions: Decision[] = open ? ['RELEASE', 'REJECT', 'REPORT'] : c.subject === 'MERCHANT' && c.status !== 'RELEASED' ? ['RELEASE'] : [];
  const mine = c.assigneeId === user?.id;
  const status = CASE_STATUS[c.status];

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
        title={`${CASE_KINDS[c.kind] ?? c.kind}: ${c.subject === 'MERCHANT' ? 'merchant' : 'payment'}`}
        description={c.summary}
        actions={
          decisions.length > 0 && (
            <>
              <Button variant="outline" disabled={assigning.isLoading || !user} onClick={() => run(() => assign({ id: c.id, assigneeId: mine ? '' : user!.id }).unwrap())}>
                {mine ? 'Give it back' : 'Take it'}
              </Button>
              {decisions.map((d) => (
                <Button key={d} variant={d === 'RELEASE' ? 'default' : 'outline'} onClick={() => setDeciding(d)}>
                  {DECISIONS[d].label}
                </Button>
              ))}
            </>
          )
        }
      />

      {c.status === 'PROPOSED' && c.proposed && (
        <p role="status" className="mb-4 rounded-lg border border-info/30 bg-info/10 p-3 text-sm">
          {DECISIONS[c.proposed].done} proposed by <Actor id={c.proposedBy} />. It takes effect when another admin decides the same.
        </p>
      )}

      <div className="grid items-start gap-4 lg:grid-cols-[2fr_1fr]">
        <div className="grid gap-4">
          <Panel title="Who it is about" description="Personal data. That you looked at it is kept.">
            <KeyValueList
              items={[
                { label: 'Name', value: c.person?.name ?? 'Deleted, or never given' },
                { label: 'Birth date', value: c.person?.birthDate ?? 'Not given' },
                ...(c.subject === 'PAYMENT'
                  ? [
                      { label: 'Phone', value: c.person?.phone ?? 'Not given' },
                      { label: 'ID number', value: c.person?.idNumber ?? 'Not given' },
                      { label: 'Address', value: c.person?.address ?? 'Not given' },
                    ]
                  : []),
              ]}
            />
          </Panel>
          {c.matches.length > 0 && (
            <Panel title="Names it is like" description={`Compare the birth dates and the spelling. ${c.subject === 'MERCHANT' || c.person?.birthDate ? 'A release remembers that this person is not these entries.' : 'Without a birth date a release counts for this payment only.'}`} flush>
              <DataTable columns={matchColumns} data={c.matches} getRowId={(m) => m.list + m.ref + m.name} className="rounded-none border-0" />
            </Panel>
          )}
          {c.rules.length > 0 && (
            <Panel title="Rules that saw it">
              <ul className="list-disc space-y-1 pl-4 text-sm">
                {c.rules.map((r) => (
                  <li key={r}>{r}</li>
                ))}
              </ul>
            </Panel>
          )}
        </div>

        <div className="grid gap-4">
          <Panel title="Case">
            <KeyValueList
              items={[
                { label: 'Status', value: <StatusBadge status={status?.label ?? c.status} tone={status?.tone} /> },
                ...(c.currency ? [{ label: 'Amount', value: <Money amount={c.amount} currency={c.currency} /> }] : []),
                ...(c.paymentId ? [{ label: 'Payment', value: <CopyableText value={c.paymentId} display={c.paymentId.slice(0, 8)} /> }] : []),
                {
                  label: 'Merchant',
                  value: c.merchantId && (
                    <Link className="text-primary underline-offset-4 hover:underline" to={`/admin/merchants/${c.merchantId}`}>
                      {c.merchantId.slice(0, 8)}
                    </Link>
                  ),
                },
                { label: 'With', value: c.assigneeId ? <Actor id={c.assigneeId} /> : 'Nobody' },
                { label: 'Release takes', value: c.needsSecond ? 'Two people' : 'One person' },
                { label: 'Since', value: <DateTime value={c.createdAt} /> },
              ]}
            />
          </Panel>
          <Panel title="History">
            <Timeline
              events={[...c.events].reverse().map((e, i) => ({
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
            <div className="mt-5 grid gap-2">
              <Label htmlFor="case-note">Add a note</Label>
              <Textarea id="case-note" value={note} maxLength={1000} onChange={(e) => setNote(e.target.value)} />
              <Button
                variant="outline"
                className="justify-self-end"
                disabled={!note.trim() || noting.isLoading}
                onClick={async () => (await run(() => addNote({ id: c.id, text: note.trim() }).unwrap())) && setNote('')}
              >
                Save note
              </Button>
            </div>
          </Panel>
        </div>
      </div>

      {deciding && <DecideDialog c={c} decision={deciding} onClose={() => setDeciding(null)} />}
    </>
  );
}

function DecideDialog({ c, decision, onClose }: { c: FullCase; decision: Decision; onClose: () => void }) {
  const [decide, { isLoading }] = useDecideComplianceCaseMutation();
  const [reason, setReason] = useState('');
  const merchant = c.subject === 'MERCHANT';
  const effect = {
    RELEASE: merchant ? 'The merchant can be verified and take payments.' : c.held ? 'The payment is collected now.' : 'The payment already went on; this closes the case.',
    REJECT: merchant ? 'The merchant is suspended and takes no more payments.' : c.held ? 'The payment fails. The payer is not told why.' : 'The payment already went on; this is kept on record.',
    REPORT: 'As a refusal, and it goes into the report of suspicious cases for the authority.',
  }[decision];
  return (
    <FormDialog
      title={DECISIONS[decision].label}
      description={
        <>
          {effect} {decision === 'RELEASE' && c.needsSecond && 'It takes two people: the second one decides the same.'}
        </>
      }
      busy={isLoading}
      ready={reason.trim().length >= MIN_REASON}
      save={() => decide({ id: c.id, decision, reason: reason.trim() }).unwrap()}
      saved="Decision saved."
      submitLabel={DECISIONS[decision].label}
      destructive={decision !== 'RELEASE'}
      onClose={onClose}
    >
      <div className="grid gap-1.5">
        <Label htmlFor="decide-reason">Why</Label>
        <Textarea id="decide-reason" value={reason} maxLength={1000} onChange={(e) => setReason(e.target.value)} placeholder="What you compared, and what you found" />
      </div>
    </FormDialog>
  );
}
