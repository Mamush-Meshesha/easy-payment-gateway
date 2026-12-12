import { useState } from 'react';
import { formatRelative } from '@/lib/format';
import { cn } from '@/lib/utils';
import { OPEN_DISPUTE_STATUSES, type Dispute } from '@/services/api/disputeApi';

/** The response deadline, highlighted while the merchant can still act. */
export function RespondBy({ dispute }: { dispute: Dispute }) {
  // Read the clock once per mount: rendering stays pure.
  const [now] = useState(() => new Date());
  if (!OPEN_DISPUTE_STATUSES.has(dispute.status)) return <span className="text-muted-foreground">—</span>;
  const overdue = new Date(dispute.dueBy).getTime() < now.getTime();
  return (
    <span className={cn('whitespace-nowrap', overdue ? 'text-destructive' : 'text-warning-foreground dark:text-warning')} title={dispute.dueBy}>
      {overdue ? 'Overdue' : formatRelative(dispute.dueBy, now)}
    </span>
  );
}
