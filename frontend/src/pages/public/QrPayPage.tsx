import React, { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import toast from 'react-hot-toast';
import {
  QrCode,
  CheckCircle2,
  Copy,
  Printer,
  ArrowRight,
  Loader2,
  AlertTriangle,
  ScanLine,
  RefreshCw,
  ExternalLink,
  Smartphone,
} from 'lucide-react';
import { apiFetch } from '@/lib/api';
import { parseQrCheckoutTarget } from '@/lib/qrCheckout';
import { QrCodeDisplay } from '@/components/common/QrCodeDisplay';

interface PublicCheckoutSession {
  id: string;
  amount: number;
  currency: string;
  merchantName: string;
  status: string;
  allowedPaymentMethods: string[];
  paymentMethod?: string;
}

interface FetchState {
  forId: string;
  session: PublicCheckoutSession | null;
  error: string;
}

const POLL_INTERVAL_MS = 4000;
const TERMINAL_STATUSES = new Set(['SUCCEEDED', 'FAILED', 'CANCELLED', 'EXPIRED']);

function formatMinorUnits(amountMinor: number, currency: string): string {
  return `${(amountMinor / 100).toFixed(2)} ${currency}`;
}

function validateCheckoutSession(
  raw: unknown,
  expectedId: string
): PublicCheckoutSession {
  if (!raw || typeof raw !== 'object') {
    throw new Error('Checkout API returned an empty or malformed response.');
  }
  const data = raw as Record<string, unknown>;
  const amount = typeof data.amount === 'number' ? data.amount : Number(data.amount);
  const currency = typeof data.currency === 'string' ? data.currency.trim() : '';
  const status = typeof data.status === 'string' ? data.status.trim() : '';
  const merchantName =
    typeof data.merchantName === 'string' ? data.merchantName.trim() : '';

  if (!Number.isFinite(amount) || amount <= 0) {
    throw new Error('Payment session is missing a valid positive amount.');
  }
  if (!currency) {
    throw new Error('Payment session is missing a valid currency.');
  }
  if (!status) {
    throw new Error('Payment session is missing an authoritative status.');
  }
  if (!merchantName) {
    throw new Error('Payment session is missing merchant identity.');
  }

  return {
    id: typeof data.id === 'string' && data.id.trim() ? data.id.trim() : expectedId,
    amount,
    currency,
    merchantName,
    status,
    allowedPaymentMethods: Array.isArray(data.allowedPaymentMethods)
      ? data.allowedPaymentMethods.filter((m): m is string => typeof m === 'string')
      : [],
    paymentMethod:
      typeof data.paymentMethod === 'string' ? data.paymentMethod : undefined,
  };
}

/**
 * Public scannable QR Code page:
 * - `/qr/:paymentId` renders a large, live-polling scannable QR code pointing to `/checkout/:paymentId`.
 * - `/qr` lets a user enter any EasyPay checkout URL or payment UUID to generate its scannable QR screen.
 */
const QrPayPage: React.FC = () => {
  const { paymentId } = useParams<{ paymentId?: string }>();
  const navigate = useNavigate();

  const [lookupInput, setLookupInput] = useState<string>('');
  const [lookupError, setLookupError] = useState<string>('');
  const [fetchState, setFetchState] = useState<FetchState | null>(null);
  const [refreshTick, setRefreshTick] = useState<number>(0);

  const parsedParam = paymentId
    ? parseQrCheckoutTarget(paymentId, window.location.hostname)
    : null;
  const validPaymentId = parsedParam?.kind === 'checkout' ? parsedParam.paymentId : null;
  const paramValidationError =
    paymentId && parsedParam?.kind !== 'checkout'
      ? 'Invalid payment ID in URL. Expected a valid UUID payment identifier.'
      : '';

  const loadSession = useCallback(
    async (id: string, silent: boolean): Promise<void> => {
      try {
        const raw = await apiFetch(`/api/v1/checkout/payments/${id}`, {
          requireAuth: false,
        });
        const validated = validateCheckoutSession(raw, id);
        setFetchState({ forId: id, session: validated, error: '' });
      } catch (err: unknown) {
        if (!silent) {
          const msg =
            err instanceof Error
              ? err.message
              : 'Unable to load payment session details.';
          setFetchState({ forId: id, session: null, error: msg });
        }
      }
    },
    []
  );

  // Initial load & manual refresh
  useEffect(() => {
    if (!validPaymentId) return;
    let cancelled = false;

    apiFetch(`/api/v1/checkout/payments/${validPaymentId}`, {
      requireAuth: false,
    })
      .then((raw) => {
        if (cancelled) return;
        const validated = validateCheckoutSession(raw, validPaymentId);
        setFetchState({ forId: validPaymentId, session: validated, error: '' });
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        const msg =
          err instanceof Error
            ? err.message
            : 'Unable to load payment session details.';
        setFetchState({ forId: validPaymentId, session: null, error: msg });
      });

    return () => {
      cancelled = true;
    };
  }, [validPaymentId, refreshTick]);

  const currentFetch =
    validPaymentId && fetchState?.forId === validPaymentId ? fetchState : null;
  const session = currentFetch?.session ?? null;
  const isLoading = Boolean(validPaymentId && !currentFetch);
  const loadError = paramValidationError || currentFetch?.error || '';

  // Live poll while payment is still awaiting completion
  useEffect(() => {
    if (!session || TERMINAL_STATUSES.has(session.status)) {
      return;
    }
    const timer = window.setInterval(() => {
      void loadSession(session.id, true);
    }, POLL_INTERVAL_MS);

    return () => window.clearInterval(timer);
  }, [loadSession, session]);

  const handleLookupSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setLookupError('');

    const parsed = parseQrCheckoutTarget(lookupInput, window.location.hostname);
    if (parsed.kind !== 'checkout') {
      setLookupError(
        parsed.kind === 'invalid'
          ? parsed.reason
          : 'Enter an EasyPay /checkout/<payment-id> URL or payment UUID.'
      );
      return;
    }

    navigate(`/qr/${parsed.paymentId}`);
  };

  const checkoutUrl = session
    ? `${window.location.origin}/checkout/${session.id}`
    : validPaymentId
      ? `${window.location.origin}/checkout/${validPaymentId}`
      : '';

  const handleCopyLink = () => {
    if (!checkoutUrl) return;
    navigator.clipboard.writeText(checkoutUrl);
    toast.success('Checkout URL copied to clipboard');
  };

  const handlePrint = () => {
    window.print();
  };

  const isPaid = session?.status === 'SUCCEEDED';

  return (
    <div className="min-h-screen bg-slate-50 pt-28 pb-20 px-4 sm:px-6 font-sans">
      <div className="mx-auto max-w-xl">
        {/* Header */}
        <div className="text-center mb-8">
          <div className="inline-flex items-center gap-2 rounded-full bg-emerald-100 px-3.5 py-1.5 text-xs font-bold uppercase tracking-wider text-emerald-700 mb-4">
            <QrCode size={14} />
            Scannable Checkout QR
          </div>
          <h1 className="text-3xl sm:text-4xl font-extrabold tracking-tight text-slate-900 mb-2">
            {paymentId ? 'Scan to Pay' : 'Display Payment QR Code'}
          </h1>
          <p className="text-slate-600 text-sm sm:text-base max-w-md mx-auto">
            {paymentId
              ? 'Scan this QR code with your phone camera or EasyPay scanner to open checkout and complete payment.'
              : 'Enter any EasyPay checkout link or payment ID to render a live, scannable checkout QR code.'}
          </p>
        </div>

        {/* Mode A: No paymentId yet -> Lookup Form */}
        {!paymentId && (
          <div className="rounded-3xl border border-slate-200 bg-white p-6 sm:p-8 shadow-xl shadow-slate-200/50 space-y-6">
            <form onSubmit={handleLookupSubmit} className="space-y-4">
              <div>
                <label
                  htmlFor="qr-payment-input"
                  className="block text-sm font-semibold text-slate-700 mb-2"
                >
                  Checkout URL or Payment UUID
                </label>
                <input
                  id="qr-payment-input"
                  type="text"
                  value={lookupInput}
                  onChange={(e) => setLookupInput(e.target.value)}
                  placeholder="https://easy-payment-gateway.vercel.app/checkout/01a236df-..."
                  className="w-full rounded-xl border border-slate-300 px-4 py-3 text-sm font-mono text-slate-900 focus:border-emerald-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/20"
                  required
                />
              </div>

              {lookupError && (
                <div className="flex items-start gap-2.5 rounded-xl border border-rose-200 bg-rose-50 p-3.5 text-sm text-rose-800">
                  <AlertTriangle size={16} className="shrink-0 mt-0.5 text-rose-600" />
                  <span>{lookupError}</span>
                </div>
              )}

              <button
                type="submit"
                className="w-full inline-flex items-center justify-center gap-2 rounded-xl bg-emerald-600 px-5 py-3 text-sm font-bold text-white shadow-sm hover:bg-emerald-700 transition-colors"
              >
                <QrCode size={16} />
                Show Scannable QR Code
              </button>
            </form>

            <div className="border-t border-slate-100 pt-5 flex flex-wrap items-center justify-between gap-3 text-sm">
              <Link
                to="/scan"
                className="inline-flex items-center gap-1.5 font-semibold text-emerald-700 hover:text-emerald-800"
              >
                <ScanLine size={16} />
                Open QR Scanner instead
              </Link>
              <Link
                to="/dashboard/qr-terminal"
                className="inline-flex items-center gap-1.5 font-semibold text-slate-600 hover:text-slate-900"
              >
                Merchant POS QR Terminal
                <ArrowRight size={15} />
              </Link>
            </div>
          </div>
        )}

        {/* Mode B: Live Scannable QR Card for /qr/:paymentId */}
        {paymentId && (
          <div className="rounded-3xl border border-slate-200 bg-white shadow-xl shadow-slate-200/50 overflow-hidden">
            {isLoading ? (
              <div className="flex flex-col items-center justify-center py-20 gap-3 text-slate-500">
                <Loader2 size={32} className="animate-spin text-emerald-600" />
                <p className="text-sm font-medium">Loading payment session...</p>
              </div>
            ) : loadError || !session ? (
              <div className="p-8 text-center space-y-4">
                <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-rose-100 text-rose-600">
                  <AlertTriangle size={24} />
                </div>
                <h2 className="text-lg font-bold text-slate-900">Payment Session Unavailable</h2>
                <p className="text-sm text-slate-600 max-w-sm mx-auto">
                  {loadError || 'This payment session could not be found or has expired.'}
                </p>
                <div className="flex justify-center gap-3 pt-2">
                  <Link
                    to="/qr"
                    className="rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-sm font-semibold text-slate-700 hover:bg-slate-50"
                  >
                    Try Another ID
                  </Link>
                  <Link
                    to="/scan"
                    className="rounded-xl bg-slate-900 px-4 py-2.5 text-sm font-semibold text-white hover:bg-slate-800"
                  >
                    Open Scanner
                  </Link>
                </div>
              </div>
            ) : (
              <div>
                {/* Top Summary Banner */}
                <div className="bg-slate-900 text-white px-6 py-6 sm:px-8 flex items-center justify-between gap-4">
                  <div>
                    <div className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                      Pay Merchant
                    </div>
                    <div className="text-lg font-bold mt-0.5">{session.merchantName}</div>
                  </div>
                  <div className="text-right">
                    <div className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                      Amount Due
                    </div>
                    <div className="text-2xl font-extrabold text-emerald-400 mt-0.5">
                      {formatMinorUnits(session.amount, session.currency)}
                    </div>
                  </div>
                </div>

                {/* Body */}
                <div className="p-6 sm:p-8 flex flex-col items-center gap-6">
                  {isPaid ? (
                    <div className="w-full rounded-2xl border border-emerald-200 bg-emerald-50 p-6 text-center space-y-3">
                      <CheckCircle2 size={48} className="mx-auto text-emerald-600" />
                      <h2 className="text-xl font-extrabold text-emerald-900">Payment Completed!</h2>
                      <p className="text-sm text-emerald-800">
                        {formatMinorUnits(session.amount, session.currency)} was successfully paid to{' '}
                        <strong>{session.merchantName}</strong>.
                      </p>
                    </div>
                  ) : TERMINAL_STATUSES.has(session.status) ? (
                    <div className="w-full rounded-2xl border border-rose-200 bg-rose-50 p-6 text-center space-y-3">
                      <AlertTriangle size={44} className="mx-auto text-rose-600" />
                      <h2 className="text-xl font-extrabold text-rose-900">
                        Payment {session.status}
                      </h2>
                      <p className="text-sm text-rose-800">
                        This payment session is in terminal state ({session.status}) and can no longer be paid via QR.
                      </p>
                    </div>
                  ) : (
                    <>
                      <QrCodeDisplay
                        value={checkoutUrl}
                        size={260}
                        title="Scan with Phone Camera"
                        subtitle={`Redirects directly to /checkout/${session.id.slice(0, 8)}...`}
                        downloadFileName={`easypay-qr-${session.id.slice(0, 8)}.png`}
                      />

                      <div className="inline-flex items-center gap-2 rounded-full bg-slate-100 px-3.5 py-1.5 text-xs font-semibold text-slate-700">
                        <span className="h-2 w-2 rounded-full bg-emerald-500 animate-pulse" />
                        <span>Status: {session.status}</span>
                        <span className="text-slate-400">•</span>
                        <span>Auto-refreshing</span>
                      </div>
                    </>
                  )}

                  {/* Checkout URL Readout */}
                  <div className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 flex items-center justify-between gap-2">
                    <span className="truncate font-mono text-xs text-slate-600">{checkoutUrl}</span>
                    <button
                      type="button"
                      onClick={handleCopyLink}
                      className="shrink-0 inline-flex items-center gap-1 rounded-lg bg-white border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-100"
                    >
                      <Copy size={13} />
                      Copy
                    </button>
                  </div>

                  {/* Primary & Secondary Actions */}
                  <div className="w-full grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <Link
                      to={`/checkout/${session.id}`}
                      className="inline-flex items-center justify-center gap-2 rounded-xl bg-emerald-600 px-5 py-3 text-sm font-bold text-white shadow-sm hover:bg-emerald-700 transition-colors"
                    >
                      <Smartphone size={16} />
                      {isPaid ? 'View Receipt' : 'Pay on This Device'}
                      <ExternalLink size={14} />
                    </Link>

                    <div className="grid grid-cols-2 gap-2">
                      <button
                        type="button"
                        onClick={handlePrint}
                        className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-3 text-sm font-semibold text-slate-700 hover:bg-slate-50"
                      >
                        <Printer size={15} />
                        Print
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setFetchState(null);
                          setRefreshTick((t) => t + 1);
                        }}
                        className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-3 text-sm font-semibold text-slate-700 hover:bg-slate-50"
                      >
                        <RefreshCw size={15} />
                        Refresh
                      </button>
                    </div>
                  </div>
                </div>

                {/* Footer Nav */}
                <div className="border-t border-slate-100 bg-slate-50 px-6 py-3.5 flex items-center justify-between text-xs text-slate-500">
                  <Link to="/qr" className="hover:text-slate-800 font-semibold">
                    ← Generate Another QR
                  </Link>
                  <Link to="/scan" className="inline-flex items-center gap-1 text-emerald-700 font-semibold hover:text-emerald-800">
                    <ScanLine size={14} />
                    Open Camera Scanner
                  </Link>
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
};

export default QrPayPage;
