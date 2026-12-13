import type { ReactNode } from 'react';
import { cn } from '@/lib/utils';

export interface KeyValueItem {
  label: string;
  value: ReactNode;
}

/** Label/value rows for detail pages; stacks on small screens. */
export function KeyValueList({ items, className }: { items: KeyValueItem[]; className?: string }) {
  return (
    <dl className={cn('divide-y', className)}>
      {items.map(({ label, value }) => (
        <div key={label} className="grid gap-1 py-3 sm:grid-cols-[minmax(8rem,1fr)_2fr] sm:gap-4">
          <dt className="text-sm text-muted-foreground">{label}</dt>
          <dd className="min-w-0 text-sm break-words">{value ?? '—'}</dd>
        </div>
      ))}
    </dl>
  );
}
