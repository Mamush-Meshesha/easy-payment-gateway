import { useEffect, useState, type FormEvent } from 'react';
import { AlertTriangle, Loader2 } from 'lucide-react';
import { CheckoutShell } from '@/components/checkout/CheckoutShell';
import { ErrorState } from '@/components/patterns/ErrorState';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { createMerchantPayment, getPublicMerchant, type PublicMerchant } from '@/lib/checkout';
import { describeError } from '@/lib/errors';
import { formatMoney, toMinorUnits } from '@/lib/format';
import { isValidUuid } from '@/lib/qrCheckout';
import { navigate } from '@/payer/navigation';

const NOTE_MAX = 140;

interface Loaded {
  forId: string;
  merchant: PublicMerchant | null;
  error: unknown;
}

/** Opened from a merchant's permanent QR: the payer types the amount, then pays on /checkout. */
export default function MerchantPayPage({ merchantId }: { merchantId: string }) {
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
        <ErrorState error={new Error('This QR code is not a valid EasyPay merchant code.')} title="Invalid QR code" />
      </CheckoutShell>
    );
  }
  const current = loaded?.forId === id ? loaded : null;
  if (!current) {
    return (
      <CheckoutShell>
        <div role="status" className="flex items-center justify-center gap-2 p-10 text-sm text-muted-foreground">
          <Loader2 className="size-4 animate-spin" aria-hidden /> Checking merchant…
        </div>
      </CheckoutShell>
    );
  }
  const merchant = current.merchant;
  if (!merchant) {
    return (
      <CheckoutShell>
        <ErrorState error={current.error} title="This merchant cannot take payments right now" onRetry={() => setTick((t) => t + 1)} />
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
      const paymentId = await createMerchantPayment(
        merchant.merchantId,
        { amount: minor, currency: merchant.currency, customerNote: note.trim() || undefined },
        idemKey,
      );
      navigate(`/checkout/${paymentId}`);
    } catch (err) {
      setFailure(err);
      setSubmitting(false);
    }
  };

  return (
    <CheckoutShell>
      <div className="space-y-1 border-b p-5">
        <p className="text-sm text-muted-foreground">Pay</p>
        <h1 className="text-xl font-semibold">{merchant.merchantName}</h1>
      </div>
      <form onSubmit={submit} className="space-y-5 p-5" noValidate>
        <div className="space-y-2">
          <Label htmlFor="pay-amount">Amount</Label>
          <div className="flex h-12 items-stretch overflow-hidden rounded-lg border border-input focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50">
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
              Enter an amount above zero with at most the currency's decimal places.
            </p>
          )}
        </div>

        <div className="space-y-2">
          <Label htmlFor="pay-note">
            Note for the merchant <span className="font-normal text-muted-foreground">(optional)</span>
          </Label>
          <Input
            id="pay-note"
            maxLength={NOTE_MAX}
            placeholder="Order number or table"
            value={note}
            onChange={(e) => edit(setNote)(e.target.value)}
            className="h-11"
          />
        </div>

        {failure !== null && (
          <p role="alert" className="flex gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
            <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
            {describeError(failure).message}
          </p>
        )}

        <Button type="submit" className="h-11 w-full text-base" disabled={!valid || submitting}>
          {submitting && <Loader2 className="animate-spin" aria-hidden />}
          {valid ? `Continue to pay ${formatMoney(minor, merchant.currency)}` : 'Continue'}
        </Button>
        <p className="text-center text-xs text-muted-foreground">You choose how to pay on the next step.</p>
      </form>
    </CheckoutShell>
  );
}
