import { humanizeStatus, statusTone, type Tone } from '@/lib/status';
import { cn } from '@/lib/utils';


const TONES: Record<Tone, string> = {
  success: 'bg-success/12 text-success ring-success/25',
  warning: 'bg-warning/15 text-warning-foreground ring-warning/30 dark:text-warning',
  danger: 'bg-destructive/10 text-destructive ring-destructive/25',
  info: 'bg-info/12 text-info ring-info/25',
  neutral: 'bg-muted text-muted-foreground ring-border',
};

const DOTS: Record<Tone, string> = {
  success: 'bg-success',
  warning: 'bg-warning',
  danger: 'bg-destructive',
  info: 'bg-info',
  neutral: 'bg-muted-foreground',
};

interface StatusBadgeProps {
  status: string;
  /** Override the tone derived from the status. */
  tone?: Tone;
  className?: string;
}

/** Colour is never the only signal: the label is always shown. */
export function StatusBadge({ status, tone, className }: StatusBadgeProps) {
  const t = tone ?? statusTone(status);
  return (
    <span
      className={cn(
        'inline-flex h-5 items-center gap-1.5 rounded-full px-2 text-xs font-medium whitespace-nowrap ring-1 ring-inset',
        TONES[t],
        className,
      )}
    >
      <span className={cn('size-1.5 rounded-full', DOTS[t])} aria-hidden />
      {humanizeStatus(status)}
    </span>
  );
}
