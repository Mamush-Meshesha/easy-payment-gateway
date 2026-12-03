import React, { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  ShieldCheck,
  CreditCard,
  Smartphone,
  ArrowRight,
  Loader2,
  AlertTriangle,
  Lock,
  QrCode,
} from 'lucide-react';
import { apiFetch } from '@/lib/api';
import { isValidUuid } from '@/lib/qrCheckout';

interface MerchantPayProfile {
  merchantId: string;
  merchantName: string;
  status: string;
  allowedPaymentMethods: string[];
  defaultCurrency: string;
}

interface FetchState {
  forId: string;
  profile: MerchantPayProfile | null;
  error: string;
}

const PRESET_AMOUNTS = [50, 100, 250, 500, 1000];

/**
 * Clean, mobile-first customer payment entry page opened by scanning a tenant's permanent QR code (`/pay/:merchantId`).
 * Any number of customers can scan the same merchant QR; each submission creates an isolated payment session
 * and redirects directly to `/checkout/:paymentId`.
 */
const MerchantPayPage: React.FC = () => {
  const { merchantId } = useParams<{ merchantId?: string }>();
  const navigate = useNavigate();

  const [fetchState, setFetchState] = useState<FetchState | null>(null);
  const [amountMajor, setAmountMajor] = useState<string>('');
  const [currency, setCurrency] = useState<'ETB' | 'USD'>('ETB');
  const [selectedMethod, setSelectedMethod] = useState<string>('');
  const [customerNote, setCustomerNote] = useState<string>('');
  const [isSubmitting, setIsSubmitting] = useState<boolean>(false);
  const [submitError, setSubmitError] = useState<string>('');

  const normalizedId = merchantId?.trim().toLowerCase() ?? '';
  const validId = normalizedId && isValidUuid(normalizedId) ? normalizedId : null;
  const idError = !validId ? 'Invalid merchant QR link.' : '';

  useEffect(() => {
    if (!validId) return;
    let cancelled = false;

    apiFetch(`/api/v1/checkout/merchants/${validId}`, { requireAuth: false })
      .then((raw) => {
        if (cancelled) return;
        if (!raw || typeof raw !== 'object' || typeof raw.merchantName !== 'string') {
          throw new Error('Merchant verification returned an invalid response.');
        }
        const methods = Array.isArray(raw.allowedPaymentMethods)
          ? raw.allowedPaymentMethods.filter((m: unknown): m is string => typeof m === 'string')
          : ['TELEBIRR', 'CARD'];

        setFetchState({
          forId: validId,
          profile: {
            merchantId: raw.merchantId || validId,
            merchantName: raw.merchantName.trim(),
            status: raw.status || 'ACTIVE',
            allowedPaymentMethods: methods.length > 0 ? methods : ['TELEBIRR', 'CARD'],
            defaultCurrency: raw.defaultCurrency || 'ETB',
          },
          error: '',
        });
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        const msg =
          err instanceof Error ? err.message : 'Unable to verify merchant QR.';
        setFetchState({ forId: validId, profile: null, error: msg });
      });

    return () => {
      cancelled = true;
    };
  }, [validId]);

  const currentFetch = validId && fetchState?.forId === validId ? fetchState : null;
  const profile = currentFetch?.profile ?? null;
  const isLoading = Boolean(validId && !currentFetch);
  const loadError = idError || currentFetch?.error || '';

  const effectiveMethod =
    selectedMethod || profile?.allowedPaymentMethods[0] || 'TELEBIRR';

  const parsedMajor = Number(amountMajor);
  const isValidAmount = Number.isFinite(parsedMajor) && parsedMajor > 0;

  const handlePaySubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitError('');

    if (!profile) return;
    if (!isValidAmount) {
      setSubmitError('Enter an amount greater than 0.');
      return;
    }

    const amountMinor = Math.round(parsedMajor * 100);
    if (!Number.isInteger(amountMinor) || amountMinor <= 0) {
      setSubmitError('Amount must be a valid positive value.');
      return;
    }

    setIsSubmitting(true);
    try {
      const data = await apiFetch(
        `/api/v1/checkout/merchants/${profile.merchantId}/payments`,
        {
          method: 'POST',
          requireAuth: false,
          headers: {
            'Idempotency-Key': crypto.randomUUID(),
          },
          body: JSON.stringify({
            amount: amountMinor,
            currency,
            paymentMethod: effectiveMethod,
            customerNote: customerNote.trim() || undefined,
          }),
        }
      );

      if (!data || typeof data.id !== 'string' || !data.id.trim()) {
        throw new Error('Checkout session creation did not return a payment ID.');
      }

      navigate(`/checkout/${data.id.trim()}`);
    } catch (err: unknown) {
      const msg =
        err instanceof Error ? err.message : 'Could not start checkout session.';
      setSubmitError(msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <div className="min-h-[100dvh] w-full bg-slate-950 flex flex-col items-center justify-center px-4 py-6 sm:p-6">
      <div className="w-full max-w-sm rounded-3xl bg-white shadow-2xl overflow-hidden">
        {isLoading ? (
          <div className="flex flex-col items-center justify-center py-24 px-6 gap-3 text-slate-500">
            <Loader2 size={32} className="animate-spin text-emerald-600" />
            <p className="text-sm font-medium">Verifying merchant...</p>
          </div>
        ) : loadError || !profile ? (
          <div className="p-7 text-center space-y-4">
            <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-rose-100 text-rose-600">
              <AlertTriangle size={24} />
            </div>
            <h1 className="text-lg font-bold text-slate-900">Merchant Unavailable</h1>
            <p className="text-xs sm:text-sm text-slate-600">
              {loadError || 'This merchant QR code is not active.'}
            </p>
            <Link
              to="/scan"
              className="w-full min-h-[46px] inline-flex items-center justify-center gap-2 rounded-xl bg-slate-900 px-4 py-3 text-sm font-bold text-white hover:bg-slate-800"
            >
              <QrCode size={16} />
              Scan Another QR
            </Link>
          </div>
        ) : (
          <div>
            {/* Compact Verified Merchant Header */}
            <div className="bg-emerald-600 px-6 py-5 text-white text-center">
              <div className="inline-flex items-center gap-1.5 rounded-full bg-white/15 px-3 py-1 text-[11px] font-bold uppercase tracking-wider mb-1.5">
                <ShieldCheck size={13} />
                Pay Merchant
              </div>
              <h1 className="text-xl sm:text-2xl font-extrabold tracking-tight break-words">
                {profile.merchantName}
              </h1>
            </div>

            {/* Mobile-First Amount Entry Form */}
            <form onSubmit={handlePaySubmit} className="p-5 sm:p-6 space-y-5">
              <div>
                <div className="flex items-center justify-between mb-1.5">
                  <label
                    htmlFor="pay-amount-input"
                    className="text-xs font-bold uppercase tracking-wider text-slate-500"
                  >
                    Enter Amount
                  </label>
                  <select
                    aria-label="Currency"
                    value={currency}
                    onChange={(e) => setCurrency(e.target.value as 'ETB' | 'USD')}
                    disabled={isSubmitting}
                    className="rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-bold text-slate-700 focus:border-emerald-500 focus:outline-none"
                  >
                    <option value="ETB">ETB</option>
                    <option value="USD">USD</option>
                  </select>
                </div>

                <div className="relative flex items-center">
                  <span className="pointer-events-none absolute left-4 text-sm font-extrabold text-slate-400">
                    {currency}
                  </span>
                  <input
                    id="pay-amount-input"
                    type="number"
                    inputMode="decimal"
                    step="0.01"
                    min="0.01"
                    placeholder="0.00"
                    value={amountMajor}
                    onChange={(e) => setAmountMajor(e.target.value)}
                    disabled={isSubmitting}
                    required
                    autoFocus
                    className="w-full rounded-2xl border-2 border-slate-200 bg-slate-50 pl-14 pr-4 py-4 text-3xl font-extrabold tracking-tight text-slate-900 focus:border-emerald-500 focus:bg-white focus:outline-none"
                  />
                </div>

                {/* Quick Tap Chips for One-Handed Mobile Entry */}
                <div className="mt-2.5 grid grid-cols-5 gap-1.5">
                  {PRESET_AMOUNTS.map((preset) => (
                    <button
                      key={preset}
                      type="button"
                      disabled={isSubmitting}
                      onClick={() => setAmountMajor(String(preset))}
                      className={`min-h-[36px] rounded-xl border text-xs font-bold transition ${
                        amountMajor === String(preset)
                          ? 'border-emerald-600 bg-emerald-50 text-emerald-700'
                          : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
                      }`}
                    >
                      {preset}
                    </button>
                  ))}
                </div>
              </div>

              {/* Payment Method Picker */}
              <div>
                <div className="text-xs font-bold uppercase tracking-wider text-slate-500 mb-2">
                  Payment Method
                </div>
                <div className="grid grid-cols-2 gap-2">
                  {profile.allowedPaymentMethods.map((method) => {
                    const upper = method.toUpperCase();
                    const active = effectiveMethod.toUpperCase() === upper;
                    const isCard = upper === 'CARD';
                    return (
                      <button
                        key={upper}
                        type="button"
                        disabled={isSubmitting}
                        onClick={() => setSelectedMethod(upper)}
                        className={`min-h-[46px] inline-flex items-center justify-center gap-2 rounded-xl border px-3 py-2.5 text-xs font-bold transition ${
                          active
                            ? 'border-emerald-600 bg-emerald-50 text-emerald-700 ring-1 ring-emerald-600'
                            : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
                        }`}
                      >
                        {isCard ? <CreditCard size={15} /> : <Smartphone size={15} />}
                        {isCard ? 'Card' : upper === 'TELEBIRR' ? 'Telebirr' : upper}
                      </button>
                    );
                  })}
                </div>
              </div>

              {/* Optional Reference / Note */}
              <div>
                <label
                  htmlFor="pay-note-input"
                  className="block text-xs font-bold uppercase tracking-wider text-slate-500 mb-1.5"
                >
                  Note / Reference (Optional)
                </label>
                <input
                  id="pay-note-input"
                  type="text"
                  maxLength={48}
                  placeholder="e.g. Table 4, Coffee, Order #12"
                  value={customerNote}
                  onChange={(e) => setCustomerNote(e.target.value)}
                  disabled={isSubmitting}
                  className="w-full rounded-xl border border-slate-200 px-3.5 py-2.5 text-sm text-slate-900 focus:border-emerald-500 focus:outline-none"
                />
              </div>

              {submitError && (
                <div className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
                  <AlertTriangle size={15} className="shrink-0 mt-0.5 text-rose-600" />
                  <span>{submitError}</span>
                </div>
              )}

              <button
                type="submit"
                disabled={isSubmitting || !isValidAmount}
                className="w-full min-h-[52px] inline-flex items-center justify-center gap-2 rounded-2xl bg-emerald-600 px-5 py-3.5 text-base font-extrabold text-white shadow-lg shadow-emerald-600/25 hover:bg-emerald-700 disabled:opacity-50 active:scale-[0.99] transition"
              >
                {isSubmitting ? (
                  <>
                    <Loader2 size={18} className="animate-spin" />
                    Preparing Checkout...
                  </>
                ) : (
                  <>
                    <span>
                      {isValidAmount
                        ? `Continue • ${parsedMajor.toFixed(2)} ${currency}`
                        : 'Continue to Pay'}
                    </span>
                    <ArrowRight size={18} />
                  </>
                )}
              </button>

              <div className="flex items-center justify-center gap-1.5 text-[11px] text-slate-400">
                <Lock size={12} />
                <span>Secured by EasyPay</span>
              </div>
            </form>
          </div>
        )}
      </div>
    </div>
  );
};

export default MerchantPayPage;

