import type { ColumnDef } from '@tanstack/react-table';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { DataTable, Money, PageHeader } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useSession } from '@/hooks/useSession';
import { saidDone } from '@/lib/approvals';
import { describeError } from '@/lib/errors';
import { formatMoney, toMajorUnits, toMinorUnits } from '@/lib/format';
import { useGetPayablesQuery, usePayPayableMutation, type Payable } from '@/services/api/adminApi';
import { PricingTabs } from './fields';

const who = (p: Payable) => (p.kind === 'TAX' ? `Tax office, ${p.holder}` : p.holder);

/** What the platform holds for its partners and the tax offices, until a bank payment is booked. */
export default function Payables() {
  const { environment, isTest } = useSession();
  const payables = useGetPayablesQuery(environment);
  const [paying, setPaying] = useState<Payable | null>(null);
  const columns: ColumnDef<Payable>[] = [
    {
      id: 'who',
      header: 'Owed to',
      meta: { primary: true },
      accessorFn: who,
      cell: ({ row }) => (
        <span className="grid">
          <span className="font-medium">{who(row.original)}</span>
          <span className="text-xs text-muted-foreground">{row.original.kind === 'TAX' ? 'Tax on our fees' : 'Revenue share'}</span>
        </span>
      ),
    },
    { accessorKey: 'balance', header: 'Amount', cell: ({ row }) => <Money amount={row.original.balance} currency={row.original.currency} className="font-medium" /> },
    {
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row }) => (
        <span className="flex justify-end">
          <Button variant="outline" size="sm" disabled={row.original.balance <= 0} onClick={() => setPaying(row.original)}>
            Record payment
          </Button>
        </span>
      ),
    },
  ];
  return (
    <>
      <PageHeader title="Owed to partners and tax offices" description={`Booked from the fees of payments · ${isTest ? 'test data' : 'live'}. Pay it from the bank, then record the payment here.`} />
      <PricingTabs current="owed" />
      <DataTable
        columns={columns}
        data={payables.data}
        loading={payables.isLoading}
        error={payables.error}
        onRetry={payables.refetch}
        getRowId={(p) => `${p.kind}/${p.holder}/${p.currency}`}
        empty={{ title: 'Nothing owed', description: 'Revenue shares and taxes add up here once payments carry them.' }}
      />
      {paying && <PayDialog payable={paying} environment={environment} onClose={() => setPaying(null)} />}
    </>
  );
}

function PayDialog({ payable, environment, onClose }: { payable: Payable; environment: string; onClose: () => void }) {
  const [pay, { isLoading }] = usePayPayableMutation();
  const [id] = useState(() => crypto.randomUUID()); // a repeat after a lost answer books once
  const [amount, setAmount] = useState(toMajorUnits(payable.balance, payable.currency));
  const [bankReference, setBankReference] = useState('');
  const minor = toMinorUnits(amount, payable.currency);
  const ready = minor !== null && minor > 0 && minor <= payable.balance && bankReference.trim() !== '';

  const submit = async () => {
    try {
      saidDone(await pay({ id, environment, kind: payable.kind, holder: payable.holder, currency: payable.currency, amount: minor!, bankReference: bankReference.trim() }).unwrap(), 'Payment recorded.');
      onClose();
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  return (
    <Dialog open onOpenChange={(o) => !o && !isLoading && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Record a payment to {who(payable)}</DialogTitle>
          <DialogDescription>For money that has left our bank account. {formatMoney(payable.balance, payable.currency)} is owed.{environment === 'LIVE' && ' A second administrator has to approve it.'}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="o-amount">Amount ({payable.currency})</Label>
            <Input id="o-amount" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="o-ref">Bank reference</Label>
            <Input id="o-ref" value={bankReference} maxLength={100} onChange={(e) => setBankReference(e.target.value)} />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isLoading}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={!ready || isLoading}>
            {isLoading ? 'Saving…' : 'Record payment'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
