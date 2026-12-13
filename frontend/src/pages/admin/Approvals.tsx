import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { DataTable, DateTime, PageHeader, Panel, StatusBadge } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { Textarea } from '@/components/ui/textarea';
import { useSession } from '@/hooks/useSession';
import { formatDateTime, formatMoney } from '@/lib/format';
import type { Tone } from '@/lib/status';
import { useDecideApprovalMutation, useGetApprovalsQuery, type Approval } from '@/services/api/adminApi';
import { Actor, FormDialog } from './compliance/shared';

const STATUS: Record<Approval['status'], { label: string; tone: Tone }> = {
  PENDING: { label: 'Waiting', tone: 'warning' },
  APPLYING: { label: 'Being applied', tone: 'info' },
  APPROVED: { label: 'Approved', tone: 'success' },
  REJECTED: { label: 'Rejected', tone: 'neutral' },
  FAILED: { label: 'Refused by the system', tone: 'danger' },
};

/** What is asked for, in words. Amounts arrive as text in minor units. */
function describe({ kind, payload: p }: Approval): { what: string; detail: string } {
  const money = (amount: string, currency: string) => formatMoney(Number(amount), currency);
  switch (kind) {
    case 'FX_TRADE':
      return { what: 'Book a bank trade', detail: `Sold ${money(p.sold_amount, p.sold_currency)}, bought ${money(p.bought_amount, p.bought_currency)}. Bank reference ${p.bank_reference}.` };
    case 'POSITION_LIMIT':
      return { what: 'Set a position limit', detail: `Up to ${money(p.limit, p.currency)} in ${p.currency}.` };
    case 'FX_RATE':
      return { what: 'Set an exchange rate', detail: `1 ${p.source_currency} = ${p.rate} ${p.target_currency}, from ${p.source}.` };
    case 'PAYABLE_PAYMENT':
      return { what: p.account_group === 'TAX_PAYABLE' ? 'Record a tax payment' : 'Record a payment to a partner', detail: `${money(p.amount, p.currency)} to ${p.holder}. Bank reference ${p.bank_reference}.` };
    case 'RETURN_PAID':
      return { what: 'Close a return paid at a bank', detail: `Payment ${p.payment_id}. Bank reference ${p.bank_reference}.` };
  }
}

const what: ColumnDef<Approval> = {
  accessorKey: 'kind',
  header: 'Change',
  enableSorting: false,
  meta: { primary: true },
  cell: ({ row: { original: a } }) => {
    const d = describe(a);
    return (
      <span className="grid max-w-md gap-0.5 whitespace-normal">
        <span className="flex flex-wrap items-center gap-2 font-medium">
          {d.what}
          <StatusBadge status={a.environment === 'TEST' ? 'Test' : a.environment === 'LIVE' ? 'Live' : 'Test and live'} tone="neutral" />
        </span>
        <span className="text-xs break-words text-muted-foreground">{d.detail}</span>
      </span>
    );
  },
};
const asked: ColumnDef<Approval> = {
  accessorKey: 'requestedAt',
  header: 'Asked by',
  cell: ({ row: { original: a } }) => (
    <span className="grid text-sm">
      <span>
        <Actor id={a.requestedBy} />
      </span>
      <DateTime value={a.requestedAt} className="text-xs text-muted-foreground" />
    </span>
  ),
};

/** Changes to live money and to exchange rates: one administrator asks, another one decides. */
export default function Approvals() {
  const { user } = useSession();
  const { data, isLoading, error, refetch } = useGetApprovalsQuery(undefined, { pollingInterval: 30_000, skipPollingIfUnfocused: true });
  const [deciding, setDeciding] = useState<{ approval: Approval; approve: boolean } | null>(null);

  const waiting: ColumnDef<Approval>[] = [
    what,
    asked,
    {
      accessorKey: 'expiresAt',
      header: 'Valid until',
      meta: { hideOnMobile: true },
      cell: ({ row: { original: a } }) => (new Date(a.expiresAt) > new Date() ? <DateTime value={a.expiresAt} /> : <StatusBadge status="Too old" tone="neutral" />),
    },
    {
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row: { original: a } }) => {
        const mine = a.requestedBy === user?.id;
        return (
          <span className="flex flex-wrap justify-end gap-2">
            {a.note && <span className="w-full text-right text-xs text-muted-foreground">{a.note}</span>}
            <Button variant="outline" size="sm" onClick={() => setDeciding({ approval: a, approve: false })}>
              {mine ? 'Withdraw' : 'Reject'}
            </Button>
            {mine ? (
              <span className="self-center text-xs text-muted-foreground">Needs another administrator</span>
            ) : (
              <Button size="sm" disabled={new Date(a.expiresAt) <= new Date()} onClick={() => setDeciding({ approval: a, approve: true })}>
                Approve
              </Button>
            )}
          </span>
        );
      },
    },
  ];
  const decided: ColumnDef<Approval>[] = [
    what,
    asked,
    {
      accessorKey: 'decidedAt',
      header: 'Decision',
      cell: ({ row: { original: a } }) => (
        <span className="grid justify-items-start gap-1 text-sm whitespace-normal">
          <StatusBadge status={STATUS[a.status].label} tone={STATUS[a.status].tone} />
          <span className="text-xs text-muted-foreground">
            by <Actor id={a.decidedBy} />
            {a.decidedAt && `, ${formatDateTime(a.decidedAt)}`}
          </span>
          {a.note && <span className="text-xs text-muted-foreground">{a.note}</span>}
        </span>
      ),
    },
  ];
  const table = { loading: isLoading, error, onRetry: refetch, getRowId: (a: Approval) => a.id, className: 'rounded-none border-0' };
  return (
    <>
      <PageHeader title="Approvals" description="Changes to live money and to exchange rates need two people: one administrator asks, another one approves." />
      <div className="space-y-6">
        <Panel title="Waiting" description="Nothing is done before it is approved." flush>
          <DataTable columns={waiting} data={data?.waiting} empty={{ title: 'Nothing is waiting', description: 'Live bank trades, limits and payments, and every rate set by hand, show up here.' }} {...table} />
        </Panel>
        <Panel title="Decided" description="Newest first. Kept permanently." flush>
          <DataTable columns={decided} data={data?.decided} empty={{ title: 'No decisions yet' }} {...table} />
        </Panel>
      </div>
      {deciding && <DecisionDialog {...deciding} mine={deciding.approval.requestedBy === user?.id} onClose={() => setDeciding(null)} />}
    </>
  );
}

function DecisionDialog({ approval, approve, mine, onClose }: { approval: Approval; approve: boolean; mine: boolean; onClose: () => void }) {
  const [decide, { isLoading }] = useDecideApprovalMutation();
  const [note, setNote] = useState('');
  const d = describe(approval);
  const save = async () => {
    const a = await decide({ id: approval.id, approve, note: note.trim() }).unwrap();
    if (a.status === 'FAILED') toast.error(`Approved, but the system refused it: ${a.note}`);
    else toast.success(approve ? 'Approved and done.' : mine ? 'Withdrawn.' : 'Rejected.');
  };
  return (
    <FormDialog
      title={approve ? `${d.what}?` : `${mine ? 'Withdraw' : 'Reject'}: ${d.what.toLowerCase()}`}
      description={approve ? `${d.detail} Check it against the bank or the source first. It is done at once.` : d.detail}
      busy={isLoading}
      ready={approve || note.trim() !== ''}
      save={save}
      submitLabel={approve ? 'Approve' : mine ? 'Withdraw' : 'Reject'}
      destructive={!approve}
      onClose={onClose}
    >
      <div className="grid gap-1.5">
        <Label htmlFor="ap-note">{approve ? 'Note (optional)' : 'Why?'}</Label>
        <Textarea id="ap-note" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
      </div>
    </FormDialog>
  );
}
