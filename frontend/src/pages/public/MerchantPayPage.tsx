import { useEffect, useState, type FormEvent } from 'react';
import { AlertTriangle, Loader2 } from 'lucide-react';
import { CheckoutShell } from '@/components/checkout/CheckoutShell';
import { ErrorState } from '@/components/patterns/ErrorState';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { getPublicMerchant, type PublicMerchant } from '@/lib/checkout';
import { createMerchantSession } from '@/lib/checkoutSession';
import { formatMoney, toMinorUnits } from '@/lib/format';
import { isValidUuid } from '@/lib/qrCheckout';
import { useText } from '@/payer/i18n';
import { navigate } from '@/payer/navigation';

const NOTE_MAX = 140;

interface Loaded {
  forId: string;
  merchant: PublicMerchant | null;
  error: unknown;
}

/** Opened from a merchant's permanent QR: the payer types the amount, then pays on /checkout/s. */
export default function MerchantPayPage({ merchantId }: { merchantId: string }) {
  const { t } = useText();
  const id = merchantId.trim().toLowerCase();

  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [tick, setTick] = useState(0);
  const [amount, setAmount] = useState('');
  const [note, setNote] = useState('');
  // One key per amount and note: a double tap reuses it, so only one payment is created.
  const [idemKey, setIdemKey] = useState(() => crypto.randomUUID());
  const [submitting, setSubmitting] = useState(false);
  const [failure, setFailure] = useState<unknown>(null);

  useEffect(() => {
    if (!isValidUuid(id)) return;
    let live = true;
    getPublicMerchant(id)
      .then((merchant) => live && setLoaded({ forId: id, merchant, error: null }))
      .catch((error: unknown) => live && setLoaded({ forId: id, merchant: null, error }));
    return () => {
      live = false;
    };
  }, [id, tick]);

  if (!isValidUuid(id)) {
    return (
      <CheckoutShell>
        <ErrorState error={new Error(t('link.broken'))} title={t('qr.invalid')} />
      </CheckoutShell>
    );
  }
  const current = loaded?.forId === id ? loaded : null;
  if (!current) {
    return (
      <CheckoutShell>
        <div role="status" className="flex items-center justify-center gap-2 p-10 text-sm text-muted-foreground">
          <Loader2 className="size-4 animate-spin" aria-hidden /> {t('merchant.checking')}
        </div>
      </CheckoutShell>
    );
  }
  const merchant = current.merchant;
  if (!merchant) {
    return (
      <CheckoutShell>
        <ErrorState error={current.error} title={t('merchant.unavailable')} onRetry={() => setTick((t) => t + 1)} />
      </CheckoutShell>
    );
  }

  const minor = toMinorUnits(amount, merchant.currency);
  const valid = minor !== null && minor > 0;

  const edit = (setter: (v: string) => void) => (v: string) => {
    setter(v);
    setIdemKey(crypto.randomUUID());
    setFailure(null);
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!valid || submitting) return;
    setSubmitting(true);
    setFailure(null);
    try {
      const session = await createMerchantSession(
        merchant.merchantId,
        { amount: minor, currency: merchant.currency, customerNote: note.trim() || undefined },
        idemKey,
      );
      navigate(`/checkout/s/${session}`);
    } catch (err) {
      setFailure(err);
      setSubmitting(false);
    }
  };

  return (
    <CheckoutShell>
      <div className="space-y-1 border-b p-5">
        <h1 className="text-xl font-semibold">{t('pay.to', { merchant: merchant.merchantName })}</h1>
      </div>
      <form onSubmit={submit} className="space-y-5 p-5" noValidate>
        <div className="space-y-2">
          <Label htmlFor="pay-amount">{t('amount')}</Label>
          <div dir="ltr" className="flex h-12 items-stretch overflow-hidden rounded-lg border border-input focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50">
            <span className="flex items-center border-r bg-muted px-3 text-sm font-medium text-muted-foreground">{merchant.currency}</span>
            <Input
              id="pay-amount"
              inputMode="decimal"
              autoComplete="off"
              placeholder="0.00"
              value={amount}
              onChange={(e) => edit(setAmount)(e.target.value.replace(/[^\d.]/g, ''))}
              aria-invalid={amount !== '' && !valid}
              aria-describedby="pay-amount-error"
              className="h-full rounded-none border-0 text-xl font-semibold tabular-nums shadow-none focus-visible:ring-0"
              autoFocus
            />
          </div>
          {amount !== '' && !valid && (
            <p id="pay-amount-error" className="text-xs text-destructive">
              {t('amount.invalid')}
            </p>
          )}
        </div>

        <div className="space-y-2">
          <Label htmlFor="pay-note">{t('note')}</Label>
          <Input
            id="pay-note"
            maxLength={NOTE_MAX}
            placeholder={t('note.example')}
            value={note}
            onChange={(e) => edit(setNote)(e.target.value)}
            className="h-11"
          />
        </div>

        {failure !== null && (
          <p role="alert" className="flex gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
            <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
            {t('error.generic')}
          </p>
        )}

        <Button type="submit" className="h-11 w-full text-base" disabled={!valid || submitting}>
          {submitting && <Loader2 className="animate-spin" aria-hidden />}
          {valid ? t('continue.amount', { amount: formatMoney(minor, merchant.currency) }) : t('continue')}
        </Button>
        <p className="text-center text-xs text-muted-foreground">{t('continue.hint')}</p>
      </form>
    </CheckoutShell>
  );
}
