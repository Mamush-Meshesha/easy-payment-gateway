import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import { MAX_REASON, MIN_REASON } from '@/lib/pricing';
import { useGetCorridorsQuery, type Corridor } from '@/services/api/adminApi';
import { useNavigate } from 'react-router-dom';

const VIEWS = [
  { value: 'prices', label: 'Prices', to: '/admin/pricing' },
  { value: 'costs', label: 'Partner costs', to: '/admin/pricing/costs' },
  { value: 'shares', label: 'Revenue shares', to: '/admin/pricing/shares' },
  { value: 'taxes', label: 'Taxes', to: '/admin/pricing/taxes' },
  { value: 'owed', label: 'Owed', to: '/admin/pricing/owed' },
] as const;

export type PricingView = (typeof VIEWS)[number]['value'];

export function PricingTabs({ current }: { current: PricingView }) {
  const navigate = useNavigate();
  return (
    <Tabs value={current} onValueChange={(v) => navigate(VIEWS.find((t) => t.value === v)!.to)} className="mb-4 overflow-x-auto">
      <TabsList>
        {VIEWS.map((t) => (
          <TabsTrigger key={t.value} value={t.value} className="px-3">
            {t.label}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  );
}

const route = (c: Corridor) => `${c.srcCountry} → ${c.dstCountry} · ${c.srcCurrency} → ${c.dstCurrency}`;

export function CorridorName({ id, any = 'Every payment' }: { id: string | null; any?: string }) {
  const corridors = useGetCorridorsQuery();
  if (!id) return <span className="text-muted-foreground">{any}</span>;
  const c = corridors.data?.find((x) => x.id === id);
  return c ? <span>{route(c)}</span> : <span className="font-mono text-xs">{id.slice(0, 8)}</span>;
}

/** A corridor's id, or "" for all of them. srcCurrency leaves out the corridors a price in that currency cannot reach. */
export function CorridorSelect({ id, value, onChange, anyLabel, srcCurrency }: { id: string; value: string; onChange: (v: string) => void; anyLabel: string; srcCurrency?: string }) {
  const corridors = useGetCorridorsQuery();
  const items = [
    { value: '', label: anyLabel },
    ...(corridors.data ?? []).filter((c) => !srcCurrency || c.srcCurrency === srcCurrency).map((c) => ({ value: c.id, label: route(c) })),
  ];
  return (
    <Select value={value} onValueChange={(v) => onChange(String(v ?? ''))} items={items}>
      <SelectTrigger id={id} className="w-full">
        <SelectValue />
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

export function ReasonField({ id, value, onChange }: { id: string; value: string; onChange: (v: string) => void }) {
  return (
    <div className="grid gap-1.5 sm:col-span-2">
      <Label htmlFor={id}>Reason</Label>
      <Textarea id={id} value={value} maxLength={MAX_REASON} rows={2} onChange={(e) => onChange(e.target.value)} placeholder="e.g. Agreed in the new contract" />
      <p className="text-xs text-muted-foreground">At least {MIN_REASON} characters. Kept in the history with your user ID.</p>
    </div>
  );
}
