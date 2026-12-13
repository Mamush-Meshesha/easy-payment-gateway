import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { CopyableText, DataTable, DateTime, Money, PageHeader } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useSession } from '@/hooks/useSession';
import { saidDone } from '@/lib/approvals';
import { describeError } from '@/lib/errors';
import { formatMoney } from '@/lib/format';
import { humanizeStatus } from '@/lib/status';
import { useResolveReturnMutation } from '@/services/api/adminApi';
import { useGetPaymentsQuery, type Payment } from '@/services/api/paymentApi';
import { Field, FormDialog } from './compliance/shared';

const PAGE_SIZE = 25;
const VIEWS = [
  { value: 'RETURN_FAILED', label: 'Needs a person', empty: 'No payer is waiting for money that could not be returned.' },
  { value: 'RETURN_PENDING', label: 'On its way', empty: 'No return is under way.' },
  { value: 'RETURNED', label: 'Returned', empty: 'No payment was returned yet.' },
] as const;

/** Payments that could not be paid out and go back to the payer. */
export default function Returns() {
  const { environment } = useSession();
  const [view, setView] = useState<(typeof VIEWS)[number]>(VIEWS[0]);
  const [cursors, setCursors] = useState(['']);
  const page = cursors.length;
  const { data, isLoading, isFetching, error, refetch } = useGetPaymentsQuery({ settlement: view.value, limit: PAGE_SIZE, cursor: cursors[page - 1] || undefined });
  const [resolve, { isLoading: busy }] = useResolveReturnMutation();
  const [closing, setClosing] = useState<Payment | null>(null);

  const retry = async (p: Payment) => {
    try {
      await resolve({ paymentId: p.id, environment, action: 'RETRY' }).unwrap();
      toast.success('The provider is asked again within a minute.');
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const columns: ColumnDef<Payment>[] = [
    { accessorKey: 'amount', header: 'Owed to the payer', meta: { primary: true }, cell: ({ row: { original: p } }) => <Money amount={p.amount} currency={p.currency} className="font-medium" /> },
    { accessorKey: 'method', header: 'Paid with', cell: ({ row: { original: p } }) => <span className="text-muted-foreground">{[p.payerCountry, p.method && humanizeStatus(p.method)].filter(Boolean).join(' · ')}</span> },
    { accessorKey: 'id', header: 'Payment ID', enableSorting: false, cell: ({ row: { original: p } }) => <CopyableText value={p.id} display={`${p.id.slice(0, 8)}…`} /> },
    { accessorKey: 'updatedAt', header: 'Since', cell: ({ row: { original: p } }) => <DateTime value={p.updatedAt} className="text-muted-foreground" /> },
  ];
  if (view.value === 'RETURN_FAILED') {
    columns.push({
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row: { original: p } }) => (
        <span className="flex flex-wrap justify-end gap-2">
          <Button variant="outline" size="sm" disabled={busy} onClick={() => retry(p)}>
            Try again
          </Button>
          <Button size="sm" disabled={busy} onClick={() => setClosing(p)}>
            Paid back at a bank
          </Button>
        </span>
      ),
    });
  }

  return (
    <>
      <PageHeader title="Returns" description="Payments that could not be paid out to the merchant and go back to the payer. If the provider refuses every refund, a person has to see to it." />
      <Tabs
        value={view.value}
        onValueChange={(v) => {
          setView(VIEWS.find((x) => x.value === v)!);
          setCursors(['']);
        }}
        className="mb-4 overflow-x-auto"
      >
        <TabsList>
          {VIEWS.map((v) => (
            <TabsTrigger key={v.value} value={v.value} className="px-3">
              {v.label}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      <DataTable
        columns={columns}
        data={data?.data}
        loading={isLoading || (isFetching && !data)}
        error={error}
        onRetry={refetch}
        getRowId={(p) => p.id}
        pagination={{ page, hasNext: Boolean(data?.hasMore && data.nextCursor), onPageChange: (n) => setCursors(n > page ? [...cursors, data!.nextCursor!] : cursors.slice(0, n)) }}
        empty={{ title: 'Nothing here', description: view.empty }}
      />
      {closing && <PaidDialog payment={closing} environment={environment} onClose={() => setClosing(null)} />}
    </>
  );
}

function PaidDialog({ payment, environment, onClose }: { payment: Payment; environment: string; onClose: () => void }) {
  const [resolve, { isLoading }] = useResolveReturnMutation();
  const [reference, setReference] = useState('');
  return (
    <FormDialog
      title="Close this return"
      description={`Only when ${formatMoney(payment.amount, payment.currency)} has really reached the payer from our bank. The merchant is told that the payment was returned, and it cannot be undone.${environment === 'LIVE' ? ' A second administrator has to approve it.' : ''}`}
      busy={isLoading}
      ready={reference.trim() !== ''}
      save={async () => saidDone(await resolve({ paymentId: payment.id, environment, action: 'PAID', bankReference: reference.trim() }).unwrap(), 'Closed as returned.')}
      submitLabel="Close as returned"
      onClose={onClose}
    >
      <Field id="rt-ref" label="The bank’s reference" value={reference} maxLength={100} onChange={(e) => setReference(e.target.value)} />
    </FormDialog>
  );
}
