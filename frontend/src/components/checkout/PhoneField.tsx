import type { ReactNode } from 'react';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';

/** A mobile number with the country's calling code in front. Numbers read left to right in every language. */
export function PhoneField({
  id,
  label,
  prefix,
  value,
  example,
  onChange,
  onBlur,
  problem,
  hint,
}: {
  id: string;
  label: string;
  prefix: string;
  value: string;
  example?: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
  problem?: string;
  hint: ReactNode;
}) {
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <div
        dir="ltr"
        className="flex h-11 items-stretch overflow-hidden rounded-lg border border-input focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50 has-aria-invalid:border-destructive"
      >
        <span className="flex items-center border-r bg-muted px-3 text-sm text-muted-foreground tabular-nums">{prefix}</span>
        <Input
          id={id}
          type="tel"
          inputMode="tel"
          autoComplete="tel-national"
          placeholder={example}
          value={value}
          onChange={(e) => onChange(e.target.value.replace(/[^\d+ ]/g, ''))}
          onBlur={onBlur}
          aria-invalid={problem ? true : undefined}
          aria-describedby={`${id}-hint`}
          className="h-full rounded-none border-0 text-base tabular-nums shadow-none focus-visible:ring-0"
        />
      </div>
      <p id={`${id}-hint`} className={problem ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}>
        {problem ?? hint}
      </p>
    </div>
  );
}
