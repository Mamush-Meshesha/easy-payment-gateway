import type { ColumnDef } from '@tanstack/react-table';
import { Printer } from 'lucide-react';
import { useState } from 'react';
import { DataTable, DateTime, Money, PageHeader } from '@/components/patterns';
import { Button } from '@/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { useSession } from '@/hooks/useSession';
import { formatNumber } from '@/lib/format';
import { useGetInvoicesQuery, type Invoice, type InvoiceParty } from '@/services/api/settlementApi';

const monthName = (period: string) => new Date(`${period}-01T00:00:00Z`).toLocaleDateString(undefined, { month: 'long', year: 'numeric', timeZone: 'UTC' });

export default function Invoices() {
  const { isTest } = useSession();
  const invoices = useGetInvoicesQuery();
  const [open, setOpen] = useState<Invoice | null>(null);
  const columns: ColumnDef<Invoice>[] = [
    {
      accessorKey: 'period',
      header: 'Month',
      meta: { primary: true },
      cell: ({ row }) => (
        <span className="grid">
          <span className="font-medium">{monthName(row.original.period)}</span>
          <span className="font-mono text-xs text-muted-foreground">{row.original.number}</span>
        </span>
      ),
    },
    {
      id: 'total',
      header: 'Fees with tax',
      enableSorting: false,
      cell: ({ row }) => (
        <span className="grid">
          {row.original.lines.map((l) => (
            <Money key={l.currency + l.taxCountry} amount={l.fee + l.tax} currency={l.currency} />
          ))}
        </span>
      ),
    },
    { accessorKey: 'issuedAt', header: 'Issued', meta: { hideOnMobile: true }, cell: ({ row }) => <DateTime value={row.original.issuedAt} /> },
    {
      id: 'actions',
      header: '',
      enableSorting: false,
      cell: ({ row }) => (
        <span className="flex justify-end">
          <Button variant="outline" size="sm" onClick={() => setOpen(row.original)}>
            View
          </Button>
        </span>
      ),
    },
  ];
  return (
    <>
      <PageHeader title="Invoices" description={`Our fees, month by month. They were taken out of your payments, so there is nothing to pay.${isTest ? ' Test invoices have no legal value.' : ''}`} />
      <DataTable
        columns={columns}
        data={invoices.data}
        loading={invoices.isLoading}
        error={invoices.error}
        onRetry={invoices.refetch}
        getRowId={(i) => i.id}
        empty={{ title: 'No invoices yet', description: 'The first one is issued after a month with payments.' }}
      />
      {open && <InvoiceDialog invoice={open} onClose={() => setOpen(null)} />}
    </>
  );
}

function Party({ label, party }: { label: string; party: InvoiceParty }) {
  return (
    <div className="grid content-start gap-0.5 text-sm">
      <span className="text-xs text-muted-foreground">{label}</span>
      <span className="font-medium">{party.name || 'Not set'}</span>
      {[party.address, party.country, party.taxId && `Tax ID ${party.taxId}`].filter(Boolean).map((v) => (
        <span key={String(v)}>{v}</span>
      ))}
    </div>
  );
}

function InvoiceDialog({ invoice, onClose }: { invoice: Invoice; onClose: () => void }) {
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="print-area max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Invoice {invoice.number}</DialogTitle>
          <DialogDescription>
            Payment fees for {monthName(invoice.period)} · issued <DateTime value={invoice.issuedAt} />
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          <Party label="From" party={invoice.seller} />
          <Party label="To" party={invoice.buyer} />
        </div>
        {invoice.lines.map((l) => (
          <dl key={l.currency + l.taxCountry} className="grid grid-cols-[1fr_auto] gap-y-1.5 rounded-lg border p-4 text-sm">
            <dt>
              Payments in {l.currency}
              <span className="block text-xs text-muted-foreground">
                {formatNumber(l.payments)} payments{l.returned > 0 ? `, less ${formatNumber(l.returned)} returned to the payer` : ''}
              </span>
            </dt>
            <dd className="text-right text-muted-foreground">
              <Money amount={l.volume} currency={l.currency} />
            </dd>
            <dt>Fees</dt>
            <dd className="text-right">
              <Money amount={l.fee} currency={l.currency} />
            </dd>
            <dt>Tax{l.taxCountry ? ` (${l.taxCountry})` : ''}</dt>
            <dd className="text-right">
              <Money amount={l.tax} currency={l.currency} />
            </dd>
            <dt className="border-t pt-1.5 font-medium">Total</dt>
            <dd className="border-t pt-1.5 text-right font-medium">
              <Money amount={l.fee + l.tax} currency={l.currency} />
            </dd>
          </dl>
        ))}
        <p className="text-sm text-muted-foreground">Paid in full: the fees were taken out of the payments.</p>
        <DialogFooter className="print:hidden">
          <Button variant="outline" onClick={onClose}>
            Close
          </Button>
          <Button onClick={() => window.print()}>
            <Printer className="size-4" aria-hidden /> Print or save as PDF
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
