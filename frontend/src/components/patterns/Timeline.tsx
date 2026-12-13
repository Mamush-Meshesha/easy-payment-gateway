import type { ReactNode } from 'react';
import { cn } from '@/lib/utils';
import { DateTime } from './DateTime';
import { statusTone, type Tone } from '@/lib/status';

export interface TimelineEvent {
  id: string;
  title: ReactNode;
  at: string | number | Date;
  description?: ReactNode;
  /** Used to colour the dot; any status string StatusBadge knows. */
  status?: string;
}

const DOT: Record<Tone, string> = {
  success: 'bg-success',
  warning: 'bg-warning',
  danger: 'bg-destructive',
  info: 'bg-info',
  neutral: 'bg-muted-foreground/50',
};

/** Events in the order given (pass newest first). */
export function Timeline({ events, className }: { events: TimelineEvent[]; className?: string }) {
  return (
    <ol className={cn('relative space-y-5', className)}>
      {events.map((e, i) => (
        <li key={e.id} className="relative pl-6">
          {i < events.length - 1 && <span className="absolute top-3 left-[5px] h-[calc(100%+0.5rem)] w-px bg-border" aria-hidden />}
          <span
            className={cn('absolute top-1.5 left-0 size-[11px] rounded-full ring-4 ring-background', DOT[statusTone(e.status ?? '')])}
            aria-hidden
          />
          <div className="flex flex-wrap items-baseline justify-between gap-x-3">
            <p className="text-sm font-medium">{e.title}</p>
            <DateTime value={e.at} className="text-xs text-muted-foreground" />
          </div>
          {e.description && <div className="mt-0.5 text-sm text-muted-foreground">{e.description}</div>}
        </li>
      ))}
    </ol>
  );
}
