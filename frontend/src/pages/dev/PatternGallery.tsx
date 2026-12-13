import type { ColumnDef } from '@tanstack/react-table';
import { ArrowLeftRight, CreditCard, Download, Plus, TrendingUp, Wallet } from 'lucide-react';
import { useState } from 'react';
import { ThemeToggle } from '@/components/theme/ThemeToggle';
import { Button } from '@/components/ui/button';
import {
  CopyableText,
  DataTable,
  DateTime,
  EmptyState,
  ErrorState,
  FilterBar,
  KeyValueList,
  Money,
  PageHeader,
  StatCard,
  StatusBadge,
  Timeline,
} from '@/components/patterns';
import { ApiError } from '@/lib/http';

/** Dev-only reference page for the shared patterns (route /dev/patterns, not in production builds). */

interface SamplePayment {
  id: string;
  customer: string;
  amount: number;
  currency: string;
  status: string;
  createdAt: string;
}

const now = Date.now();
const SAMPLE: SamplePayment[] = [
  { id: 'pay_8f2a91c0', customer: 'Abebe Kebede', amount: 125050, currency: 'ETB', status: 'SUCCEEDED', createdAt: new Date(now - 4 * 60e3).toISOString() },
  { id: 'pay_77b1d4e2', customer: 'Wanjiru Kamau', amount: 2460061, currency: 'KES', status: 'COMPLETION_PENDING', createdAt: new Date(now - 52 * 60e3).toISOString() },
  { id: 'pay_1c9e0b55', customer: 'Okello James', amount: 150000, currency: 'UGX', status: 'FAILED', createdAt: new Date(now - 5 * 3600e3).toISOString() },
  { id: 'pay_4d6f3a10', customer: 'Sana Ben Ali', amount: 12345, currency: 'TND', status: 'REFUNDED', createdAt: new Date(now - 30 * 3600e3).toISOString() },
  { id: 'pay_e03b7c88', customer: 'Acme Ltd', amount: 9900, currency: 'USD', status: 'PENDING', createdAt: new Date(now - 72 * 3600e3).toISOString() },
];

const columns: ColumnDef<SamplePayment>[] = [
  { accessorKey: 'id', header: 'Payment', cell: ({ row }) => <CopyableText value={row.original.id} />, meta: { hideOnMobile: true } },
  { accessorKey: 'customer', header: 'Customer', meta: { primary: true } },
  { accessorKey: 'status', header: 'Status', cell: ({ row }) => <StatusBadge status={row.original.status} /> },
  {
    accessorKey: 'amount',
    header: 'Amount',
    cell: ({ row }) => <Money amount={row.original.amount} currency={row.original.currency} />,
    meta: { align: 'right' },
  },
  { accessorKey: 'createdAt', header: 'Created', cell: ({ row }) => <DateTime value={row.original.createdAt} format="relative" /> },
];

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="space-y-3">
      <h2 className="text-sm font-semibold tracking-wide text-muted-foreground uppercase">{title}</h2>
      {children}
    </section>
  );
}

export default function PatternGallery() {
  const [search, setSearch] = useState('');
  const rows = SAMPLE.filter((p) => p.customer.toLowerCase().includes(search.toLowerCase()));

  return (
    <div className="mx-auto max-w-6xl space-y-10 p-4 sm:p-6 lg:p-8">
      <PageHeader
        eyebrow="Dev · Patterns"
        title="Payments"
        description="Every payment across your channels, in all currencies."
        actions={
          <>
            <ThemeToggle />
            <Button variant="outline">
              <Download /> Export
            </Button>
            <Button>
              <Plus /> New payment link
            </Button>
          </>
        }
      />

      <Section title="Stat cards">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <StatCard label="Gross volume" value={<Money amount={1284530075} currency="ETB" compact />} icon={Wallet} delta={0.124} hint="vs last 7 days" />
          <StatCard label="Payments" value="3,482" icon={CreditCard} delta={0.051} hint="vs last 7 days" />
          <StatCard label="Failure rate" value="2.4%" icon={TrendingUp} delta={0.008} invertDelta hint="vs last 7 days" />
          <StatCard label="Cross-border" value="—" icon={ArrowLeftRight} loading />
        </div>
      </Section>

      <Section title="Data table">
        <FilterBar search={search} onSearchChange={setSearch} searchPlaceholder="Search customers" onReset={search ? () => setSearch('') : undefined} />
        <DataTable columns={columns} data={rows} getRowId={(r) => r.id} onRowClick={() => undefined} pageSize={4} empty={{ title: 'No payments match', description: 'Try a different search.' }} />
      </Section>

      <div className="grid gap-6 lg:grid-cols-2">
        <Section title="Loading table">
          <DataTable columns={columns} data={undefined} loading />
        </Section>
        <Section title="Error and empty">
          <div className="divide-y rounded-xl border bg-card">
            <ErrorState error={new ApiError(502, 'upstream_unavailable', 'The payment service did not answer in time.', 'req_7c1e9a')} onRetry={() => undefined} />
            <EmptyState title="No disputes" description="When a customer disputes a payment it shows up here." />
          </div>
        </Section>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Section title="Key / value">
          <div className="rounded-xl border bg-card px-4">
            <KeyValueList
              items={[
                { label: 'Payment ID', value: <CopyableText value="pay_8f2a91c0e4b6" /> },
                { label: 'Amount', value: <Money amount={125050} currency="ETB" /> },
                { label: 'Refund', value: <Money amount={-25000} currency="ETB" signed /> },
                { label: 'Status', value: <StatusBadge status="SUCCEEDED" /> },
                { label: 'Created', value: <DateTime value={SAMPLE[0].createdAt} /> },
              ]}
            />
          </div>
        </Section>
        <Section title="Timeline">
          <div className="rounded-xl border bg-card p-4">
            <Timeline
              events={[
                { id: '3', title: 'Webhook delivered', at: new Date(now - 3 * 60e3), status: 'DELIVERED', description: 'payment.succeeded → 200 OK in 182 ms' },
                { id: '2', title: 'Payment succeeded', at: new Date(now - 4 * 60e3), status: 'SUCCEEDED' },
                { id: '1', title: 'Payment created', at: new Date(now - 5 * 60e3), status: 'PENDING', description: 'Telebirr · ETB 1,250.50' },
              ]}
            />
          </div>
        </Section>
      </div>

      <Section title="Status badges">
        <div className="flex flex-wrap gap-2">
          {['SUCCEEDED', 'PENDING', 'COMPLETION_PENDING', 'FAILED', 'REFUNDED', 'CANCELLED', 'UNDER_REVIEW', 'DEAD_LETTER'].map((s) => (
            <StatusBadge key={s} status={s} />
          ))}
        </div>
      </Section>
    </div>
  );
}
