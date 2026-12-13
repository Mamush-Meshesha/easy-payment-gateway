import type { ReactNode } from 'react';
import { FlaskConical, Globe, Lock } from 'lucide-react';
import { formatMoney, shortRate } from '@/lib/format';
import type { Conversion } from '@/lib/checkout';
import { cn } from '@/lib/utils';
import { languages, setLanguage, useText, type Language } from '@/payer/i18n';

/** The frame every payer page shares: brand, one card (with the test notice), footer. Mobile first. */
export function CheckoutShell({ test, children }: { test?: boolean; children: ReactNode }) {
  const { t } = useText();
  return (
    <div className="flex min-h-dvh flex-col bg-muted/40">
      <main className="mx-auto flex w-full max-w-md flex-1 flex-col gap-4 px-4 py-6 sm:py-10">
        <div className="flex items-center gap-2 font-semibold tracking-tight">
          <span className="flex size-7 items-center justify-center rounded-md bg-primary text-sm font-bold text-primary-foreground" aria-hidden>
            E
          </span>
          EasyPay
          <LanguagePicker />
        </div>
        <div className="overflow-hidden rounded-xl border bg-card text-card-foreground shadow-xs">
          {/* Inside the card, which is filled when the payment loads, so the notice moves nothing already on screen. */}
          {test && (
            <div role="note" className="flex items-center justify-center gap-2 border-b bg-warning/15 px-4 py-2 text-center text-sm font-medium text-warning-foreground dark:text-warning">
              <FlaskConical className="size-4 shrink-0" aria-hidden />
              {t('test.notice')}
            </div>
          )}
          {children}
        </div>
        <p className="mt-auto flex items-center justify-center gap-1.5 pt-4 text-xs text-muted-foreground">
          <Lock className="size-3" aria-hidden /> {t('secured')}
        </p>
      </main>
    </div>
  );
}

function LanguagePicker() {
  const { t, language } = useText();
  return (
    <label className="ms-auto flex items-center gap-1 rounded-md text-sm font-normal text-muted-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50">
      <Globe className="size-4" aria-hidden />
      <span className="sr-only">{t('language')}</span>
      <select value={language} onChange={(e) => void setLanguage(e.target.value as Language)} className="h-8 cursor-pointer bg-transparent outline-none [&>option]:bg-popover [&>option]:text-popover-foreground">
        {languages.map((l) => (
          <option key={l.code} value={l.code} lang={l.code}>
            {l.name}
          </option>
        ))}
      </select>
    </label>
  );
}

/** Who is paid and how much, in the payer's currency; for cross-border, what the merchant receives. */
export function AmountSummary({
  merchantName,
  amount,
  currency,
  conversion,
  paid,
  children,
}: {
  merchantName: string;
  amount: number;
  currency: string;
  conversion?: Conversion;
  paid?: boolean;
  children?: ReactNode;
}) {
  const { t } = useText();
  return (
    <div className="space-y-1 border-b p-5">
      <h1 className="text-sm text-muted-foreground">{t(paid ? 'paid.to' : 'pay.to', { merchant: merchantName })}</h1>
      <p className="text-3xl font-semibold tracking-tight tabular-nums">{formatMoney(amount, currency)}</p>
      {conversion && (
        <p className="text-sm text-muted-foreground">
          {t('merchant.receives', { amount: formatMoney(conversion.amount, conversion.currency) })}
          <span className="block text-xs">{t('rate', { from: currency, rate: shortRate(conversion.rate), to: conversion.currency })}</span>
        </p>
      )}
      {children}
    </div>
  );
}

const TONES = {
  success: 'bg-success/10 text-success',
  danger: 'bg-destructive/10 text-destructive',
  neutral: 'bg-muted text-muted-foreground',
  info: 'bg-primary/10 text-primary',
} as const;

/** A full-card outcome: icon, title, explanation and actions. */
export function CheckoutResult({
  icon,
  tone,
  title,
  children,
  actions,
}: {
  icon: ReactNode;
  tone: keyof typeof TONES;
  title: string;
  children?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-4 p-6 text-center" role="status" aria-live="polite">
      <div className={cn('flex size-12 items-center justify-center rounded-full [&_svg]:size-6', TONES[tone])}>{icon}</div>
      <div className="space-y-1.5">
        <h2 className="text-lg font-semibold">{title}</h2>
        {children && <div className="text-sm text-muted-foreground">{children}</div>}
      </div>
      {actions && <div className="flex w-full flex-col gap-2">{actions}</div>}
    </div>
  );
}
