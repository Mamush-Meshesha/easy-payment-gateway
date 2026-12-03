import React, { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import toast from 'react-hot-toast';
import {
  QrCode,
  CheckCircle2,
  Copy,
  Printer,
  ExternalLink,
  RefreshCw,
  Loader2,
  AlertTriangle,
  Plus,
  Maximize2,
  KeyRound,
  ScanLine,
} from 'lucide-react';
import { apiFetch } from '@/lib/api';
import { QrCodeDisplay } from '@/components/common/QrCodeDisplay';

interface GeneratedQrPayment {
  id: string;
  amountMinor: number;
  currency: string;
  merchantReference: string;
  paymentMethod: string;
  status: string;
  checkoutUrl: string;
  createdAt: string;
}

const POLL_INTERVAL_MS = 4000;
const TERMINAL_STATUSES = new Set(['SUCCEEDED', 'FAILED', 'CANCELLED', 'EXPIRED']);
const DEFAULT_TELEBIRR_PROVIDER_ID = 'be9d2613-eab7-4164-8b23-00a3f1ae494b';

function formatMinorUnits(amountMinor: number, currency: string): string {
  return `${(amountMinor / 100).toFixed(2)} ${currency}`;
}

const QrTerminal: React.FC = () => {
  const [amountMajor, setAmountMajor] = useState<string>('');
  const [currency, setCurrency] = useState<'ETB' | 'USD'>('ETB');
  const [paymentMethod, setPaymentMethod] = useState<'TELEBIRR' | 'CARD'>('TELEBIRR');
  const [merchantReference, setMerchantReference] = useState<string>('');
  const [customerEmail, setCustomerEmail] = useState<string>('');
  const [providerId, setProviderId] = useState<string>(DEFAULT_TELEBIRR_PROVIDER_ID);
  const [apiKey, setApiKey] = useState<string>('');

  const [isSubmitting, setIsSubmitting] = useState<boolean>(false);
  const [formError, setFormError] = useState<string>('');
  const [pollError, setPollError] = useState<string>('');
  const [activePayment, setActivePayment] = useState<GeneratedQrPayment | null>(null);
  const [recentPayments, setRecentPayments] = useState<GeneratedQrPayment[]>([]);

  const pollStatus = useCallback(async (paymentId: string) => {
    try {
      const data = await apiFetch(`/api/v1/checkout/payments/${paymentId}`, {
        requireAuth: false,
      });
      if (!data || typeof data.status !== 'string' || !data.status.trim()) {
        return;
      }
      const nextStatus = data.status.trim();
      setPollError('');
      setActivePayment((prev) =>
        prev && prev.id === paymentId ? { ...prev, status: nextStatus } : prev
      );
      setRecentPayments((prev) =>
        prev.map((item) =>
          item.id === paymentId ? { ...item, status: nextStatus } : item
        )
      );
    } catch (err: unknown) {
      const msg =
        err instanceof Error ? err.message : 'Unable to refresh live payment status.';
      setPollError(msg);
    }
  }, []);

  useEffect(() => {
    if (!activePayment || TERMINAL_STATUSES.has(activePayment.status)) {
      return;
    }
    const timer = window.setInterval(() => {
      void pollStatus(activePayment.id);
    }, POLL_INTERVAL_MS);

    return () => window.clearInterval(timer);
  }, [activePayment, pollStatus]);

  const handleGenerate = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');
    setPollError('');

    const parsedMajor = Number(amountMajor);
    if (!Number.isFinite(parsedMajor) || parsedMajor <= 0) {
      setFormError('Enter a valid amount greater than 0.');
      return;
    }
    const amountMinor = Math.round(parsedMajor * 100);
    if (!Number.isInteger(amountMinor) || amountMinor <= 0) {
      setFormError('Amount must convert to a positive integer minor unit.');
      return;
    }
    if (!apiKey.trim()) {
      setFormError('Your merchant secret API Key is required to create a live payment.');
      return;
    }
    if (!providerId.trim()) {
      setFormError('A valid Provider ID is required.');
      return;
    }

    const reference = merchantReference.trim() || `POS-${Date.now()}`;

    setIsSubmitting(true);
    try {
      const data = await apiFetch('/api/v1/payments', {
        method: 'POST',
        requireAuth: false,
        headers: {
          'X-Api-Key': apiKey.trim(),
          'Idempotency-Key': crypto.randomUUID(),
        },
        body: JSON.stringify({
          merchantReference: reference,
          amount: amountMinor,
          currency,
          customerId: customerEmail.trim() || undefined,
          paymentMethod,
          providerId: providerId.trim(),
          returnUrl: `${window.location.origin}/dashboard/payments`,
        }),
      });

      if (!data || typeof data.id !== 'string' || !data.id.trim()) {
        throw new Error('Payment API response did not include a valid payment ID.');
      }

      const createdId = data.id.trim();
      const status =
        typeof data.status === 'string' && data.status.trim()
          ? data.status.trim()
          : 'PENDING';

      const created: GeneratedQrPayment = {
        id: createdId,
        amountMinor,
        currency,
        merchantReference: reference,
        paymentMethod,
        status,
        checkoutUrl: `${window.location.origin}/checkout/${createdId}`,
        createdAt: new Date().toLocaleTimeString(),
      };

      setActivePayment(created);
      setRecentPayments((prev) => [created, ...prev.slice(0, 7)]);
      toast.success('Scannable checkout QR generated');
    } catch (err: unknown) {
      const msg =
        err instanceof Error ? err.message : 'Failed to create payment session.';
      setFormError(msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleCopyUrl = (url: string) => {
    navigator.clipboard.writeText(url);
    toast.success('Checkout URL copied');
  };

  const handleResetTerminal = () => {
    setActivePayment(null);
    setAmountMajor('');
    setMerchantReference('');
    setCustomerEmail('');
    setFormError('');
    setPollError('');
  };

  const isPaid = activePayment?.status === 'SUCCEEDED';
  const isTerminalFailure = Boolean(
    activePayment &&
      TERMINAL_STATUSES.has(activePayment.status) &&
      activePayment.status !== 'SUCCEEDED'
  );

  return (
    <div className="max-w-6xl mx-auto space-y-6">
      {/* Page Header */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <div className="inline-flex items-center gap-2 rounded-full bg-sky-100 px-3 py-1 text-xs font-bold uppercase tracking-wider text-sky-700 mb-2">
            <QrCode size={14} />
            POS QR Terminal
          </div>
          <h1 className="text-2xl font-extrabold text-slate-900 tracking-tight">
            In-Person Checkout QR Generator
          </h1>
          <p className="text-sm text-slate-500 mt-1">
            Create a payment and display a live scannable QR code that directs customers straight to hosted checkout.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <Link
            to="/scan"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          >
            <ScanLine size={15} />
            Open Public Scanner
          </Link>
          <Link
            to="/dashboard/api-keys"
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          >
            <KeyRound size={15} />
            Manage API Keys
          </Link>
        </div>
      </div>

      {/* Main Split Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        {/* Left: POS Input Form */}
        <div className="lg:col-span-5 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm">
          <h2 className="text-base font-bold text-slate-900 mb-1">Create QR Payment</h2>
          <p className="text-xs text-slate-500 mb-5">
            Generates a real payment via <code className="font-mono text-slate-700">POST /api/v1/payments</code> and encodes its checkout link into a scannable QR.
          </p>

          <form onSubmit={handleGenerate} className="space-y-4">
            <div className="grid grid-cols-3 gap-3">
              <div className="col-span-2">
                <label className="block text-xs font-semibold text-slate-700 mb-1.5">
                  Amount
                </label>
                <input
                  type="number"
                  step="0.01"
                  min="0.01"
                  placeholder="250.00"
                  value={amountMajor}
                  onChange={(e) => setAmountMajor(e.target.value)}
                  disabled={isSubmitting}
                  required
                  className="w-full rounded-lg border border-slate-300 px-3.5 py-2.5 text-sm font-semibold text-slate-900 focus:border-sky-500 focus:outline-none focus:ring-2 focus:ring-sky-500/20"
                />
              </div>

              <div>
                <label className="block text-xs font-semibold text-slate-700 mb-1.5">
                  Currency
                </label>
                <select
                  value={currency}
                  onChange={(e) => setCurrency(e.target.value as 'ETB' | 'USD')}
                  disabled={isSubmitting}
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5 text-sm font-semibold text-slate-900 focus:border-sky-500 focus:outline-none focus:ring-2 focus:ring-sky-500/20"
                >
                  <option value="ETB">ETB</option>
                  <option value="USD">USD</option>
                </select>
              </div>
            </div>

            <div>
              <label className="block text-xs font-semibold text-slate-700 mb-1.5">
                Default Payment Method
              </label>
              <div className="grid grid-cols-2 gap-2">
                {(['TELEBIRR', 'CARD'] as const).map((method) => (
                  <button
                    key={method}
                    type="button"
                    onClick={() => setPaymentMethod(method)}
                    disabled={isSubmitting}
                    className={`rounded-lg border px-3 py-2 text-xs font-bold transition-colors ${
                      paymentMethod === method
                        ? 'border-sky-600 bg-sky-50 text-sky-700'
                        : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
                    }`}
                  >
                    {method === 'TELEBIRR' ? 'Telebirr Mobile Money' : 'Card Payment'}
                  </button>
                ))}
              </div>
            </div>

            <div>
              <label className="block text-xs font-semibold text-slate-700 mb-1.5">
                Order Reference (Optional)
              </label>
              <input
                type="text"
                placeholder="e.g. TABLE-04 or INV-1029"
                value={merchantReference}
                onChange={(e) => setMerchantReference(e.target.value)}
                disabled={isSubmitting}
                className="w-full rounded-lg border border-slate-300 px-3.5 py-2 text-sm text-slate-900 focus:border-sky-500 focus:outline-none focus:ring-2 focus:ring-sky-500/20"
              />
            </div>

            <div>
              <label className="block text-xs font-semibold text-slate-700 mb-1.5">
                Customer Email (Optional)
              </label>
              <input
                type="email"
                placeholder="customer@example.com"
                value={customerEmail}
                onChange={(e) => setCustomerEmail(e.target.value)}
                disabled={isSubmitting}
                className="w-full rounded-lg border border-slate-300 px-3.5 py-2 text-sm text-slate-900 focus:border-sky-500 focus:outline-none focus:ring-2 focus:ring-sky-500/20"
              />
            </div>

            <div>
              <label className="block text-xs font-semibold text-slate-700 mb-1.5">
                Provider ID
              </label>
              <input
                type="text"
                value={providerId}
                onChange={(e) => setProviderId(e.target.value)}
                disabled={isSubmitting}
                required
                className="w-full rounded-lg border border-slate-300 px-3.5 py-2 font-mono text-xs text-slate-700 focus:border-sky-500 focus:outline-none focus:ring-2 focus:ring-sky-500/20"
              />
            </div>

            <div>
              <label className="block text-xs font-semibold text-slate-700 mb-1.5">
                Merchant Secret API Key <span className="text-rose-500">*</span>
              </label>
              <input
                type="password"
                placeholder="sk_test_... or sk_live_..."
                value={apiKey}
                onChange={(e) => setApiKey(e.target.value)}
                disabled={isSubmitting}
                required
                className="w-full rounded-lg border border-slate-300 px-3.5 py-2.5 font-mono text-sm text-slate-900 focus:border-sky-500 focus:outline-none focus:ring-2 focus:ring-sky-500/20"
              />
              <p className="mt-1 text-[11px] text-slate-500">
                Kept in memory for this session only; never saved to localStorage.
              </p>
            </div>

            {formError && (
              <div className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
                <AlertTriangle size={15} className="shrink-0 mt-0.5 text-rose-600" />
                <span>{formError}</span>
              </div>
            )}

            <button
              type="submit"
              disabled={isSubmitting}
              className="w-full inline-flex items-center justify-center gap-2 rounded-xl bg-sky-600 px-4 py-3 text-sm font-bold text-white shadow-sm hover:bg-sky-700 disabled:opacity-60 transition-colors"
            >
              {isSubmitting ? (
                <>
                  <Loader2 size={16} className="animate-spin" />
                  Generating QR...
                </>
              ) : (
                <>
                  <QrCode size={16} />
                  Generate Scannable QR
                </>
              )}
            </button>
          </form>
        </div>

        {/* Right: Customer Facing QR Display */}
        <div className="lg:col-span-7 rounded-2xl border border-slate-200 bg-white shadow-sm overflow-hidden">
          {!activePayment ? (
            <div className="flex flex-col items-center justify-center text-center py-20 px-8">
              <div className="flex h-16 w-16 items-center justify-center rounded-2xl bg-slate-100 text-slate-400 mb-4">
                <QrCode size={34} />
              </div>
              <h3 className="text-lg font-bold text-slate-800">
                Customer QR Display Ready
              </h3>
              <p className="text-sm text-slate-500 max-w-sm mt-2">
                Enter an amount and your API key on the left to generate a live, scannable checkout QR code. Customers can scan it with their phone camera or the EasyPay scanner.
              </p>
            </div>
          ) : (
            <div>
              {/* Dark POS Header */}
              <div className="bg-slate-900 text-white px-6 py-5 flex items-center justify-between gap-4">
                <div>
                  <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                    Reference: {activePayment.merchantReference}
                  </div>
                  <div className="text-2xl font-extrabold text-emerald-400 mt-0.5">
                    {formatMinorUnits(activePayment.amountMinor, activePayment.currency)}
                  </div>
                </div>
                <button
                  type="button"
                  onClick={handleResetTerminal}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-white/10 px-3 py-2 text-xs font-semibold text-white hover:bg-white/20 transition-colors"
                >
                  <Plus size={14} />
                  New Payment
                </button>
              </div>

              <div className="p-6 sm:p-8 flex flex-col items-center gap-5">
                {isPaid ? (
                  <div className="w-full rounded-2xl border border-emerald-200 bg-emerald-50 p-6 text-center space-y-2">
                    <CheckCircle2 size={46} className="mx-auto text-emerald-600" />
                    <h3 className="text-xl font-extrabold text-emerald-900">
                      Payment Received!
                    </h3>
                    <p className="text-sm text-emerald-800">
                      {formatMinorUnits(activePayment.amountMinor, activePayment.currency)} confirmed for{' '}
                      <span className="font-mono font-semibold">{activePayment.merchantReference}</span>.
                    </p>
                  </div>
                ) : isTerminalFailure ? (
                  <div className="w-full rounded-2xl border border-rose-200 bg-rose-50 p-6 text-center space-y-2">
                    <AlertTriangle size={42} className="mx-auto text-rose-600" />
                    <h3 className="text-lg font-extrabold text-rose-900">
                      Payment {activePayment.status}
                    </h3>
                    <p className="text-sm text-rose-800">
                      This payment ended in state {activePayment.status}. Start a new payment to issue a fresh QR.
                    </p>
                  </div>
                ) : (
                  <>
                    <QrCodeDisplay
                      value={activePayment.checkoutUrl}
                      size={260}
                      title="Ask Customer to Scan"
                      subtitle={`Encodes ${activePayment.checkoutUrl}`}
                      downloadFileName={`easypay-pos-${activePayment.id.slice(0, 8)}.png`}
                    />

                    <div className="inline-flex items-center gap-2 rounded-full bg-slate-100 px-3.5 py-1.5 text-xs font-semibold text-slate-700">
                      <span className="h-2 w-2 rounded-full bg-emerald-500 animate-pulse" />
                      <span>Status: {activePayment.status}</span>
                      <span className="text-slate-400">•</span>
                      <span>Listening for payment</span>
                    </div>
                  </>
                )}

                {pollError && (
                  <div className="w-full rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800">
                    Status polling warning: {pollError}
                  </div>
                )}

                {/* Checkout URL Box */}
                <div className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 flex items-center justify-between gap-2">
                  <span className="truncate font-mono text-xs text-slate-600">
                    {activePayment.checkoutUrl}
                  </span>
                  <button
                    type="button"
                    onClick={() => handleCopyUrl(activePayment.checkoutUrl)}
                    className="shrink-0 inline-flex items-center gap-1 rounded-lg bg-white border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-100"
                  >
                    <Copy size={13} />
                    Copy
                  </button>
                </div>

                {/* Action Bar */}
                <div className="w-full grid grid-cols-2 sm:grid-cols-4 gap-2.5">
                  <Link
                    to={`/qr/${activePayment.id}`}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center justify-center gap-1.5 rounded-xl bg-emerald-600 px-3 py-2.5 text-xs font-bold text-white hover:bg-emerald-700 transition-colors"
                  >
                    <Maximize2 size={14} />
                    Customer Screen
                  </Link>
                  <Link
                    to={`/checkout/${activePayment.id}`}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                  >
                    <ExternalLink size={14} />
                    Open Checkout
                  </Link>
                  <button
                    type="button"
                    onClick={() => window.print()}
                    className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                  >
                    <Printer size={14} />
                    Print QR
                  </button>
                  <button
                    type="button"
                    onClick={() => void pollStatus(activePayment.id)}
                    className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                  >
                    <RefreshCw size={14} />
                    Refresh
                  </button>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Session History */}
      {recentPayments.length > 0 && (
        <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
          <h3 className="text-sm font-bold text-slate-900 mb-3">
            Generated This Session
          </h3>
          <div className="divide-y divide-slate-100">
            {recentPayments.map((item) => (
              <div
                key={item.id}
                className="py-2.5 flex flex-wrap items-center justify-between gap-3 text-xs"
              >
                <div className="flex items-center gap-3 min-w-0">
                  <span className="font-bold text-slate-900">
                    {formatMinorUnits(item.amountMinor, item.currency)}
                  </span>
                  <span className="font-mono text-slate-500 truncate">
                    {item.merchantReference}
                  </span>
                  <span
                    className={`rounded-full px-2 py-0.5 text-[11px] font-bold ${
                      item.status === 'SUCCEEDED'
                        ? 'bg-emerald-100 text-emerald-700'
                        : TERMINAL_STATUSES.has(item.status)
                          ? 'bg-rose-100 text-rose-700'
                          : 'bg-amber-100 text-amber-700'
                    }`}
                  >
                    {item.status}
                  </span>
                  <span className="text-slate-400">{item.createdAt}</span>
                </div>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => setActivePayment(item)}
                    className="font-semibold text-sky-600 hover:text-sky-800"
                  >
                    Show QR
                  </button>
                  <span className="text-slate-300">|</span>
                  <Link
                    to={`/qr/${item.id}`}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="font-semibold text-slate-600 hover:text-slate-900"
                  >
                    /qr
                  </Link>
                  <span className="text-slate-300">|</span>
                  <Link
                    to={`/checkout/${item.id}`}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="font-semibold text-slate-600 hover:text-slate-900"
                  >
                    /checkout
                  </Link>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
};

export default QrTerminal;

