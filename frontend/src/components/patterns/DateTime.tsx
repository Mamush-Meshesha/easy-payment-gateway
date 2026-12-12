import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { formatDate, formatDateTime, formatRelative } from '@/lib/format';
import { cn } from '@/lib/utils';

interface DateTimeProps {
  value: string | number | Date | null | undefined;
  /** relative: "3 min ago"; datetime: "10 Dec 2026, 14:05"; date: "10 Dec 2026". */
  format?: 'relative' | 'datetime' | 'date';
  className?: string;
}

/** A date with the exact local and UTC time on hover. */
export function DateTime({ value, format = 'datetime', className }: DateTimeProps) {
  const d = value ? new Date(value) : null;
  if (!d || Number.isNaN(d.getTime())) return <span className={className}>—</span>;
  const text = format === 'relative' ? formatRelative(d) : format === 'date' ? formatDate(d) : formatDateTime(d);

  return (
    <Tooltip>
      <TooltipTrigger render={<time dateTime={d.toISOString()} className={cn('whitespace-nowrap', className)} />}>
        {text}
      </TooltipTrigger>
      <TooltipContent>
        <div>{formatDateTime(d)}</div>
        <div className="font-mono opacity-80">{d.toISOString().replace('T', ' ').replace(/\.\d+Z$/, ' UTC')}</div>
      </TooltipContent>
    </Tooltip>
  );
}
