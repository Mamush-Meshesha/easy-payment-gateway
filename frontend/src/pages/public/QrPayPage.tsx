import { useEffect, useState, type FormEvent } from 'react';
import { CheckCircle2, Loader2, Printer, ScanLine, Smartphone, XCircle } from 'lucide-react';
import { AmountSummary, CheckoutResult, CheckoutShell } from '@/components/checkout/CheckoutShell';
import { QrCodeDisplay } from '@/components/common/QrCodeDisplay';
import { CopyButton } from '@/components/patterns/CopyButton';
import { ErrorState } from '@/components/patterns/ErrorState';
import { Button, buttonVariants } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useCheckout } from '@/hooks/useCheckout';
import { navigate } from '@/payer/navigation';
import { storedMerchantId } from '@/store/slices/storageKeys';
import { getPublicMerchant, type PublicMerchant } from '@/lib/checkout';
import { ApiError } from '@/lib/apiError';
import { isValidUuid, parseQrCheckoutTarget } from '@/lib/qrCheckout';
import { cn } from '@/lib/utils';

const QR_SIZE = 240;

/**
 * A QR to show the payer:
 * - `/qr/:id` with a merchant id: the merchant's permanent code (opens /pay/:id);
 * - `/qr/:id` with a payment id: that payment's code (opens /checkout/:id), updating as it is paid;
 * - `/qr`: a signed-in merchant goes to their own code; anyone else can look one up.
 */
export default function QrPayPage({ id }: { id: string }) {
  const ownMerchant = id ? null : storedMerchantId();
  const goToOwn = Boolean(ownMerchant && isValidUuid(ownMerchant));
  useEffect(() => {
    if (goToOwn) navigate(`/qr/${ownMerchant}`, { replace: true });
  }, [goToOwn, ownMerchant]);
  const qrId = id.trim().toLowerCase();

  if (!qrId) {
    if (goToOwn) return null;
    return <Lookup />;
  }
  if (!isValidUuid(qrId)) {
    return (
      <CheckoutShell>
        <ErrorState error={new Error('This is not a valid EasyPay QR link.')} title="Invalid QR link" />
      </CheckoutShell>
    );
  }
  return <ResolvedQr key={qrId} id={qrId} />;
}

type Resolved = { kind: 'merchant'; merchant: PublicMerchant } | { kind: 'payment' } | { kind: 'error'; error: unknown };

/** An id is a merchant's, or else (merchant not found) a payment's. */
function ResolvedQr({ id }: { id: string }) {
  const [resolved, setResolved] = useState<Resolved | null>(null);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    let live = true;
    getPublicMerchant(id)
      .then((merchant) => live && setResolved({ kind: 'merchant', merchant }))
      .catch((error: unknown) => {
        if (!live) return;
        setResolved(error instanceof ApiError && error.status === 404 ? { kind: 'payment' } : { kind: 'error', error });
      });
    return () => {
      live = false;
    };
  }, [id, tick]);

  if (!resolved) {
    return (
      <CheckoutShell>
        <div role="status" className="flex items-center justify-center gap-2 p-10 text-sm text-muted-foreground">
          <Loader2 className="size-4 animate-spin" aria-hidden /> Loading QR code…
        </div>
      </CheckoutShell>
    );
  }
  if (resolved.kind === 'error') {
    return (
      <CheckoutShell>
        <ErrorState error={resolved.error} title="This QR code cannot be shown" onRetry={() => setTick((t) => t + 1)} />
      </CheckoutShell>
    );
  }
  return resolved.kind === 'merchant' ? <MerchantQr merchant={resolved.merchant} /> : <PaymentQr paymentId={id} />;
}

function MerchantQr({ merchant }: { merchant: PublicMerchant }) {
  const payUrl = `${window.location.origin}/pay/${merchant.merchantId}`;
  return (
    <CheckoutShell>
      <div className="flex flex-col items-center gap-4 p-6 text-center">
        <div className="space-y-1">
          <p className="text-sm text-muted-foreground">Scan to pay</p>
          <h1 className="text-xl font-semibold">{merchant.merchantName}</h1>
        </div>
        <QrCodeDisplay value={payUrl} size={QR_SIZE} downloadFileName={`easypay-${merchant.merchantId.slice(0, 8)}.png`} compact />
        <p className="text-sm text-muted-foreground">Point your phone camera at the code and enter the amount in {merchant.currency}.</p>
        <div className="flex w-full flex-col gap-2 print:hidden">
          <a href={`/pay/${merchant.merchantId}`} className={cn(buttonVariants(), 'h-11 w-full')}>
            <Smartphone aria-hidden /> Pay on this phone
          </a>
          <div className="flex justify-center gap-2">
            <CopyButton value={payUrl} label="Copy link" />
            <Button variant="ghost" size="sm" onClick={() => window.print()}>
              <Printer aria-hidden /> Print
            </Button>
          </div>
        </div>
      </div>
    </CheckoutShell>
  );
}

function PaymentQr({ paymentId }: { paymentId: string }) {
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
        <ErrorState error={error} title="No merchant or payment has this QR code" onRetry={reload} />
      </CheckoutShell>
    );
  }

  const checkoutUrl = `${window.location.origin}/checkout/${session.id}`;
  return (
    <CheckoutShell test={session.environment === 'TEST'}>
      <AmountSummary merchantName={session.merchantName} amount={session.amount} currency={session.currency} conversion={session.conversion} />
      {session.phase === 'succeeded' ? (
        <CheckoutResult icon={<CheckCircle2 />} tone="success" title="Paid">
          This payment is complete.
        </CheckoutResult>
      ) : session.phase === 'pay' || session.phase === 'waiting' ? (
        <div className="flex flex-col items-center gap-3 p-6 text-center" aria-live="polite">
          <QrCodeDisplay value={checkoutUrl} size={QR_SIZE} showDownload={false} compact />
          <p className="text-sm text-muted-foreground">
            {session.phase === 'pay' ? 'Scan with your phone camera to pay.' : 'Payment started: waiting for approval on the phone…'}
          </p>
        </div>
      ) : (
        <CheckoutResult icon={<XCircle />} tone="neutral" title="This payment can no longer be paid">
          Ask the merchant for a new QR code.
        </CheckoutResult>
      )}
    </CheckoutShell>
  );
}

function Lookup() {
  const [value, setValue] = useState('');
  const [problem, setProblem] = useState('');

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const raw = value.trim();
    if (isValidUuid(raw)) return navigate(`/qr/${raw.toLowerCase()}`);
    const parsed = parseQrCheckoutTarget(raw, window.location.hostname);
    if (parsed.kind === 'merchant_pay') return navigate(`/qr/${parsed.merchantId}`);
    if (parsed.kind === 'checkout') return navigate(parsed.session ? parsed.checkoutPath : `/qr/${parsed.paymentId}`);
    setProblem(parsed.kind === 'invalid' ? parsed.reason : 'Enter an EasyPay merchant ID or payment link.');
  };

  return (
    <CheckoutShell>
      <form onSubmit={submit} className="space-y-4 p-5" noValidate>
        <div className="space-y-1">
          <h1 className="text-lg font-semibold">Show a payment QR code</h1>
          <p className="text-sm text-muted-foreground">Enter a merchant ID or an EasyPay payment link.</p>
        </div>
        <div className="space-y-2">
          <Label htmlFor="qr-lookup">Merchant ID or link</Label>
          <Input
            id="qr-lookup"
            value={value}
            onChange={(e) => {
              setValue(e.target.value);
              setProblem('');
            }}
            aria-invalid={Boolean(problem)}
            aria-describedby="qr-lookup-error"
            className="h-11"
          />
          {problem && (
            <p id="qr-lookup-error" className="text-xs text-destructive">
              {problem}
            </p>
          )}
        </div>
        <Button type="submit" className="h-11 w-full" disabled={!value.trim()}>
          Show QR code
        </Button>
        <a href="/scan" className={cn(buttonVariants({ variant: 'ghost' }), 'w-full')}>
          <ScanLine aria-hidden /> Scan a QR code instead
        </a>
      </form>
    </CheckoutShell>
  );
}
