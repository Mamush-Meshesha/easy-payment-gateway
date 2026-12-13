import type { LucideIcon } from 'lucide-react';
import { ArrowDownRight, ArrowUpRight } from 'lucide-react';
import type { ReactNode } from 'react';
import { Skeleton } from '@/components/ui/skeleton';
import { cn } from '@/lib/utils';
import { formatPercent } from '@/lib/format';

interface StatCardProps {
  label: string;
  value: ReactNode;
  icon?: LucideIcon;
  /** Change versus the previous period as a ratio (0.12 = +12%). */
  delta?: number | null;
  /** Set when a rise is bad (e.g. failure rate), so it shows red. */
  invertDelta?: boolean;
  hint?: ReactNode;
  loading?: boolean;
  className?: string;
}

export function StatCard({ label, value, icon: Icon, delta, invertDelta, hint, loading, className }: StatCardProps) {
  const hasDelta = typeof delta === 'number' && Number.isFinite(delta);
  const good = hasDelta && (invertDelta ? delta! <= 0 : delta! >= 0);
  const Arrow = hasDelta && delta! < 0 ? ArrowDownRight : ArrowUpRight;

  return (
    <div className={cn('rounded-xl border bg-card p-4 text-card-foreground shadow-xs sm:p-5', className)}>
      <div className="flex items-center justify-between gap-2">
        <p className="text-sm font-medium text-muted-foreground">{label}</p>
        {Icon && <Icon className="size-4 text-muted-foreground" aria-hidden />}
      </div>
      {loading ? (
        <Skeleton className="mt-3 h-8 w-32" />
      ) : (
        <p className="mt-2 truncate text-2xl font-semibold tracking-tight tabular-nums">{value}</p>
      )}
      {(hasDelta || hint) && !loading && (
        <div className="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground">
          {hasDelta && (
            <span className={cn('inline-flex items-center font-medium', good ? 'text-success' : 'text-destructive')}>
              <Arrow className="size-3.5" aria-hidden />
              {formatPercent(Math.abs(delta!))}
            </span>
          )}
          {hint}
        </div>
      )}
    </div>
  );
}
