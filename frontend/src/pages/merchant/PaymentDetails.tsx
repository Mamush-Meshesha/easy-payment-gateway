import { ArrowLeft, Globe, QrCode, Undo2 } from 'lucide-react';
import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { QrCodeDisplay } from '@/components/common/QrCodeDisplay';
import {
  CopyableText,
  DateTime,
  EmptyState,
  ErrorState,
  KeyValueList,
  Money,
  PageHeader,
  PageLoader,
  Panel,
  StatusBadge,
  Timeline,
  type KeyValueItem,
} from '@/components/patterns';
import { useCan } from '@/hooks/useSession';
import { formatDateTime, formatDuration } from '@/lib/format';
import { humanizeStatus } from '@/lib/status';
import { LEG_LABELS, LEG_ORDER, refundableAmount } from '@/lib/payments';
import { useGetPaymentQuery, type PaymentDetail, type PaymentLeg } from '@/services/api/paymentApi';
import { useGetRefundsQuery } from '@/services/api/refundApi';
import { Skeleton } from '@/components/ui/skeleton';
import { RefundDialog } from './payment/RefundDialog';

/** The payer can still pay, so the checkout link is worth showing. */
const AWAITING_PAYER = new Set(['CREATED', 'INITIATED', 'PENDING', 'REQUIRES_ACTION']);

const backLink = (
  <Link to="/dashboard/payments" className="inline-flex items-center gap-1 hover:text-foreground">
    <ArrowLeft className="size-4" aria-hidden /> Payments
  </Link>
);

export default function PaymentDetails() {
  const { id = '' } = useParams<{ id: string }>();
  const { data: payment, error, isLoading, refetch } = useGetPaymentQuery(id, { skip: !id });
  const can = useCan();
  const [refundOpen, setRefundOpen] = useState(false);

  if (isLoading) return <PageLoader />;
  if (error || !payment) {
    return (
      <>
        <PageHeader eyebrow={backLink} title="Payment" />
        <Panel>
          <ErrorState error={error ?? new Error('Payment not found')} title="Could not load this payment" onRetry={refetch} />
        </Panel>
      </>
    );
  }

  const refundable = refundableAmount(payment);
  const checkoutUrl = `${window.location.origin}/checkout/${payment.id}`;

  return (
    <>
      <PageHeader
        eyebrow={backLink}
        title={
          <span className="flex flex-wrap items-center gap-3">
            <Money amount={payment.amount} currency={payment.currency} />
            <StatusBadge status={payment.status} />
          </span>
        }
        description={
          <>
            {payment.merchantReference || 'No reference'} · <DateTime value={payment.createdAt} />
          </>
        }
        actions={
          can('payments.refund') &&
          refundable > 0 && (
            <Button variant="outline" onClick={() => setRefundOpen(true)}>
              <Undo2 /> Refund
            </Button>
          )
        }
      />

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <Panel title="Summary" flush>
            <KeyValueList className="px-4 sm:px-5" items={summaryItems(payment)} />
          </Panel>

          {payment.isCrossBorder && <CrossBorderPanel payment={payment} />}

          <Panel title="Activity">
            {payment.history.length ? (
              <Timeline
                events={[...payment.history].reverse().map((h, i) => ({
                  id: `${h.at}-${i}`,
                  title: humanizeStatus(h.status),
                  status: h.status,
                  at: h.at,
                  description: h.reason ?? undefined,
                }))}
              />
            ) : (
              <EmptyState title="No activity recorded yet" />
            )}
          </Panel>
        </div>

        <div className="space-y-6">
          {AWAITING_PAYER.has(payment.status) && (
            <Panel
              title="Checkout"
              description="Share the link or let the payer scan the code."
              actions={
                <Button variant="ghost" size="sm" render={<a href={`/qr/${payment.id}`} target="_blank" rel="noopener noreferrer" />}>
                  <QrCode /> Full screen
                </Button>
              }
            >
              <div className="space-y-4">
                <QrCodeDisplay value={checkoutUrl} size={180} compact downloadFileName={`easypay-${payment.id.slice(0, 8)}.png`} />
                <CopyableText value={checkoutUrl} />
              </div>
            </Panel>
          )}

          <Panel title="Payment ID">
            <CopyableText value={payment.id} />
          </Panel>

          {payment.status === 'SUCCEEDED' && <RefundsPanel paymentId={payment.id} />}
        </div>
      </div>

      {refundOpen && (
        <RefundDialog
          open={refundOpen}
          onOpenChange={setRefundOpen}
          paymentId={payment.id}
          currency={payment.currency}
          refundable={refundable}
          crossBorder={payment.isCrossBorder}
        />
      )}
    </>
  );
}

const REFUNDS_SHOWN = 5;

function RefundsPanel({ paymentId }: { paymentId: string }) {
  const { data, isLoading, error, refetch } = useGetRefundsQuery({ paymentId, limit: REFUNDS_SHOWN });
  const more = (data?.total ?? 0) > REFUNDS_SHOWN;
  return (
    <Panel
      title="Refunds"
      actions={
        more && (
          <Link to={`/dashboard/refunds?paymentId=${paymentId}`} className="text-xs font-medium text-primary hover:underline">
            View all
          </Link>
        )
      }
      flush
    >
      {isLoading ? (
        <div className="p-4"><Skeleton className="h-5 w-2/3" /></div>
      ) : error ? (
        <ErrorState error={error} onRetry={refetch} className="py-6" />
      ) : !data?.data.length ? (
        <p className="p-4 text-sm text-muted-foreground sm:px-5">No refunds.</p>
      ) : (
        <ul className="divide-y">
          {data.data.map((r) => (
            <li key={r.id} className="flex items-start justify-between gap-3 px-4 py-3 sm:px-5">
              <div className="min-w-0">
                <Money amount={r.amount} currency={r.currency} className="text-sm font-medium" />
                {r.merchantCurrency && r.merchantAmount !== null && (
                  <p className="text-xs text-muted-foreground">
                    Cost you <Money amount={r.merchantAmount} currency={r.merchantCurrency} />
                  </p>
                )}
                <p className="line-clamp-2 text-xs text-muted-foreground">{r.reason || 'No reason given'}</p>
                <p className="text-xs text-muted-foreground">{formatDateTime(r.createdAt)}</p>
              </div>
              <StatusBadge status={r.status} />
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}

function summaryItems(p: PaymentDetail): KeyValueItem[] {
  const items: KeyValueItem[] = [
    { label: 'Amount', value: <Money amount={p.amount} currency={p.currency} /> },
    {
      label: 'Fee',
      value: (
        <>
          <Money amount={p.feeAmount} currency={p.currency} />
          {p.taxAmount > 0 && (
            <span className="text-muted-foreground">
              {' '}
              incl. <Money amount={p.taxAmount} currency={p.currency} /> tax
            </span>
          )}
        </>
      ),
    },
  ];
  if (p.refundedAmount > 0) items.push({ label: 'Refunded', value: <Money amount={-p.refundedAmount} currency={p.currency} signed /> });
  items.push(
    { label: 'Method', value: humanizeStatus(p.method) },
    { label: 'Reference', value: p.merchantReference || '—' },
    { label: 'Customer', value: p.customerId ? <span className="font-mono text-xs">{p.customerId}</span> : '—' },
    { label: 'Created', value: formatDateTime(p.createdAt) },
    { label: 'Last updated', value: formatDateTime(p.updatedAt) },
  );
  return items;
}

/** A settlement that failed before any payout started is just a failed payment. */
function settlementNote(p: PaymentDetail): string {
  const payoutFailed = p.legs.some((l) => l.leg === 'PAYOUT' && l.status === 'FAILED');
  return p.settlementStatus === 'FAILED' && !payoutFailed ? '' : (p.settlementStatus ?? '');
}

const SETTLEMENT_NOTES: Record<string, React.ReactNode> = {
  FAILED: (
    <>
      <strong className="font-medium">The payout to you failed.</strong> Check your payout destination on the{' '}
      <Link to="/dashboard/settlements" className="underline underline-offset-2">
        settlements page
      </Link>
      ; we try again as soon as you change it. If it cannot be paid in time, the payer gets the money back.
    </>
  ),
  RETURN_PENDING: 'This payment could not be paid out to you, so it is going back to the payer.',
  RETURNED: 'This payment could not be paid out to you and was returned to the payer in full.',
  RETURN_FAILED: 'This payment could not be paid out to you, and its return to the payer needs our support team.',
};

function CrossBorderPanel({ payment: p }: { payment: PaymentDetail }) {
  const legs = [...p.legs].sort((a, b) => rank(a.leg) - rank(b.leg));
  return (
    <Panel
      title={
        <span className="inline-flex items-center gap-2">
          <Globe className="size-4 text-muted-foreground" aria-hidden /> Cross-border journey
        </span>
      }
      description={p.payerCountry ? `Payer in ${p.payerCountry}` : undefined}
      actions={p.settlementStatus && <StatusBadge status={p.settlementStatus} />}
    >
      <dl className="grid gap-4 pb-5 sm:grid-cols-3">
        <Figure label="Payer paid">
          <Money amount={p.amount} currency={p.currency} />
        </Figure>
        <Figure label="Exchange rate">
          {p.fxRate ? (
            <span className="tabular-nums">
              1 {p.currency} = {p.fxRate} {p.settlementCurrency}
            </span>
          ) : (
            '—'
          )}
        </Figure>
        <Figure label="You receive">
          {p.settlementCurrency ? <Money amount={p.settlementAmount} currency={p.settlementCurrency} /> : '—'}
        </Figure>
      </dl>
      {SETTLEMENT_NOTES[settlementNote(p)] && (
        <div role="status" className="mb-4 rounded-lg border border-warning/40 bg-warning/10 p-3 text-sm">
          {SETTLEMENT_NOTES[settlementNote(p)]}
        </div>
      )}
      {legs.length ? (
        <ol className="divide-y rounded-lg border">
          {legs.map((leg) => (
            <LegRow key={leg.leg} leg={leg} />
          ))}
        </ol>
      ) : (
        <p className="text-sm text-muted-foreground">No legs have started yet.</p>
      )}
      <p className="mt-3 text-xs text-muted-foreground">
        {p.reconciledAt
          ? `Matched with our partners’ statements ${formatDateTime(p.reconciledAt)}.`
          : 'Not matched with our partners’ statements yet. They usually arrive the next day.'}
      </p>
    </Panel>
  );
}

function rank(leg: string): number {
  const i = LEG_ORDER.indexOf(leg);
  return i === -1 ? LEG_ORDER.length : i;
}

function Figure({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-base font-medium">{children}</dd>
    </div>
  );
}

function LegRow({ leg }: { leg: PaymentLeg }) {
  return (
    <li className="flex flex-col gap-2 p-3 sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0 space-y-0.5">
        <p className="text-sm font-medium">{LEG_LABELS[leg.leg] ?? humanizeStatus(leg.leg)}</p>
        <p className="text-xs text-muted-foreground">
          {leg.providerCode && <Badge variant="outline" className="mr-2 font-mono">{leg.providerCode}</Badge>}
          {leg.completedAt ? `Completed ${formatDateTime(leg.completedAt)} · took ${formatDuration(leg.startedAt, leg.completedAt)}` : `Started ${formatDateTime(leg.startedAt)}`}
        </p>
        {!leg.completedAt && leg.expectedAt && new Date(leg.expectedAt) > new Date() && (
          <p className="text-xs text-muted-foreground">The banks are closed. Next settlement {formatDateTime(leg.expectedAt)}</p>
        )}
      </div>
      <div className="flex items-center gap-3 sm:text-right">
        <div className="text-sm">
          <Money amount={leg.amount} currency={leg.currency} />
          {leg.costAmount > 0 && leg.costCurrency && (
            <p className="text-xs text-muted-foreground">
              Cost <Money amount={leg.costAmount} currency={leg.costCurrency} />
            </p>
          )}
        </div>
        <StatusBadge status={leg.status} />
      </div>
    </li>
  );
}
