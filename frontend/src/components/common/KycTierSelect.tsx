import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import type { KycTier } from '@/services/api/adminApi';

const TIERS = [
  { value: '1', label: 'Tier 1: basic check' },
  { value: '2', label: 'Tier 2: full check' },
  { value: '3', label: 'Tier 3: enhanced check' },
];

export function KycTierSelect({ id, value, onChange }: { id: string; value: KycTier; onChange: (tier: KycTier) => void }) {
  return (
    <Select value={String(value)} onValueChange={(v) => onChange(Number(v) as KycTier)} items={TIERS}>
      <SelectTrigger id={id} className="w-full">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {TIERS.map((t) => (
          <SelectItem key={t.value} value={t.value}>
            {t.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
