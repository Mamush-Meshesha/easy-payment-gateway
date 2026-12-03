import React, { useCallback, useEffect, useState } from 'react';
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom';
import { useSelector } from 'react-redux';
import toast from 'react-hot-toast';
import {
  QrCode,
  CheckCircle2,
  Copy,
  Printer,
  Share2,
  Loader2,
  AlertTriangle,
  ScanLine,
  RefreshCw,
  ShieldCheck,
  Smartphone,
} from 'lucide-react';
import type { RootState } from '@/store/store';
import { apiFetch } from '@/lib/api';
import { isValidUuid, parseQrCheckoutTarget } from '@/lib/qrCheckout';
import { QrCodeDisplay } from '@/components/common/QrCodeDisplay';

interface PublicMerchantProfile {
  merchantId: string;
  merchantName: string;
  status: string;
  allowedPaymentMethods: string[];
  defaultCurrency: string;
  qrMode: string;
}

interface PublicCheckoutSession {
  id: string;
  amount: number;
  currency: string;
  merchantName: string;
  status: string;
}

type ResolvedQrPayload =
  | { kind: 'merchant'; profile: PublicMerchantProfile }
  | { kind: 'payment'; session: PublicCheckoutSession };

interface FetchState {
  forId: string;
  resolved: ResolvedQrPayload | null;
  error: string;
}

const POLL_INTERVAL_MS = 4000;
const TERMINAL_STATUSES = new Set(['SUCCEEDED', 'FAILED', 'CANCELLED', 'EXPIRED']);

function formatMinorUnits(amountMinor: number, currency: string): string {
  return `${(amountMinor / 100).toFixed(2)} ${currency}`;
}

function parseMerchantProfile(raw: unknown, expectedId: string): PublicMerchantProfile {
  if (!raw || typeof raw !== 'object') {
    throw new Error('Malformed merchant response.');
  }
  const data = raw as Record<string, unknown>;
  const merchantName =
    typeof data.merchantName === 'string' ? data.merchantName.trim() : '';
  const status = typeof data.status === 'string' ? data.status.trim() : '';
  if (!merchantName || !status) {
    throw new Error('Merchant profile is incomplete.');
  }
  return {
    merchantId:
      typeof data.merchantId === 'string' && data.merchantId.trim()
        ? data.merchantId.trim()
        : expectedId,
    merchantName,
    status,
    allowedPaymentMethods: Array.isArray(data.allowedPaymentMethods)
      ? data.allowedPaymentMethods.filter((m): m is string => typeof m === 'string')
      : [],
    defaultCurrency:
      typeof data.defaultCurrency === 'string' && data.defaultCurrency.trim()
        ? data.defaultCurrency.trim()
        : 'ETB',
    qrMode: typeof data.qrMode === 'string' ? data.qrMode : 'STATIC_MERCHANT',
  };
}

function parsePaymentSession(raw: unknown, expectedId: string): PublicCheckoutSession {
  if (!raw || typeof raw !== 'object') {
    throw new Error('Malformed payment response.');
  }
  const data = raw as Record<string, unknown>;
  const amount = typeof data.amount === 'number' ? data.amount : Number(data.amount);
  const currency = typeof data.currency === 'string' ? data.currency.trim() : '';
  const status = typeof data.status === 'string' ? data.status.trim() : '';
  const merchantName =
    typeof data.merchantName === 'string' ? data.merchantName.trim() : '';

  if (!Number.isFinite(amount) || amount <= 0 || !currency || !status || !merchantName) {
    throw new Error('Payment session details are incomplete.');
  }

  return {
    id: typeof data.id === 'string' && data.id.trim() ? data.id.trim() : expectedId,
    amount,
    currency,
    merchantName,
    status,
  };
}

async function resolveQrEntity(id: string): Promise<ResolvedQrPayload> {
  // 1. Primary path: Per-tenant static Merchant QR (/api/v1/checkout/merchants/:merchantId)
  try {
    const merchantRaw = await apiFetch(`/api/v1/checkout/merchants/${id}`, {
      requireAuth: false,
    });
    return { kind: 'merchant', profile: parseMerchantProfile(merchantRaw, id) };
  } catch (merchantErr: unknown) {
    // If merchant is explicitly suspended/inactive, surface that immediately without falling through
    if (
      merchantErr instanceof Error &&
      /not currently accepting|inactive|suspended/i.test(merchantErr.message)
    ) {
      throw merchantErr;
    }

    // 2. Secondary path: Single-use payment QR (/api/v1/checkout/payments/:paymentId)
    try {
      const paymentRaw = await apiFetch(`/api/v1/checkout/payments/${id}`, {
        requireAuth: false,
      });
      return { kind: 'payment', session: parsePaymentSession(paymentRaw, id) };
    } catch {
      throw merchantErr instanceof Error
        ? merchantErr
        : new Error('No active merchant or payment session found for this ID.');
    }
  }
}

/**
 * Clean, standalone, mobile-first QR Code page (NO website header or footer):
 * - `/qr/:id`: displays a tenant's permanent static QR (pointing to `/pay/:merchantId`),
 *   or a single-use checkout QR if `:id` belongs to a specific payment.
 * - `/qr`: auto-redirects logged-in merchants to `/qr/:merchantId`, or shows a minimal lookup card.
 */
const QrPayPage: React.FC = () => {
  const { id } = useParams<{ id?: string }>();
  const navigate = useNavigate();
  const { user } = useSelector((state: RootState) => state.auth);

  const [lookupInput, setLookupInput] = useState<string>('');
  const [lookupError, setLookupError] = useState<string>('');
  const [fetchState, setFetchState] = useState<FetchState | null>(null);
  const [refreshTick, setRefreshTick] = useState<number>(0);

  const normalizedId = id?.trim().toLowerCase() ?? '';
  const validId = normalizedId && isValidUuid(normalizedId) ? normalizedId : null;
  const idValidationError =
    normalizedId && !validId
      ? 'Invalid QR link ID. Expected a valid tenant Merchant UUID.'
      : '';

  useEffect(() => {
    if (!validId) return;
    let cancelled = false;

    resolveQrEntity(validId)
      .then((resolved) => {
        if (!cancelled) {
          setFetchState({ forId: validId, resolved, error: '' });
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          const msg =
            err instanceof Error ? err.message : 'Unable to load QR code details.';
          setFetchState({ forId: validId, resolved: null, error: msg });
        }
      });

    return () => {
      cancelled = true;
    };
  }, [validId, refreshTick]);

  const currentFetch = validId && fetchState?.forId === validId ? fetchState : null;
  const resolved = currentFetch?.resolved ?? null;
  const isLoading = Boolean(validId && !currentFetch);
  const loadError = idValidationError || currentFetch?.error || '';

  const pollSinglePayment = useCallback(async (paymentId: string) => {
    try {
      const raw = await apiFetch(`/api/v1/checkout/payments/${paymentId}`, {
        requireAuth: false,
      });
      const session = parsePaymentSession(raw, paymentId);
      setFetchState({
        forId: paymentId,
        resolved: { kind: 'payment', session },
        error: '',
      });
    } catch {
      // Keep current rendered view on transient poll error; user can manually refresh
    }
  }, []);

  // Poll only when rendering a single-use payment QR that is not yet terminal
  useEffect(() => {
    if (
      !resolved ||
      resolved.kind !== 'payment' ||
      TERMINAL_STATUSES.has(resolved.session.status)
    ) {
      return;
    }
    const timer = window.setInterval(() => {
      void pollSinglePayment(resolved.session.id);
    }, POLL_INTERVAL_MS);

    return () => window.clearInterval(timer);
  }, [pollSinglePayment, resolved]);

  // If logged-in merchant visits `/qr` directly, go straight to their clean tenant QR!
  if (!normalizedId && user?.merchantId && isValidUuid(user.merchantId)) {
    return <Navigate to={`/qr/${user.merchantId}`} replace />;
  }

  const handleLookupSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setLookupError('');

    const raw = lookupInput.trim();
    if (!raw) {
      setLookupError('Enter a Merchant ID or EasyPay QR link.');
      return;
    }

    if (isValidUuid(raw)) {
      navigate(`/qr/${raw.toLowerCase()}`);
      return;
    }

    const parsed = parseQrCheckoutTarget(raw, window.location.hostname);
    if (parsed.kind === 'merchant_pay') {
      navigate(`/qr/${parsed.merchantId}`);
      return;
    }
    if (parsed.kind === 'checkout') {
      navigate(`/qr/${parsed.paymentId}`);
      return;
    }

    setLookupError(
      parsed.kind === 'invalid'
        ? parsed.reason
        : 'Enter a valid Merchant UUID or EasyPay /pay/<merchant-id> URL.'
    );
  };

  const targetUrl =
    resolved?.kind === 'merchant'
      ? `${window.location.origin}/pay/${resolved.profile.merchantId}`
      : resolved?.kind === 'payment'
        ? `${window.location.origin}/checkout/${resolved.session.id}`
        : '';

  const handleCopy = () => {
    if (!targetUrl) return;
    navigator.clipboard.writeText(targetUrl);
    toast.success('Payment link copied');
  };

  const handleShare = async () => {
    if (!targetUrl) return;
    const title =
      resolved?.kind === 'merchant'
        ? `Pay ${resolved.profile.merchantName} with EasyPay`
        : 'Pay with EasyPay';

    if (typeof navigator !== 'undefined' && navigator.share) {
      try {
        await navigator.share({ title, url: targetUrl });
        return;
      } catch {
        // User cancelled share sheet; do not show error
        return;
      }
    }
    handleCopy();
  };

  return (
    <div className="min-h-[100dvh] w-full bg-slate-950 text-slate-900 flex flex-col items-center justify-center px-4 py-6 sm:p-6 print:bg-white print:p-0">
      {/* Mode A: No ID yet -> Clean minimal lookup card */}
      {!normalizedId && (
        <div className="w-full max-w-sm rounded-3xl bg-white p-6 sm:p-7 shadow-2xl space-y-5">
          <div className="flex flex-col items-center text-center gap-2">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-emerald-600 text-white shadow-md shadow-emerald-600/30">
              <QrCode size={24} />
            </div>
            <h1 className="text-xl font-extrabold tracking-tight text-slate-900">
              Merchant Payment QR
            </h1>
            <p className="text-xs sm:text-sm text-slate-500">
              One permanent QR code per merchant. Enter your Merchant ID to open your clean counter QR screen.
            </p>
          </div>

          <form onSubmit={handleLookupSubmit} className="space-y-3.5">
            <div>
              <label
                htmlFor="tenant-id-input"
                className="block text-xs font-bold uppercase tracking-wider text-slate-500 mb-1.5"
              >
                Merchant ID or Pay URL
              </label>
              <input
                id="tenant-id-input"
                type="text"
                value={lookupInput}
                onChange={(e) => setLookupInput(e.target.value)}
                placeholder="Paste Merchant UUID or /pay/..."
                className="w-full rounded-xl border border-slate-300 px-3.5 py-3 text-sm font-mono text-slate-900 focus:border-emerald-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/20"
                required
              />
            </div>

            {lookupError && (
              <div className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
                <AlertTriangle size={15} className="shrink-0 mt-0.5 text-rose-600" />
                <span>{lookupError}</span>
              </div>
            )}

            <button
              type="submit"
              className="w-full min-h-[48px] inline-flex items-center justify-center gap-2 rounded-xl bg-emerald-600 px-4 py-3 text-sm font-bold text-white shadow-sm hover:bg-emerald-700 active:scale-[0.99] transition"
            >
              <QrCode size={17} />
              Open Clean QR Screen
            </button>
          </form>

          <div className="pt-2 border-t border-slate-100 flex items-center justify-between text-xs font-semibold">
            <Link
              to="/scan"
              className="inline-flex items-center gap-1.5 text-emerald-700 hover:text-emerald-800"
            >
              <ScanLine size={15} />
              Scan QR instead
            </Link>
            <Link to="/login" className="text-slate-500 hover:text-slate-800">
              Merchant Sign In →
            </Link>
          </div>
        </div>
      )}

      {/* Mode B: Clean Fullscreen Scannable QR Card */}
      {normalizedId && (
        <div className="w-full max-w-sm rounded-3xl bg-white shadow-2xl overflow-hidden print:shadow-none print:border print:border-slate-200">
          {isLoading ? (
            <div className="flex flex-col items-center justify-center py-24 px-6 gap-3 text-slate-500">
              <Loader2 size={32} className="animate-spin text-emerald-600" />
              <p className="text-sm font-medium">Loading QR code...</p>
            </div>
          ) : loadError || !resolved ? (
            <div className="p-7 text-center space-y-4">
              <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-rose-100 text-rose-600">
                <AlertTriangle size={24} />
              </div>
              <h2 className="text-lg font-bold text-slate-900">QR Unavailable</h2>
              <p className="text-xs sm:text-sm text-slate-600">
                {loadError || 'This merchant or payment QR could not be verified.'}
              </p>
              <div className="flex flex-col sm:flex-row gap-2.5 pt-2">
                <Link
                  to="/qr"
                  className="flex-1 min-h-[44px] inline-flex items-center justify-center rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-sm font-semibold text-slate-700 hover:bg-slate-50"
                >
                  Try Another ID
                </Link>
                <Link
                  to="/scan"
                  className="flex-1 min-h-[44px] inline-flex items-center justify-center rounded-xl bg-slate-900 px-4 py-2.5 text-sm font-semibold text-white hover:bg-slate-800"
                >
                  Open Scanner
                </Link>
              </div>
            </div>
          ) : resolved.kind === 'merchant' ? (
            /* PER-TENANT PERMANENT MERCHANT QR CARD */
            <div className="flex flex-col items-center">
              {/* Brand Banner */}
              <div className="w-full bg-emerald-600 px-6 py-5 text-center text-white">
                <div className="inline-flex items-center gap-1.5 rounded-full bg-white/15 px-3 py-1 text-[11px] font-bold uppercase tracking-wider mb-2">
                  <ShieldCheck size={13} />
                  EasyPay Verified Merchant
                </div>
                <h1 className="text-xl sm:text-2xl font-extrabold tracking-tight break-words">
                  {resolved.profile.merchantName}
                </h1>
              </div>

              {/* Clean Centered QR Body */}
              <div className="w-full px-5 py-6 sm:px-7 sm:py-7 flex flex-col items-center gap-4">
                <QrCodeDisplay
                  value={targetUrl}
                  size={256}
                  downloadFileName={`easypay-merchant-${resolved.profile.merchantId.slice(0, 8)}.png`}
                />

                <div className="text-center space-y-1.5">
                  <p className="text-sm font-bold text-slate-900">
                    Scan to Pay Any Amount
                  </p>
                  <p className="text-xs text-slate-500">
                    Point your phone camera or EasyPay scanner at this code
                  </p>
                </div>

                {resolved.profile.allowedPaymentMethods.length > 0 && (
                  <div className="flex flex-wrap items-center justify-center gap-1.5">
                    {resolved.profile.allowedPaymentMethods.map((method) => (
                      <span
                        key={method}
                        className="rounded-full bg-slate-100 px-3 py-1 text-[11px] font-bold uppercase tracking-wide text-slate-700"
                      >
                        {method}
                      </span>
                    ))}
                  </div>
                )}

                {/* Compact Touch-Friendly Action Controls (Hidden when printing) */}
                <div className="w-full pt-2 space-y-2.5 print:hidden">
                  <Link
                    to={`/pay/${resolved.profile.merchantId}`}
                    className="w-full min-h-[48px] inline-flex items-center justify-center gap-2 rounded-xl bg-slate-900 px-4 py-3 text-sm font-bold text-white hover:bg-slate-800 active:scale-[0.99] transition"
                  >
                    <Smartphone size={16} />
                    Pay on This Phone
                  </Link>

                  <div className="grid grid-cols-3 gap-2">
                    <button
                      type="button"
                      onClick={() => void handleShare()}
                      className="min-h-[44px] inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-2 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      <Share2 size={14} />
                      Share
                    </button>
                    <button
                      type="button"
                      onClick={handleCopy}
                      className="min-h-[44px] inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-2 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      <Copy size={14} />
                      Copy
                    </button>
                    <button
                      type="button"
                      onClick={() => window.print()}
                      className="min-h-[44px] inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-2 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      <Printer size={14} />
                      Print
                    </button>
                  </div>
                </div>
              </div>
            </div>
          ) : (
            /* SINGLE-USE PAYMENT QR CARD (Legacy/Invoice support) */
            <div className="flex flex-col items-center">
              <div className="w-full bg-slate-900 px-6 py-5 text-center text-white">
                <div className="text-[11px] font-bold uppercase tracking-wider text-slate-400">
                  {resolved.session.merchantName}
                </div>
                <div className="text-2xl font-extrabold text-emerald-400 mt-1">
                  {formatMinorUnits(resolved.session.amount, resolved.session.currency)}
                </div>
              </div>

              <div className="w-full px-5 py-6 sm:px-7 flex flex-col items-center gap-4">
                {resolved.session.status === 'SUCCEEDED' ? (
                  <div className="w-full rounded-2xl border border-emerald-200 bg-emerald-50 p-5 text-center space-y-2">
                    <CheckCircle2 size={44} className="mx-auto text-emerald-600" />
                    <h2 className="text-lg font-extrabold text-emerald-900">
                      Payment Completed
                    </h2>
                    <p className="text-xs text-emerald-800">
                      Paid to {resolved.session.merchantName}.
                    </p>
                  </div>
                ) : TERMINAL_STATUSES.has(resolved.session.status) ? (
                  <div className="w-full rounded-2xl border border-rose-200 bg-rose-50 p-5 text-center space-y-2">
                    <AlertTriangle size={40} className="mx-auto text-rose-600" />
                    <h2 className="text-lg font-extrabold text-rose-900">
                      Payment {resolved.session.status}
                    </h2>
                  </div>
                ) : (
                  <>
                    <QrCodeDisplay
                      value={targetUrl}
                      size={240}
                      downloadFileName={`easypay-qr-${resolved.session.id.slice(0, 8)}.png`}
                    />
                    <div className="inline-flex items-center gap-2 rounded-full bg-slate-100 px-3 py-1 text-xs font-semibold text-slate-700">
                      <span className="h-2 w-2 rounded-full bg-emerald-500 animate-pulse" />
                      <span>{resolved.session.status}</span>
                    </div>
                  </>
                )}

                <div className="w-full space-y-2.5 print:hidden">
                  <Link
                    to={`/checkout/${resolved.session.id}`}
                    className="w-full min-h-[48px] inline-flex items-center justify-center gap-2 rounded-xl bg-emerald-600 px-4 py-3 text-sm font-bold text-white hover:bg-emerald-700"
                  >
                    <Smartphone size={16} />
                    {resolved.session.status === 'SUCCEEDED'
                      ? 'View Receipt'
                      : 'Pay on This Phone'}
                  </Link>
                  <div className="grid grid-cols-2 gap-2">
                    <button
                      type="button"
                      onClick={handleCopy}
                      className="min-h-[44px] inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      <Copy size={14} />
                      Copy Link
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setFetchState(null);
                        setRefreshTick((t) => t + 1);
                      }}
                      className="min-h-[44px] inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                    >
                      <RefreshCw size={14} />
                      Refresh
                    </button>
                  </div>
                </div>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
};

export default QrPayPage;
