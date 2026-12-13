import { Search, X } from 'lucide-react';
import type { ReactNode } from 'react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { cn } from '@/lib/utils';

interface FilterBarProps {
  search?: string;
  onSearchChange?: (value: string) => void;
  searchPlaceholder?: string;
  /** Selects, date ranges, etc. */
  children?: ReactNode;
  /** Shown when any filter is active. */
  onReset?: () => void;
  /** Right-aligned actions such as Export. */
  actions?: ReactNode;
  className?: string;
}

export function FilterBar({ search, onSearchChange, searchPlaceholder = 'Search…', children, onReset, actions, className }: FilterBarProps) {
  return (
    <div className={cn('flex flex-col gap-2 pb-4 md:flex-row md:items-center', className)}>
      {onSearchChange && (
        <div className="relative md:w-72">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden />
          <Input
            type="search"
            value={search ?? ''}
            onChange={(e) => onSearchChange(e.target.value)}
            placeholder={searchPlaceholder}
            aria-label={searchPlaceholder}
            className="pl-8"
          />
        </div>
      )}
      {children && <div className="flex flex-wrap items-center gap-2">{children}</div>}
      {onReset && (
        <Button variant="ghost" size="sm" onClick={onReset} className="self-start md:self-auto">
          <X /> Reset
        </Button>
      )}
      {actions && <div className="flex flex-wrap items-center gap-2 md:ml-auto">{actions}</div>}
    </div>
  );
}

/** The value a FilterSelect uses for "no filter". */
export const ANY = 'all';

/** A FilterBar select with an "Any …" first option. */
export function FilterSelect({
  label,
  value,
  onChange,
  options,
  anyLabel,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  options: { value: string; label: string }[];
  anyLabel?: string;
}) {
  const all = [{ value: ANY, label: anyLabel ?? `Any ${label.toLowerCase()}` }, ...options];
  return (
    <Select value={value} onValueChange={(v) => onChange(String(v))} items={all}>
      <SelectTrigger aria-label={label} className="min-w-36">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {all.map((o) => (
          <SelectItem key={o.value} value={o.value}>
            {o.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
