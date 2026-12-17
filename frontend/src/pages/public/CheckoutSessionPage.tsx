import { lazy, Suspense, useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { AlertTriangle, Info, Loader2, QrCode } from 'lucide-react';
import { AmountSummary, CheckoutResult, CheckoutShell } from '@/components/checkout/CheckoutShell';
import { MethodPicker } from '@/components/checkout/MethodPicker';
import { Ended, PaymentState } from '@/components/checkout/PaymentState';
import { PhoneField } from '@/components/checkout/PhoneField';
import { ErrorState } from '@/components/patterns/ErrorState';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { ApiError } from '@/lib/apiError';
import { CHECKOUT_POLL_MS, merchantRedirect } from '@/lib/checkout';
import {
  getSession,
  likelyMethod,
  missingDetails,
  nationalNumber,
  paySession,
  quoteSession,
  type Session,
  type SessionCountry,
  type SessionQuote,
} from '@/lib/checkoutSession';
import { formatMoney, shortRate } from '@/lib/format';
import { countryName, useText, type TextKey } from '@/payer/i18n';

const PayOnAnotherPhone = lazy(() => import('@/components/checkout/PayOnAnotherPhone'));

/** Why something was refused, in the page's language. The server's own text is English. */
const REFUSALS: Record<string, TextKey> = {
  amount_too_small: 'error.amount_too_small',
  limit_exceeded: 'error.limit_exceeded',
  corridor_unavailable: 'error.unavailable',
  price_unavailable: 'error.unavailable',
  fx_quote_unavailable: 'error.unavailable',
  method_not_available: 'error.unavailable',
  payer_option_unavailable: 'error.unavailable',
  quote_invalid: 'price.updated',
};
const refusal = (error: unknown): TextKey => (error instanceof ApiError && REFUSALS[error.code]) || 'error.generic';

/** A merchant's price, paid from the country and with the wallet the payer picks. */
export default function CheckoutSessionPage({ sessionId }: { sessionId: string }) {
  const { t } = useText();
  const [session, setSession] = useState<Session | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [tick, setTick] = useState(0);
  const reload = useCallback(() => setTick((n) => n + 1), []);

  useEffect(() => {
    let live = true;
    let timer = 0;
    getSession(sessionId)
      .then((s) => {
        if (!live) return;
        setSession(s);
        setError(null);
        if (s.payment?.phase === 'waiting' || s.payment?.phase === 'review') timer = window.setTimeout(reload, CHECKOUT_POLL_MS);
      })
      .catch((e: unknown) => {
        if (!live) return;
        setError(e); // shown only when there is nothing yet
        timer = window.setTimeout(reload, CHECKOUT_POLL_MS * 3);
      });
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [sessionId, tick, reload]);

  if (!session) {
    return (
      <CheckoutShell>
        {error ? (
          <ErrorState error={new Error(t('error.generic'))} title={t('link.broken')} onRetry={reload} />
        ) : (
          <div role="status" className="flex items-center justify-center gap-2 p-10 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" aria-hidden /> {t('loading')}
          </div>
        )}
      </CheckoutShell>
    );
  }

  const { payment } = session;
  const test = session.environment === 'TEST';
  if (payment && payment.phase !== 'failed' && payment.phase !== 'cancelled' && payment.phase !== 'expired') {
    return (
      <CheckoutShell test={test}>
        <AmountSummary merchantName={session.merchantName} amount={payment.amount} currency={payment.currency} paid={payment.phase === 'succeeded'}>
          <PriceLine session={session} currency={payment.currency} rate={payment.fxRate} />
        </AmountSummary>
        <PaymentState payment={{ ...payment, merchantName: session.merchantName, returnUrl: session.returnUrl, cancelUrl: session.cancelUrl, method: payment.methodName }} />
      </CheckoutShell>
    );
  }
  if (session.ended) {
    return (
      <CheckoutShell test={test}>
        <AmountSummary merchantName={session.merchantName} amount={session.amount} currency={session.currency} />
        <Ended phase="expired" payment={{ id: session.id, status: 'EXPIRED', merchantName: session.merchantName, cancelUrl: session.cancelUrl }} />
      </CheckoutShell>
    );
  }
  if (!session.countries.length) {
    return (
      <CheckoutShell test={test}>
        <AmountSummary merchantName={session.merchantName} amount={session.amount} currency={session.currency} />
        <CheckoutResult icon={<AlertTriangle />} tone="neutral" title={t('none.title')}>
          {t('none.body', { merchant: session.merchantName })}
        </CheckoutResult>
      </CheckoutShell>
    );
  }
  return (
    <CheckoutShell test={test}>
      <PayForm session={session} onStarted={reload} />
    </CheckoutShell>
  );
}

/** For a payer with another currency: the merchant's own price, and the rate. */
function PriceLine({ session, currency, rate }: { session: Session; currency: string; rate?: string }) {
  const { t } = useText();
  if (!rate) return null;
  return (
    <p className="text-sm text-muted-foreground">
      {t('price.merchant', { amount: formatMoney(session.amount, session.currency) })}
      <span className="block text-xs">{t('rate', { from: currency, rate: shortRate(rate), to: session.currency })}</span>
    </p>
  );
}

/** Where the browser is, when the merchant takes payments from there; else the merchant's own country. */
function firstCountry({ countries, currency }: Session): SessionCountry {
  const regions = navigator.languages.map((l) => l.split('-')[1]?.toUpperCase());
  return countries.find((c) => regions.includes(c.country)) ?? countries.find((c) => c.currency === currency) ?? countries[0];
}

interface Priced {
  choice: string;
  quote?: SessionQuote;
  error?: unknown;
  /** When the price ends, on this device's clock. */
  until: number;
}

/** The price of one choice, made again when it ends. */
function usePrice(session: Session, country: SessionCountry, method: string) {
  const choice = `${country.key}/${method}`;
  const [priced, setPriced] = useState<Priced | null>(null);
  const [round, setRound] = useState(0);
  const [left, setLeft] = useState(0);

  useEffect(() => {
    let live = true;
    quoteSession(session.id, country, method)
      .then((quote) => live && setPriced({ choice, quote, until: Date.now() + quote.expiresIn * 1000 }))
      .catch((error: unknown) => live && setPriced({ choice, error, until: 0 }));
    return () => {
      live = false;
    };
    // `choice` stands for the country and the method.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session.id, choice, round]);

  const current = priced?.choice === choice ? priced : null;
  const until = current?.quote ? current.until : 0;
  useEffect(() => {
    if (!until) return;
    const count = () => {
      const seconds = Math.max(0, Math.round((until - Date.now()) / 1000));
      setLeft(seconds);
      // A page in the background asks again when the payer is back.
      if (!seconds && document.visibilityState === 'visible') setRound((n) => n + 1);
    };
    count();
    const timer = window.setInterval(count, 1000);
    return () => window.clearInterval(timer);
  }, [until]);

  return { quote: current?.quote, error: current?.error, left, refresh: () => setRound((n) => n + 1) };
}

const clock = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;

function PayForm({ session, onStarted }: { session: Session; onStarted: () => void }) {
  const { t, language } = useText();
  const [countryKey, setCountryKey] = useState(() => firstCountry(session).key);
  const country = session.countries.find((c) => c.key === countryKey) ?? session.countries[0];
  const [picked, setPicked] = useState(''); // by hand; a number never changes it then
  const [phone, setPhone] = useState('');
  const [checkPhone, setCheckPhone] = useState(false);
  const [payer, setPayer] = useState({ name: '', birthDate: '' });
  const [asked, setAsked] = useState<string[]>([]); // details a refusal asked for
  const [submitting, setSubmitting] = useState(false);
  const [failure, setFailure] = useState<TextKey | null>(null);
  const [showQr, setShowQr] = useState(false);
  const heldAmount = useRef<number | null>(null);
  // An attempt that fails at once comes back as a new last payment: the form is usable again.
  const [lastPayment, setLastPayment] = useState(session.payment?.id);
  if (lastPayment !== session.payment?.id) {
    setLastPayment(session.payment?.id);
    setSubmitting(false);
  }

  const national = nationalNumber(phone, country.phone);
  const method = country.methods.find((m) => m.code === (picked || (national && likelyMethod(national, country.methods)))) ?? country.methods[0];
  const { quote, error, left, refresh } = usePrice(session, country, method.code);

  const details = [...asked, ...(quote?.payerDetails ?? [])];
  const needName = details.includes('payer.name');
  const needBirth = details.includes('payer.birthDate');
  const detailsReady = (!needName || payer.name.trim().split(/\s+/).length >= 2) && (!needBirth || payer.birthDate !== '');
  const countries = session.countries
    .map((c) => ({ ...c, label: countryName(c.country, c.name, language) }))
    .sort((a, b) => a.label.localeCompare(b.label, language));
  const cancelUrl = merchantRedirect(session.cancelUrl, session.id, 'CANCELLED');

  // A new price for the same choice must not go unseen.
  const amount = quote?.amount ?? null;
  const choice = `${country.key}/${method.code}`;
  useEffect(() => {
    heldAmount.current = null;
  }, [choice]);
  useEffect(() => {
    if (amount === null) return;
    if (heldAmount.current !== null && heldAmount.current !== amount) setFailure('price.updated');
    heldAmount.current = amount;
  }, [amount]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setCheckPhone(true);
    if (!national || !quote || !detailsReady || submitting) return;
    setSubmitting(true);
    setFailure(null);
    try {
      const payment = await paySession(session.id, quote.id, `+${country.phone.callingCode}${national}`, details.length ? { name: payer.name.trim(), birthDate: payer.birthDate } : undefined);
      if (payment.continueUrl) window.location.assign(payment.continueUrl);
      else onStarted();
    } catch (err) {
      const missing = missingDetails(err);
      if (missing) setAsked(missing); // the fields say why
      else setFailure(refusal(err));
      if (err instanceof ApiError && (err.status === 410 || err.status === 409)) onStarted();
      else refresh(); // the old price may be used up
      setSubmitting(false);
    }
  };

  const foreign = country.currency !== session.currency;
  return (
    <>
      <AmountSummary merchantName={session.merchantName} amount={foreign && quote ? quote.amount : session.amount} currency={foreign && quote ? quote.currency : session.currency}>
        {foreign && quote && (
          <>
            <PriceLine session={session} currency={quote.currency} rate={quote.rate} />
            {quote.officialRates.map((r) => (
              <p key={r.source + r.currency} className="text-xs text-muted-foreground">
                {t('rate.official', { source: r.source.toUpperCase(), from: quote.currency, rate: shortRate(r.rate), to: session.currency })}
              </p>
            ))}
            <p className="text-xs text-muted-foreground tabular-nums">
              {t('price.held', { time: clock(left) })}
            </p>
          </>
        )}
        {foreign && !quote && !error && (
          <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" aria-hidden /> {t('price.loading')}
          </p>
        )}
      </AmountSummary>

      <form onSubmit={submit} className="space-y-5 p-5" noValidate>
        {session.payment && (
          <p role="status" className="flex gap-2 rounded-lg bg-muted p-3 text-sm">
            <Info className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden />
            {t('failed.before')}
          </p>
        )}

        {countries.length > 1 && (
          <div className="space-y-2">
            <Label htmlFor="checkout-country">{t('country')}</Label>
            {/* The device's own list: easy to search and to scroll on a phone. */}
            <select
              id="checkout-country"
              value={country.key}
              onChange={(e) => {
                setCountryKey(e.target.value);
                setPicked('');
                setPhone('');
                setCheckPhone(false);
                setAsked([]);
                setFailure(null);
              }}
              className="h-11 w-full rounded-lg border border-input bg-transparent px-3 text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 [&>option]:bg-popover [&>option]:text-popover-foreground"
            >
              {countries.map((c) => (
                <option key={c.key} value={c.key}>
                  {c.label} ({c.currency})
                </option>
              ))}
            </select>
          </div>
        )}

        <MethodPicker
          methods={country.methods}
          value={method.code}
          onChange={(code) => {
            setPicked(code);
            setFailure(null);
          }}
        />

        <PhoneField
          id="checkout-phone"
          label={t('phone', { method: method.name })}
          prefix={`+${country.phone.callingCode}`}
          value={phone}
          example={country.phone.trunk + country.phone.example}
          onChange={setPhone}
          onBlur={() => setCheckPhone(phone !== '')}
          problem={checkPhone && !national ? t('phone.invalid', { country: countryName(country.country, country.name, language) }) : undefined}
          hint={t('phone.hint', { method: method.name })}
        />

        {(needName || needBirth) && (
          <fieldset className="space-y-4 rounded-lg border p-4">
            <legend className="sr-only">{t('details.why')}</legend>
            <p className="flex gap-2 text-sm text-muted-foreground">
              <Info className="mt-0.5 size-4 shrink-0" aria-hidden />
              {t('details.why')}
            </p>
            {needName && (
              <div className="space-y-2">
                <Label htmlFor="checkout-name">{t('details.name')}</Label>
                <Input id="checkout-name" autoComplete="name" maxLength={200} value={payer.name} onChange={(e) => setPayer((p) => ({ ...p, name: e.target.value }))} className="h-11 text-base" />
              </div>
            )}
            {needBirth && (
              <div className="space-y-2">
                <Label htmlFor="checkout-birth">{t('details.birth')}</Label>
                <Input id="checkout-birth" type="date" autoComplete="bday" value={payer.birthDate} onChange={(e) => setPayer((p) => ({ ...p, birthDate: e.target.value }))} className="h-11 text-base" />
              </div>
            )}
          </fieldset>
        )}

        {failure === 'price.updated' ? (
          <p role="status" className="flex gap-2 rounded-lg bg-muted p-3 text-sm">
            <Info className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden />
            {t(failure)}
          </p>
        ) : (
          (failure !== null || Boolean(error)) && (
            <p role="alert" className="flex gap-2 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
              <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
              {t(failure ?? refusal(error))}
            </p>
          )
        )}

        <Button type="submit" className="h-11 w-full text-base" disabled={!phone || !quote || !detailsReady || submitting}>
          {submitting && <Loader2 className="animate-spin" aria-hidden />}
          {submitting ? t('pay.sending') : t('pay.button', { amount: quote ? formatMoney(quote.amount, quote.currency) : '' }).trim()}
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
      </form>

      {showQr && (
        <Suspense fallback={null}>
          <PayOnAnotherPhone path={`/checkout/s/${session.id}`} title={`${session.merchantName} · ${formatMoney(session.amount, session.currency)}`} onClose={() => setShowQr(false)} />
        </Suspense>
      )}
    </>
  );
}
