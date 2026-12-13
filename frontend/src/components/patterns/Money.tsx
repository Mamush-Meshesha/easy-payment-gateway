import { formatMoney } from '@/lib/format';
import { cn } from '@/lib/utils';

interface MoneyProps {
  /** Integer minor units, as the API returns them. */
  amount: number | null | undefined;
  currency: string;
  compact?: boolean;
  /** Colour negative amounts red and prefix positive ones with "+". */
  signed?: boolean;
  className?: string;
}

export function Money({ amount, currency, compact, signed, className }: MoneyProps) {
  const negative = typeof amount === 'number' && amount < 0;
  const text = formatMoney(amount, currency, { compact });
  return (
    <span
      className={cn('tabular-nums whitespace-nowrap', signed && negative && 'text-destructive', className)}
      title={compact ? formatMoney(amount, currency) : undefined}
    >
      {signed && typeof amount === 'number' && amount > 0 ? '+' : ''}
      {text}
    </span>
  );
}
