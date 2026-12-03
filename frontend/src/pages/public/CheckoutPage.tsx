import React, { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import toast from 'react-hot-toast';
import {
  CreditCard,
  Smartphone,
  CheckCircle2,
  Lock,
  ChevronLeft,
  QrCode,
  ExternalLink,
  ShieldCheck,
  X,
  AlertCircle,
  Loader2,
  Check,
  Info,
} from 'lucide-react';
import { apiFetch } from '../../lib/api';
import {
  resolveCheckoutMethods,
  type PaymentMethodDescriptor,
} from '../../lib/paymentMethods';
import { QrCodeDisplay } from '../../components/common/QrCodeDisplay';

interface CheckoutPaymentData {
  amount: number;
  currency: string;
  merchantName: string;
  status: string;
  methods: PaymentMethodDescriptor[];
  returnUrl?: string;
  cancelUrl?: string;
}

function formatCardNumberInput(raw: string): string {
  const digits = raw.replace(/\D/g, '').slice(0, 16);
  return digits.replace(/(\d{4})(?=\d)/g, '$1 ');
}

function formatExpiryInput(raw: string): string {
  const digits = raw.replace(/\D/g, '').slice(0, 4);
  if (digits.length <= 2) return digits;
  return `${digits.slice(0, 2)} / ${digits.slice(2)}`;
}

function formatEthiopianPhoneInput(raw: string): string {
  const digits = raw.replace(/\D/g, '').replace(/^251/, '').replace(/^0/, '').slice(0, 9);
  if (digits.length <= 3) return digits;
  if (digits.length <= 6) return `${digits.slice(0, 3)} ${digits.slice(3)}`;
  return `${digits.slice(0, 3)} ${digits.slice(3, 6)} ${digits.slice(6)}`;
}

function detectCardBrand(cardNum: string): 'VISA' | 'MC' | null {
  const digits = cardNum.replace(/\D/g, '');
  if (digits.startsWith('4')) return 'VISA';
  if (/^(5[1-5]|2[2-7])/.test(digits)) return 'MC';
  return null;
}

function splitMajorMinor(amountMinor: number): { whole: string; decimals: string } {
  const formatted = (amountMinor / 100).toFixed(2);
  const [wholeRaw, decimals] = formatted.split('.');
  const whole = Number(wholeRaw).toLocaleString('en-US');
  return { whole, decimals };
}

function getMerchantInitials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return 'EP';
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0]}${parts[1][0]}`.toUpperCase();
}

const CheckoutPage: React.FC = () => {
  const { paymentId } = useParams<{ paymentId?: string }>();

  const [isLoading, setIsLoading] = useState(Boolean(paymentId));
  const [paymentData, setPaymentData] = useState<CheckoutPaymentData | null>(null);
  const [loadError, setLoadError] = useState('');
  const [selectedMethodCode, setSelectedMethodCode] = useState('');
  const [phoneNumber, setPhoneNumber] = useState('');
  const [cardNumber, setCardNumber] = useState('');
  const [cardExpiry, setCardExpiry] = useState('');
  const [cardCvc, setCardCvc] = useState('');
  const [cardHolderName, setCardHolderName] = useState('');
  const [isProcessing, setIsProcessing] = useState(false);
  const [isSuccess, setIsSuccess] = useState(false);
  const [showQrModal, setShowQrModal] = useState(false);
  const [countdown, setCountdown] = useState<number | null>(null);

  useEffect(() => {
    if (!paymentId) return;

    let cancelled = false;

    const fetchPaymentInfo = async () => {
      try {
        const data = await apiFetch(`/api/v1/checkout/payments/${paymentId}`, {
          requireAuth: false,
        });
        if (cancelled) return;

        const amount = typeof data.amount === 'number' ? data.amount : Number(data.amount);
        const currency =
          typeof data.currency === 'string' && data.currency.trim()
            ? data.currency.trim()
            : '';
        const merchantName =
          typeof data.merchantName === 'string' && data.merchantName.trim()
            ? data.merchantName.trim()
            : '';

        if (!Number.isFinite(amount) || amount <= 0 || !currency || !merchantName) {
          throw new Error('Checkout session returned incomplete payment details.');
        }

        const { methods, initialMethodCode } = resolveCheckoutMethods(
          Array.isArray(data.allowedPaymentMethods) ? data.allowedPaymentMethods : [],
          typeof data.paymentMethod === 'string' ? data.paymentMethod : undefined
        );

        setPaymentData({
          amount,
          currency,
          merchantName,
          status: typeof data.status === 'string' ? data.status : 'UNKNOWN',
          methods,
          returnUrl:
            typeof data.returnUrl === 'string' && data.returnUrl ? data.returnUrl : undefined,
          cancelUrl:
            typeof data.cancelUrl === 'string' && data.cancelUrl ? data.cancelUrl : undefined,
        });
        setLoadError('');
        setSelectedMethodCode(initialMethodCode);

        if (data.status === 'SUCCEEDED') {
          setIsSuccess(true);
        }
      } catch (err: unknown) {
        if (cancelled) return;
        console.error('Failed to load payment checkout:', err);
        const msg =
          err instanceof Error
            ? err.message
            : 'Unable to load payment details. Please check the checkout link.';
        setLoadError(msg);
        setPaymentData(null);
      } finally {
        if (!cancelled) {
          setIsLoading(false);
        }
      }
    };

    void fetchPaymentInfo();
    return () => {
      cancelled = true;
    };
  }, [paymentId]);

  const returnUrl = paymentData?.returnUrl;

  const handleReturnToMerchant = useCallback(() => {
    if (returnUrl) {
      try {
        const redirectUrl = new URL(returnUrl, window.location.origin);
        redirectUrl.searchParams.set('payment_id', paymentId || '');
        redirectUrl.searchParams.set('status', 'SUCCEEDED');
        window.location.href = redirectUrl.toString();
        return;
      } catch {
        const separator = returnUrl.includes('?') ? '&' : '?';
        window.location.href = `${returnUrl}${separator}payment_id=${paymentId || ''}&status=SUCCEEDED`;
        return;
      }
    }
    window.history.back();
  }, [returnUrl, paymentId]);

  useEffect(() => {
    if (!isSuccess || !returnUrl) return;

    const timer = window.setInterval(() => {
      setCountdown((prev) => {
        const next = prev === null ? 2 : prev - 1;
        if (next <= 0) {
          window.clearInterval(timer);
          handleReturnToMerchant();
          return 0;
        }
        return next;
      });
    }, 1000);

    return () => window.clearInterval(timer);
  }, [handleReturnToMerchant, isSuccess, returnUrl]);

  const handleCancelPayment = () => {
    if (paymentData?.cancelUrl) {
      try {
        const redirectUrl = new URL(paymentData.cancelUrl, window.location.origin);
        redirectUrl.searchParams.set('payment_id', paymentId || '');
        redirectUrl.searchParams.set('status', 'CANCELLED');
        window.location.href = redirectUrl.toString();
        return;
      } catch {
        const separator = paymentData.cancelUrl.includes('?') ? '&' : '?';
        window.location.href = `${paymentData.cancelUrl}${separator}payment_id=${paymentId || ''}&status=CANCELLED`;
        return;
      }
    }
    window.history.back();
  };

  const activeMethod: PaymentMethodDescriptor | undefined =
    paymentData?.methods.find((m) => m.code === selectedMethodCode) ??
    paymentData?.methods[0];

  const handlePayment = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!activeMethod || !paymentId) {
      toast.error('No payment method available for this checkout session.');
      return;
    }

    if (activeMethod.inputKind === 'phone') {
      const cleanedDigits = phoneNumber.replace(/\D/g, '');
      if (cleanedDigits.length < 9) {
        toast.error('Enter a valid 9-digit Ethiopian mobile number.');
        return;
      }
    }

    setIsProcessing(true);
    try {
      const normalizedPhone =
        activeMethod.inputKind === 'phone'
          ? `${activeMethod.phonePrefix || '+251'}${phoneNumber.replace(/\s+/g, '').replace(/^\+?251|^0/, '')}`
          : undefined;

      const result = await apiFetch(`/api/v1/checkout/payments/${paymentId}/process`, {
        method: 'POST',
        requireAuth: false,
        body: JSON.stringify({
          paymentMethod: activeMethod.apiValue,
          phoneNumber: normalizedPhone,
        }),
      });

      if (result.status === 'SUCCEEDED') {
        setIsSuccess(true);
      } else if (result.status === 'REQUIRES_ACTION' && result.checkout_url) {
        toast.loading(`Redirecting to ${activeMethod.label} checkout...`);
        window.location.href = result.checkout_url;
      } else if (result.status === 'PENDING') {
        toast.success(
          result.message ||
            `Payment prompt sent via ${activeMethod.label}. Please confirm on your phone.`
        );
      } else {
        toast.error(`Payment status: ${result.message || result.status}`);
      }
    } catch (err: unknown) {
      console.error(err);
      toast.error(
        err instanceof Error
          ? err.message
          : 'An error occurred while processing your payment. Please try again.'
      );
    } finally {
      setIsProcessing(false);
    }
  };

  // Loading Skeleton
  if (isLoading) {
    return (
      <div className="min-h-[100dvh] bg-slate-50 flex flex-col items-center justify-center px-6">
        <div className="flex flex-col items-center gap-3">
          <div className="h-11 w-11 rounded-2xl bg-emerald-600/10 flex items-center justify-center text-emerald-600">
            <Loader2 size={24} className="animate-spin" />
          </div>
          <p className="text-sm font-medium text-slate-500">Loading secure checkout...</p>
        </div>
      </div>
    );
  }

  // Error Screen
  if (!paymentData) {
    return (
      <div className="min-h-[100dvh] bg-slate-50 flex items-center justify-center px-4 py-8">
        <div className="w-full max-w-sm rounded-3xl bg-white border border-slate-200/80 p-7 text-center shadow-sm space-y-4">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-rose-50 text-rose-600">
            <AlertCircle size={24} />
          </div>
          <div className="space-y-1.5">
            <h1 className="text-lg font-bold text-slate-900">Checkout Unavailable</h1>
            <p className="text-sm text-slate-500 leading-relaxed">
              {loadError || 'Unable to load this payment session or it has expired.'}
            </p>
          </div>
          <button
            type="button"
            onClick={() => window.history.back()}
            className="w-full min-h-[48px] rounded-xl bg-slate-900 px-4 py-3 text-sm font-semibold text-white hover:bg-slate-800 transition"
          >
            Go Back
          </button>
        </div>
      </div>
    );
  }

  const { whole, decimals } = splitMajorMinor(paymentData.amount);
  const shortRef = paymentId ? paymentId.split('-')[0].toUpperCase() : '—';
  const cardBrand = detectCardBrand(cardNumber);

  // Payment Completed Receipt
  if (isSuccess) {
    const remainingSeconds = countdown ?? (paymentData.returnUrl ? 3 : null);
    return (
      <div className="min-h-[100dvh] bg-slate-50 flex items-center justify-center px-4 py-8">
        <div className="w-full max-w-md rounded-3xl bg-white border border-slate-200/80 shadow-xl shadow-slate-200/60 overflow-hidden">
          <div className="bg-emerald-600 px-6 py-8 text-center text-white">
            <div className="mx-auto mb-3 flex h-14 w-14 items-center justify-center rounded-full bg-white/15 ring-8 ring-white/10">
              <CheckCircle2 size={32} className="text-white" />
            </div>
            <h1 className="text-xl font-bold tracking-tight">Payment Successful</h1>
            <p className="mt-1 text-sm text-emerald-100">
              Paid to {paymentData.merchantName}
            </p>
          </div>

          <div className="p-6 space-y-5">
            <div className="text-center pb-4 border-b border-dashed border-slate-200">
              <div className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                Total Paid
              </div>
              <div className="mt-1 text-3xl font-extrabold tracking-tight text-slate-900 tabular-nums">
                <span className="text-lg font-bold text-slate-400 mr-1.5">
                  {paymentData.currency}
                </span>
                {whole}
                <span className="text-xl font-semibold text-slate-400">.{decimals}</span>
              </div>
            </div>

            <div className="space-y-3 text-sm">
              <div className="flex items-center justify-between">
                <span className="text-slate-500">Merchant</span>
                <span className="font-semibold text-slate-900">{paymentData.merchantName}</span>
              </div>
              {activeMethod && (
                <div className="flex items-center justify-between">
                  <span className="text-slate-500">Payment Method</span>
                  <span className="font-semibold text-slate-900">{activeMethod.label}</span>
                </div>
              )}
              <div className="flex items-center justify-between">
                <span className="text-slate-500">Reference</span>
                <span className="font-mono text-xs font-semibold text-slate-700 bg-slate-100 px-2 py-0.5 rounded-md">
                  {shortRef}
                </span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-slate-500">Status</span>
                <span className="inline-flex items-center gap-1 text-xs font-bold text-emerald-700 bg-emerald-50 px-2.5 py-0.5 rounded-full">
                  <Check size={12} /> Confirmed
                </span>
              </div>
            </div>

            {remainingSeconds !== null && remainingSeconds > 0 && (
              <p className="text-center text-xs text-slate-500">
                Returning to {paymentData.merchantName} in {remainingSeconds}s...
              </p>
            )}

            <button
              type="button"
              onClick={handleReturnToMerchant}
              className="w-full min-h-[50px] rounded-xl bg-slate-900 px-4 py-3 text-sm font-bold text-white hover:bg-slate-800 active:scale-[0.99] transition"
            >
              Return to {paymentData.merchantName}
            </button>
          </div>
        </div>
      </div>
    );
  }

  // Main Checkout Experience (Mobile-first single column -> Desktop structured split)
  return (
    <div className="min-h-[100dvh] bg-slate-50 text-slate-900 font-sans flex flex-col lg:grid lg:grid-cols-12">
      {/* LEFT / TOP: Structured Order Summary */}
      <section className="lg:col-span-5 bg-white lg:bg-slate-50 border-b border-slate-200/80 lg:border-b-0 lg:border-r flex flex-col justify-between px-4 pt-4 pb-5 sm:px-6 lg:px-12 lg:py-12">
        <div className="w-full max-w-md mx-auto lg:mx-0 lg:ml-auto space-y-5 lg:space-y-8">
          {/* Clean App-Like Top Bar */}
          <div className="flex items-center justify-between gap-3">
            <button
              type="button"
              onClick={handleCancelPayment}
              className="inline-flex items-center gap-1 -ml-1.5 rounded-lg px-2 py-1.5 text-sm font-medium text-slate-600 hover:bg-slate-100 hover:text-slate-900 transition"
            >
              <ChevronLeft size={18} />
              <span>Back</span>
            </button>

            <div className="inline-flex items-center gap-1.5 rounded-full bg-emerald-50 border border-emerald-200/70 px-2.5 py-1 text-[11px] font-semibold text-emerald-700">
              <ShieldCheck size={13} />
              <span>Secure Checkout</span>
            </div>
          </div>

          {/* Merchant Identity + Hero Amount */}
          <div className="flex items-center justify-between gap-4 lg:flex-col lg:items-start lg:gap-5">
            <div className="flex items-center gap-3 min-w-0">
              <div className="flex h-10 w-10 lg:h-12 lg:w-12 shrink-0 items-center justify-center rounded-xl bg-slate-900 text-white text-sm font-bold tracking-tight shadow-sm">
                {getMerchantInitials(paymentData.merchantName)}
              </div>
              <div className="min-w-0">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                  Pay to
                </div>
                <h1 className="truncate text-sm sm:text-base lg:text-lg font-bold text-slate-900">
                  {paymentData.merchantName}
                </h1>
              </div>
            </div>

            <div className="text-right lg:text-left shrink-0">
              <div className="hidden lg:block text-xs font-medium text-slate-500 mb-1">
                Total amount due
              </div>
              <div className="text-2xl sm:text-3xl lg:text-5xl font-extrabold tracking-tight text-slate-900 tabular-nums leading-none">
                <span className="text-xs sm:text-sm lg:text-xl font-bold text-slate-400 mr-1">
                  {paymentData.currency}
                </span>
                {whole}
                <span className="text-base sm:text-lg lg:text-2xl font-semibold text-slate-400">
                  .{decimals}
                </span>
              </div>
            </div>
          </div>

          {/* Compact Receipt Breakdown (Desktop expanded, Mobile single clean row) */}
          <div className="rounded-2xl bg-slate-50 lg:bg-white border border-slate-200/70 p-3.5 lg:p-5 space-y-2.5 text-xs sm:text-sm">
            <div className="flex items-center justify-between">
              <span className="text-slate-500">Order Reference</span>
              <span className="font-mono font-semibold text-slate-700">{shortRef}</span>
            </div>
            <div className="hidden lg:flex items-center justify-between">
              <span className="text-slate-500">Processing Fee</span>
              <span className="font-semibold text-emerald-600">ETB 0.00</span>
            </div>
            <div className="hidden lg:flex items-center justify-between pt-2.5 border-t border-slate-100 text-base">
              <span className="font-semibold text-slate-900">Total due</span>
              <span className="font-extrabold text-slate-900 tabular-nums">
                {paymentData.currency} {whole}.{decimals}
              </span>
            </div>
          </div>
        </div>

        {/* Desktop Subtle Footer */}
        <div className="hidden lg:flex w-full max-w-md ml-auto items-center justify-between pt-8 text-xs text-slate-400">
          <span className="inline-flex items-center gap-1.5">
            <Lock size={12} />
            Powered by <strong className="text-slate-600">EasyPay</strong>
          </span>
          {paymentId && (
            <button
              type="button"
              onClick={() => setShowQrModal(true)}
              className="inline-flex items-center gap-1.5 font-semibold text-slate-500 hover:text-slate-900 transition"
            >
              <QrCode size={14} />
              Pay on phone
            </button>
          )}
        </div>
      </section>

      {/* RIGHT / BOTTOM: Structured Payment Form */}
      <main className="lg:col-span-7 flex-1 bg-slate-50 lg:bg-white flex flex-col justify-between px-4 py-5 sm:px-6 lg:px-14 lg:py-12">
        <div className="w-full max-w-md mx-auto lg:mx-0 space-y-6">
          {/* Payment Method Selection */}
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-xs font-bold uppercase tracking-wider text-slate-500">
                Payment Method
              </h2>
              {paymentData.methods.length > 1 && (
                <span className="text-[11px] font-medium text-slate-400">
                  Choose how to pay
                </span>
              )}
            </div>

            {paymentData.methods.length === 0 || !activeMethod ? (
              <div className="rounded-2xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-800 flex items-start gap-2.5">
                <AlertCircle size={18} className="shrink-0 mt-0.5 text-rose-600" />
                <span>No enabled payment methods are configured for this merchant.</span>
              </div>
            ) : paymentData.methods.length > 1 ? (
              <div
                className="grid grid-cols-2 gap-2.5"
                role="tablist"
                aria-label="Payment methods"
              >
                {paymentData.methods.map((method) => {
                  const isActive = method.code === activeMethod.code;
                  const isCard = method.inputKind === 'card';
                  return (
                    <button
                      key={method.code}
                      type="button"
                      role="tab"
                      aria-selected={isActive}
                      onClick={() => setSelectedMethodCode(method.code)}
                      className={`relative flex items-center gap-3 rounded-2xl border p-3.5 text-left transition-all ${
                        isActive
                          ? 'border-emerald-600 bg-white ring-2 ring-emerald-600/15 shadow-sm'
                          : 'border-slate-200 bg-white hover:border-slate-300'
                      }`}
                    >
                      <div
                        className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-xl transition-colors ${
                          isActive
                            ? 'bg-emerald-600 text-white'
                            : 'bg-slate-100 text-slate-500'
                        }`}
                      >
                        {isCard ? <CreditCard size={18} /> : <Smartphone size={18} />}
                      </div>
                      <div className="min-w-0 pr-3">
                        <div
                          className={`truncate text-sm font-bold ${
                            isActive ? 'text-slate-900' : 'text-slate-700'
                          }`}
                        >
                          {method.label}
                        </div>
                        <div className="truncate text-[11px] text-slate-400">
                          {method.subtitle}
                        </div>
                      </div>
                      {isActive && (
                        <span className="absolute top-2.5 right-2.5 flex h-4 w-4 items-center justify-center rounded-full bg-emerald-600 text-white">
                          <Check size={10} strokeWidth={3} />
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
            ) : (
              <div className="flex items-center gap-3 rounded-2xl border border-emerald-200 bg-emerald-50/50 p-3.5">
                <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-emerald-600 text-white">
                  {activeMethod.inputKind === 'card' ? (
                    <CreditCard size={18} />
                  ) : (
                    <Smartphone size={18} />
                  )}
                </div>
                <div>
                  <div className="text-sm font-bold text-slate-900">{activeMethod.label}</div>
                  <div className="text-xs text-slate-500">{activeMethod.subtitle}</div>
                </div>
              </div>
            )}
          </div>

          {/* Dynamic Payment Input Card */}
          {activeMethod && (
            <form onSubmit={handlePayment} className="space-y-5">
              <div className="rounded-2xl bg-white border border-slate-200/90 p-4 sm:p-5 shadow-sm space-y-4">
                {activeMethod.inputKind === 'card' ? (
                  <>
                    {/* Grouped Stripe-style Card Input Block */}
                    <div>
                      <div className="flex items-center justify-between mb-2">
                        <label
                          htmlFor="checkout-card-number"
                          className="text-xs font-semibold text-slate-700"
                        >
                          Card details
                        </label>
                        <div className="flex items-center gap-1.5">
                          <span
                            className={`rounded px-1.5 py-0.5 text-[10px] font-extrabold tracking-wider border ${
                              cardBrand === 'VISA'
                                ? 'bg-blue-600 text-white border-blue-600'
                                : 'bg-slate-50 text-slate-500 border-slate-200'
                            }`}
                          >
                            VISA
                          </span>
                          <span
                            className={`rounded px-1.5 py-0.5 text-[10px] font-extrabold tracking-wider border ${
                              cardBrand === 'MC'
                                ? 'bg-amber-600 text-white border-amber-600'
                                : 'bg-slate-50 text-slate-500 border-slate-200'
                            }`}
                          >
                            MC
                          </span>
                        </div>
                      </div>

                      <div className="overflow-hidden rounded-xl border border-slate-300 bg-white focus-within:border-emerald-600 focus-within:ring-2 focus-within:ring-emerald-600/15 transition">
                        {/* Row 1: Card Number */}
                        <div className="relative flex items-center border-b border-slate-200">
                          <CreditCard
                            size={17}
                            className="pointer-events-none absolute left-3.5 text-slate-400"
                          />
                          <input
                            id="checkout-card-number"
                            type="text"
                            inputMode="numeric"
                            autoComplete="cc-number"
                            placeholder="1234 5678 9101 1121"
                            value={cardNumber}
                            onChange={(e) => setCardNumber(formatCardNumberInput(e.target.value))}
                            required
                            className="w-full bg-transparent pl-10 pr-3.5 py-3.5 text-base font-medium text-slate-900 placeholder:text-slate-400 focus:outline-none tabular-nums"
                          />
                        </div>

                        {/* Row 2: Expiry & CVC Split 50/50 */}
                        <div className="grid grid-cols-2 divide-x divide-slate-200">
                          <input
                            aria-label="Card expiry"
                            type="text"
                            inputMode="numeric"
                            autoComplete="cc-exp"
                            placeholder="MM / YY"
                            value={cardExpiry}
                            onChange={(e) => setCardExpiry(formatExpiryInput(e.target.value))}
                            required
                            className="w-full bg-transparent px-3.5 py-3.5 text-base font-medium text-slate-900 placeholder:text-slate-400 focus:outline-none tabular-nums"
                          />
                          <div className="relative flex items-center">
                            <input
                              aria-label="Card CVC"
                              type="text"
                              inputMode="numeric"
                              autoComplete="cc-csc"
                              maxLength={4}
                              placeholder="CVC"
                              value={cardCvc}
                              onChange={(e) =>
                                setCardCvc(e.target.value.replace(/\D/g, '').slice(0, 4))
                              }
                              required
                              className="w-full bg-transparent pl-3.5 pr-9 py-3.5 text-base font-medium text-slate-900 placeholder:text-slate-400 focus:outline-none tabular-nums"
                            />
                            <Lock
                              size={14}
                              className="pointer-events-none absolute right-3.5 text-slate-400"
                            />
                          </div>
                        </div>
                      </div>
                    </div>

                    {/* Cardholder Name */}
                    <div>
                      <label
                        htmlFor="checkout-card-name"
                        className="block text-xs font-semibold text-slate-700 mb-2"
                      >
                        Name on card
                      </label>
                      <input
                        id="checkout-card-name"
                        type="text"
                        autoComplete="cc-name"
                        placeholder="Abebe Kebede"
                        value={cardHolderName}
                        onChange={(e) => setCardHolderName(e.target.value)}
                        required
                        className="w-full rounded-xl border border-slate-300 bg-white px-3.5 py-3.5 text-base font-medium text-slate-900 placeholder:text-slate-400 focus:border-emerald-600 focus:outline-none focus:ring-2 focus:ring-emerald-600/15 transition"
                      />
                    </div>
                  </>
                ) : (
                  /* Structured Mobile Wallet Phone Field */
                  <div className="space-y-3">
                    <div>
                      <label
                        htmlFor="checkout-phone-number"
                        className="block text-xs font-semibold text-slate-700 mb-2"
                      >
                        {activeMethod.label} Mobile Number
                      </label>
                      <div className="flex items-stretch overflow-hidden rounded-xl border border-slate-300 bg-white focus-within:border-emerald-600 focus-within:ring-2 focus-within:ring-emerald-600/15 transition">
                        <div className="flex items-center gap-1.5 bg-slate-50 border-r border-slate-200 px-3.5 text-sm font-bold text-slate-700 select-none">
                          <span>ET</span>
                          <span className="text-slate-400">
                            {activeMethod.phonePrefix || '+251'}
                          </span>
                        </div>
                        <input
                          id="checkout-phone-number"
                          type="tel"
                          inputMode="tel"
                          autoComplete="tel-national"
                          placeholder={activeMethod.phonePlaceholder || '911 234 567'}
                          value={phoneNumber}
                          onChange={(e) =>
                            setPhoneNumber(formatEthiopianPhoneInput(e.target.value))
                          }
                          required
                          className="w-full bg-transparent px-3.5 py-3.5 text-base font-semibold tracking-wide text-slate-900 placeholder:text-slate-400 focus:outline-none tabular-nums"
                        />
                      </div>
                    </div>

                    <div className="flex items-start gap-2.5 rounded-xl bg-slate-50 border border-slate-200/70 px-3.5 py-3 text-xs text-slate-600 leading-relaxed">
                      <Info size={15} className="shrink-0 mt-0.5 text-emerald-600" />
                      <span>{activeMethod.hint}</span>
                    </div>
                  </div>
                )}
              </div>

              {/* Primary Pay Button */}
              <button
                type="submit"
                disabled={isProcessing}
                className="w-full min-h-[54px] inline-flex items-center justify-center gap-2 rounded-2xl bg-emerald-600 px-5 py-3.5 text-base font-bold text-white shadow-lg shadow-emerald-600/20 hover:bg-emerald-700 disabled:opacity-60 active:scale-[0.99] transition"
              >
                {isProcessing ? (
                  <>
                    <Loader2 size={18} className="animate-spin" />
                    <span>Processing...</span>
                  </>
                ) : (
                  <>
                    <Lock size={16} />
                    <span>
                      Pay {paymentData.currency} {whole}.{decimals}
                    </span>
                  </>
                )}
              </button>
            </form>
          )}

          {/* Calm Security & Secondary QR Option */}
          <div className="pt-1 flex flex-col items-center gap-3 text-center">
            <div className="inline-flex items-center gap-1.5 text-xs text-slate-400">
              <Lock size={12} />
              <span>256-bit TLS encrypted • Secured by EasyPay</span>
            </div>

            {paymentId && (
              <button
                type="button"
                onClick={() => setShowQrModal(true)}
                className="lg:hidden inline-flex items-center gap-1.5 text-xs font-semibold text-slate-500 hover:text-slate-900 py-1"
              >
                <QrCode size={14} />
                <span>Pay from another device? Show QR</span>
              </button>
            )}
          </div>
        </div>
      </main>

      {/* Clean QR Modal / Bottom Sheet (only when requested) */}
      {showQrModal && paymentId && (
        <div
          className="fixed inset-0 z-50 bg-slate-950/60 backdrop-blur-xs flex items-end sm:items-center justify-center p-0 sm:p-4"
          onClick={(e) => {
            if (e.target === e.currentTarget) setShowQrModal(false);
          }}
        >
          <div className="w-full sm:max-w-sm rounded-t-3xl sm:rounded-3xl bg-white p-6 shadow-2xl space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <h3 className="text-base font-bold text-slate-900">Scan to Pay on Phone</h3>
                <p className="text-xs text-slate-500">
                  {paymentData.merchantName} • {paymentData.currency} {whole}.{decimals}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setShowQrModal(false)}
                aria-label="Close QR dialog"
                className="flex h-8 w-8 items-center justify-center rounded-full bg-slate-100 text-slate-500 hover:bg-slate-200 hover:text-slate-900"
              >
                <X size={16} />
              </button>
            </div>

            <div className="flex justify-center">
              <QrCodeDisplay
                value={`${window.location.origin}/checkout/${paymentId}`}
                size={210}
                downloadFileName={`easypay-checkout-${paymentId.slice(0, 8)}.png`}
                compact
              />
            </div>

            <Link
              to={`/qr/${paymentId}`}
              target="_blank"
              rel="noopener noreferrer"
              className="w-full min-h-[44px] inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-slate-50 px-4 py-2.5 text-xs font-bold text-slate-700 hover:bg-slate-100"
            >
              <span>Open Fullscreen QR Display</span>
              <ExternalLink size={13} />
            </Link>
          </div>
        </div>
      )}
    </div>
  );
};

export default CheckoutPage;
