import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { SUPPORTED_CURRENCIES } from '@/lib/format';

export function CurrencySelect({ id, value, onChange, disabled }: { id: string; value: string; onChange: (v: string) => void; disabled?: boolean }) {
  const items = SUPPORTED_CURRENCIES.map((c) => ({ value: c, label: c }));
  return (
    <Select value={value} onValueChange={(v) => onChange(String(v))} items={items} disabled={disabled}>
      <SelectTrigger id={id} className="w-full">
        <SelectValue placeholder="Currency" />
      </SelectTrigger>
      <SelectContent>
        {items.map((c) => (
          <SelectItem key={c.value} value={c.value}>
            {c.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
