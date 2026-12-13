import { lazy, Suspense, useState, type FormEvent } from 'react';
import { AlertTriangle, Loader2, QrCode } from 'lucide-react';
import { AmountSummary, CheckoutResult, CheckoutShell } from '@/components/checkout/CheckoutShell';
import { MethodPicker } from '@/components/checkout/MethodPicker';
import { PaymentState } from '@/components/checkout/PaymentState';
import { PhoneField } from '@/components/checkout/PhoneField';
import { ErrorState } from '@/components/patterns/ErrorState';
import { Button } from '@/components/ui/button';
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
import { useText } from '@/payer/i18n';

/** The dialog and QR library load only if the payer opens "Pay on another phone". */
const PayOnAnotherPhone = lazy(() => import('@/components/checkout/PayOnAnotherPhone'));

/** A payment a merchant made through the API, paid at home with one of its methods. */
export default function CheckoutPage({ paymentId }: { paymentId: string }) {
  const { t } = useText();
  const { session, error, loading, reload } = useCheckout(paymentId);

  if (loading) {
    return (
      <CheckoutShell>
        <div role="status" className="flex items-center justify-center gap-2 p-10 text-sm text-muted-foreground">
          <Loader2 className="size-4 animate-spin" aria-hidden /> {t('loading')}
        </div>
      </CheckoutShell>
    );
  }
  if (!session) {
    return (
      <CheckoutShell>
        <ErrorState error={error} title={t('link.broken')} onRetry={reload} />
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
        paid={session.phase === 'succeeded'}
      />
      {session.phase === 'pay' ? (
        <PayForm session={session} onStarted={reload} />
      ) : (
        <PaymentState payment={{ ...session, method: session.methods.find((m) => m.code === session.initialMethod)?.label }} />
      )}
    </CheckoutShell>
  );
}

function PayForm({ session, onStarted }: { session: CheckoutSession; onStarted: () => void }) {
  const { t } = useText();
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
      <CheckoutResult icon={<AlertTriangle />} tone="neutral" title={t('none.title')}>
        {t('none.body', { merchant: session.merchantName })}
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
      <MethodPicker methods={session.methods.map((m) => ({ code: m.code, name: m.label }))} value={methodCode} onChange={setMethodCode} />

      <PhoneField
        id="checkout-phone"
        label={t('phone', { method: method.label })}
        prefix={prefix}
        value={groupDigits(digits)}
        example={method.phonePlaceholder}
        onChange={(v) => setDigits(nationalDigits(v, prefix))}
        hint={t('phone.hint', { method: method.label })}
      />

      {failure !== null && (
        <p role="alert" className="flex gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
          <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
          {describeError(failure).message}
        </p>
      )}

      <Button type="submit" className="h-11 w-full text-base" disabled={!phoneValid || submitting}>
        {submitting ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {submitting ? t('pay.sending') : t('pay.button', { amount: formatMoney(session.amount, session.currency) })}
      </Button>

      <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
        {cancelUrl ? (
          <a href={cancelUrl} className="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
            {t('cancel', { merchant: session.merchantName })}
          </a>
        ) : (
          <span />
        )}
        <Button type="button" variant="ghost" size="sm" onClick={() => setShowQr(true)}>
          <QrCode aria-hidden /> {t('other.phone')}
        </Button>
      </div>

      {showQr && (
        <Suspense fallback={null}>
          <PayOnAnotherPhone path={`/checkout/${session.id}`} title={`${session.merchantName} · ${formatMoney(session.amount, session.currency)}`} onClose={() => setShowQr(false)} />
        </Suspense>
      )}
    </form>
  );
}
