import type { ReactNode } from 'react';
import { FlaskConical, Lock } from 'lucide-react';
import { formatMoney } from '@/lib/format';
import type { Conversion } from '@/lib/checkout';
import { cn } from '@/lib/utils';

/** The frame every payer page shares: brand, one card (with the test notice), footer. Mobile first. */
export function CheckoutShell({ test, children }: { test?: boolean; children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col bg-muted/40">
      <main className="mx-auto flex w-full max-w-md flex-1 flex-col gap-4 px-4 py-6 sm:py-10">
        <div className="flex items-center gap-2 font-semibold tracking-tight">
          <span className="flex size-7 items-center justify-center rounded-md bg-primary text-sm font-bold text-primary-foreground" aria-hidden>
            E
          </span>
          EasyPay
        </div>
        <div className="overflow-hidden rounded-xl border bg-card text-card-foreground shadow-xs">
          {/* Inside the card, which is filled when the payment loads, so the notice moves nothing already on screen. */}
          {test && (
            <div role="note" className="flex items-center justify-center gap-2 border-b bg-warning/15 px-4 py-2 text-center text-sm font-medium text-warning-foreground dark:text-warning">
              <FlaskConical className="size-4 shrink-0" aria-hidden />
              Test payment: no real money moves.
            </div>
          )}
          {children}
        </div>
        <p className="mt-auto flex items-center justify-center gap-1.5 pt-4 text-xs text-muted-foreground">
          <Lock className="size-3" aria-hidden /> Payments secured by EasyPay
        </p>
      </main>
    </div>
  );
}

/** Who is paid and how much, in the payer's currency; for cross-border, what the merchant receives. */
export function AmountSummary({
  merchantName,
  amount,
  currency,
  conversion,
  label = 'Pay',
}: {
  merchantName: string;
  amount: number;
  currency: string;
  conversion?: Conversion;
  label?: string;
}) {
  return (
    <div className="space-y-1 border-b p-5">
      <p className="text-sm text-muted-foreground">
        {label} <span className="font-medium text-foreground">{merchantName}</span>
      </p>
      <p className="text-3xl font-semibold tracking-tight tabular-nums">{formatMoney(amount, currency)}</p>
      {conversion && (
        <p className="text-sm text-muted-foreground">
          Merchant receives <span className="font-medium text-foreground tabular-nums">{formatMoney(conversion.amount, conversion.currency)}</span>
          <span className="block text-xs">
            Rate locked: 1 {currency} = {conversion.rate} {conversion.currency}
          </span>
        </p>
      )}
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
        <h1 className="text-lg font-semibold">{title}</h1>
        {children && <div className="text-sm text-muted-foreground">{children}</div>}
      </div>
      {actions && <div className="flex w-full flex-col gap-2">{actions}</div>}
    </div>
  );
}
