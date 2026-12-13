import { useEffect, useState } from 'react';
import { CheckCircle2, Clock, Loader2, ShieldCheck, Smartphone, XCircle } from 'lucide-react';
import { CheckoutResult } from '@/components/checkout/CheckoutShell';
import { buttonVariants } from '@/components/ui/button';
import { merchantRedirect, type CheckoutPhase } from '@/lib/checkout';
import { formatMoney } from '@/lib/format';
import { cn } from '@/lib/utils';
import { useText } from '@/payer/i18n';

/** Seconds before a paid payer is sent back to the merchant automatically. */
const RETURN_AFTER_S = 5;

/** A payment that was started, as its payer sees it. */
export interface StartedPayment {
  id: string;
  status: string;
  phase: CheckoutPhase;
  amount: number;
  currency: string;
  merchantName: string;
  /** The wallet or bank, to show. */
  method?: string;
  returnUrl?: string;
  cancelUrl?: string;
  continueUrl?: string;
}

/** What a payer sees once a payment was started: being checked, waiting, paid or ended. */
export function PaymentState({ payment }: { payment: StartedPayment }) {
  if (payment.phase === 'review') return <InReview payment={payment} />;
  if (payment.phase === 'waiting') return <Waiting payment={payment} />;
  if (payment.phase === 'succeeded') return <Paid payment={payment} />;
  return <Ended phase={payment.phase === 'cancelled' || payment.phase === 'expired' ? payment.phase : 'failed'} payment={payment} />;
}

type Props = { payment: StartedPayment };

function InReview({ payment }: Props) {
  const { t } = useText();
  return (
    <CheckoutResult icon={<ShieldCheck />} tone="info" title={t('review.title')}>
      {t('review.body', { merchant: payment.merchantName })}
    </CheckoutResult>
  );
}

function Waiting({ payment }: Props) {
  const { t } = useText();
  const method = payment.method ?? 'EasyPay';
  const amount = formatMoney(payment.amount, payment.currency);
  if (payment.status === 'UNKNOWN') {
    return (
      <CheckoutResult icon={<Clock />} tone="info" title={t('unknown.title')}>
        {t('unknown.body', { method })}
      </CheckoutResult>
    );
  }
  if (payment.continueUrl && payment.status !== 'PROCESSING') {
    return (
      <CheckoutResult
        icon={<Smartphone />}
        tone="info"
        title={t('finish.title')}
        actions={
          <a href={payment.continueUrl} className={cn(buttonVariants(), 'h-11 w-full')}>
            {t('finish.button', { method })}
          </a>
        }
      >
        {t('finish.body', { method, amount })}
      </CheckoutResult>
    );
  }
  return (
    <CheckoutResult icon={<Smartphone />} tone="info" title={t('approve.title')}>
      <p>{t('approve.body', { method, amount })}</p>
      <p className="mt-3 inline-flex items-center gap-2">
        <Loader2 className="size-4 animate-spin" aria-hidden /> {t('approve.waiting')}
      </p>
    </CheckoutResult>
  );
}

function Paid({ payment }: Props) {
  const { t } = useText();
  const merchant = payment.merchantName;
  const returnUrl = merchantRedirect(payment.returnUrl, payment.id, 'SUCCEEDED');
  const [left, setLeft] = useState(RETURN_AFTER_S);

  useEffect(() => {
    if (!returnUrl) return;
    if (left <= 0) {
      window.location.assign(returnUrl);
      return;
    }
    const timer = window.setTimeout(() => setLeft((s) => s - 1), 1000);
    return () => window.clearTimeout(timer);
  }, [left, returnUrl]);

  return (
    <CheckoutResult
      icon={<CheckCircle2 />}
      tone="success"
      title={t('paid.title')}
      actions={
        returnUrl && (
          <a href={returnUrl} className={cn(buttonVariants(), 'h-11 w-full')}>
            {t('return', { merchant })}
          </a>
        )
      }
    >
      <p>
        {t('reference')} <span className="font-mono text-foreground">{payment.id.slice(-8).toUpperCase()}</span>
      </p>
      <p className="mt-1">{returnUrl ? t('returning', { merchant, seconds: Math.max(left, 0) }) : t('close.page')}</p>
    </CheckoutResult>
  );
}

/** A payment, or a link, that can no longer be paid. */
export function Ended({ phase, payment }: { phase: 'failed' | 'cancelled' | 'expired'; payment: Pick<StartedPayment, 'id' | 'status' | 'merchantName' | 'cancelUrl'> }) {
  const { t } = useText();
  const back = merchantRedirect(payment.cancelUrl, payment.id, payment.status);
  return (
    <CheckoutResult
      icon={<XCircle />}
      tone={phase === 'failed' ? 'danger' : 'neutral'}
      title={t(`${phase}.title`)}
      actions={
        back && (
          <a href={back} className={cn(buttonVariants({ variant: 'outline' }), 'h-11 w-full')}>
            {t('return', { merchant: payment.merchantName })}
          </a>
        )
      }
    >
      {t(`${phase}.body`)}
    </CheckoutResult>
  );
}
