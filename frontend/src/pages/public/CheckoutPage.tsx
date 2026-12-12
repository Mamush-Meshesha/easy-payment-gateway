import { lazy, Suspense, useEffect, useState, type FormEvent } from 'react';
import { AlertTriangle, CheckCircle2, Clock, Loader2, QrCode, Smartphone, XCircle } from 'lucide-react';
import { AmountSummary, CheckoutResult, CheckoutShell } from '@/components/checkout/CheckoutShell';
import { ErrorState } from '@/components/patterns/ErrorState';
import { Button, buttonVariants } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useCheckout } from '@/hooks/useCheckout';
import {
  groupDigits,
  merchantRedirect,
  NATIONAL_PHONE_DIGITS,
  nationalDigits,
  startCheckout,
  type CheckoutSession,
} from '@/lib/checkout';
import { describeError } from '@/lib/errors';
import { formatMoney } from '@/lib/format';
import { ApiError } from '@/lib/apiError';
import { cn } from '@/lib/utils';

/** The dialog and QR library load only if the payer opens "Pay on another phone". */
const PayOnAnotherPhone = lazy(() => import('@/components/checkout/PayOnAnotherPhone'));

/** Seconds before a paid payer is sent back to the merchant automatically. */
const RETURN_AFTER_S = 5;

export default function CheckoutPage({ paymentId }: { paymentId: string }) {
  const { session, error, loading, reload } = useCheckout(paymentId);

  if (loading) {
    return (
      <CheckoutShell>
        <div role="status" className="flex items-center justify-center gap-2 p-10 text-sm text-muted-foreground">
          <Loader2 className="size-4 animate-spin" aria-hidden /> Loading payment…
        </div>
      </CheckoutShell>
    );
  }
  if (!session) {
    return (
      <CheckoutShell>
        <ErrorState error={error} title="This payment link cannot be opened" onRetry={reload} />
      </CheckoutShell>
    );
  }

  return (
    <CheckoutShell test={session.environment === 'TEST'}>
      <AmountSummary
        merchantName={session.merchantName}
        amount={session.amount}
        currency={session.currency}
        conversion={session.conversion}
        label={session.phase === 'succeeded' ? 'Paid to' : 'Pay'}
      />
      {session.phase === 'pay' && <PayForm session={session} onStarted={reload} />}
      {session.phase === 'waiting' && <Waiting session={session} />}
      {session.phase === 'succeeded' && <Paid session={session} />}
      {(session.phase === 'failed' || session.phase === 'cancelled' || session.phase === 'expired') && <Ended session={session} />}
    </CheckoutShell>
  );
}

function PayForm({ session, onStarted }: { session: CheckoutSession; onStarted: () => void }) {
  const [methodCode, setMethodCode] = useState(session.initialMethod);
  const [digits, setDigits] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [failure, setFailure] = useState<unknown>(null);
  const [showQr, setShowQr] = useState(false);

  const method = session.methods.find((m) => m.code === methodCode);
  const prefix = method?.phonePrefix ?? '';
  const phoneValid = digits.length === NATIONAL_PHONE_DIGITS;
  const cancelUrl = merchantRedirect(session.cancelUrl, session.id, 'CANCELLED');

  if (!method) {
    return (
      <CheckoutResult icon={<AlertTriangle />} tone="neutral" title="No way to pay yet">
        {session.merchantName} has not switched on a payment method for this payment. Please contact them.
      </CheckoutResult>
    );
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!phoneValid || submitting) return;
    setSubmitting(true);
    setFailure(null);
    try {
      const result = await startCheckout(session.id, method, `${prefix}${digits}`);
      if (result.redirectUrl) {
        window.location.assign(result.redirectUrl);
        return;
      }
      onStarted();
    } catch (err) {
      // Someone (another tab, a double tap) already started it: show its real state.
      if (err instanceof ApiError && err.status === 409) onStarted();
      else setFailure(err);
      setSubmitting(false);
    }
  };

  return (
    <form onSubmit={submit} className="space-y-5 p-5" noValidate>
      {session.methods.length > 1 ? (
        <fieldset className="space-y-2">
          <legend className="mb-2 text-sm font-medium">Pay with</legend>
          <div className="grid grid-cols-2 gap-2">
            {session.methods.map((m) => (
              <label
                key={m.code}
                className={cn(
                  'flex cursor-pointer items-center gap-2.5 rounded-lg border p-3 text-sm transition-colors has-focus-visible:ring-3 has-focus-visible:ring-ring/50',
                  m.code === methodCode ? 'border-primary bg-primary/5' : 'hover:bg-muted',
                )}
              >
                <input
                  type="radio"
                  name="method"
                  value={m.code}
                  checked={m.code === methodCode}
                  onChange={() => setMethodCode(m.code)}
                  className="sr-only"
                />
                <Smartphone className="size-4 shrink-0 text-muted-foreground" aria-hidden />
                <span className="min-w-0">
                  <span className="block truncate font-medium">{m.label}</span>
                  <span className="block truncate text-xs text-muted-foreground">{m.subtitle}</span>
                </span>
              </label>
            ))}
          </div>
        </fieldset>
      ) : (
        <p className="flex items-center gap-2 text-sm">
          <Smartphone className="size-4 text-muted-foreground" aria-hidden />
          Pay with <span className="font-medium">{method.label}</span>
        </p>
      )}

      <div className="space-y-2">
        <Label htmlFor="checkout-phone">{method.label} mobile number</Label>
        <div className="flex h-11 items-stretch overflow-hidden rounded-lg border border-input focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50">
          <span className="flex items-center border-r bg-muted px-3 text-sm text-muted-foreground tabular-nums">{prefix}</span>
          <Input
            id="checkout-phone"
            type="tel"
            inputMode="numeric"
            autoComplete="tel-national"
            placeholder={method.phonePlaceholder}
            value={groupDigits(digits)}
            onChange={(e) => setDigits(nationalDigits(e.target.value, prefix))}
            aria-describedby="checkout-phone-hint"
            className="h-full rounded-none border-0 text-base tabular-nums shadow-none focus-visible:ring-0"
          />
        </div>
        <p id="checkout-phone-hint" className="text-xs text-muted-foreground">
          {method.hint}
        </p>
      </div>

      {failure !== null && (
        <p role="alert" className="flex gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
          <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
          {describeError(failure).message}
        </p>
      )}

      <Button type="submit" className="h-11 w-full text-base" disabled={!phoneValid || submitting}>
        {submitting ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {submitting ? 'Sending request…' : `Pay ${formatMoney(session.amount, session.currency)}`}
      </Button>

      <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
        {cancelUrl ? (
          <a href={cancelUrl} className="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
            Cancel and return to {session.merchantName}
          </a>
        ) : (
          <span />
        )}
        <Button type="button" variant="ghost" size="sm" onClick={() => setShowQr(true)}>
          <QrCode aria-hidden /> Pay on another phone
        </Button>
      </div>

      {showQr && (
        <Suspense fallback={null}>
          <PayOnAnotherPhone session={session} onClose={() => setShowQr(false)} />
        </Suspense>
      )}
    </form>
  );
}

function Waiting({ session }: { session: CheckoutSession }) {
  const method = session.methods.find((m) => m.code === session.initialMethod);
  if (session.status === 'UNKNOWN') {
    return (
      <CheckoutResult icon={<Clock />} tone="info" title="Confirming your payment">
        We are checking the result with {method?.label ?? 'the provider'}. This page updates by itself. Please do not pay again.
      </CheckoutResult>
    );
  }
  return (
    <CheckoutResult icon={<Smartphone />} tone="info" title="Approve on your phone">
      <p>
        Open the {method?.label ?? 'payment'} prompt on your phone and enter your PIN to pay{' '}
        {formatMoney(session.amount, session.currency)}.
      </p>
      <p className="mt-3 inline-flex items-center gap-2">
        <Loader2 className="size-4 animate-spin" aria-hidden /> Waiting for confirmation…
      </p>
    </CheckoutResult>
  );
}

function Paid({ session }: { session: CheckoutSession }) {
  const returnUrl = merchantRedirect(session.returnUrl, session.id, 'SUCCEEDED');
  const [left, setLeft] = useState(RETURN_AFTER_S);

  useEffect(() => {
    if (!returnUrl) return;
    if (left <= 0) {
      window.location.assign(returnUrl);
      return;
    }
    const t = window.setTimeout(() => setLeft((s) => s - 1), 1000);
    return () => window.clearTimeout(t);
  }, [left, returnUrl]);

  return (
    <CheckoutResult
      icon={<CheckCircle2 />}
      tone="success"
      title="Payment successful"
      actions={
        returnUrl && (
          <a href={returnUrl} className={cn(buttonVariants(), 'h-11 w-full')}>
            Return to {session.merchantName}
          </a>
        )
      }
    >
      <p>
        Reference <span className="font-mono text-foreground">{session.id.slice(0, 8).toUpperCase()}</span>
      </p>
      {returnUrl ? (
        <p className="mt-1">Returning you to {session.merchantName} in {Math.max(left, 0)} s…</p>
      ) : (
        <p className="mt-1">You can close this page.</p>
      )}
    </CheckoutResult>
  );
}

const ENDED = {
  failed: { title: 'Payment failed', body: 'The payment was not completed and you were not charged. Ask the merchant for a new payment link to try again.' },
  cancelled: { title: 'Payment cancelled', body: 'This payment was cancelled. You were not charged.' },
  expired: { title: 'Payment link expired', body: 'This payment link is no longer valid. You were not charged. Ask the merchant for a new one.' },
} as const;

function Ended({ session }: { session: CheckoutSession }) {
  const copy = ENDED[session.phase as keyof typeof ENDED];
  const back = merchantRedirect(session.cancelUrl, session.id, session.status);
  return (
    <CheckoutResult
      icon={<XCircle />}
      tone={session.phase === 'failed' ? 'danger' : 'neutral'}
      title={copy.title}
      actions={
        back && (
          <a href={back} className={cn(buttonVariants({ variant: 'outline' }), 'h-11 w-full')}>
            Return to {session.merchantName}
          </a>
        )
      }
    >
      {copy.body}
    </CheckoutResult>
  );
}
