import { Landmark, Smartphone } from 'lucide-react';
import { useText } from '@/payer/i18n';
import { cn } from '@/lib/utils';

export interface MethodChoice {
  code: string;
  name: string;
  type?: 'MOBILE_MONEY' | 'BANK';
}

/** The wallets and banks a payer can choose from; one alone is only named. */
export function MethodPicker({ methods, value, onChange }: { methods: MethodChoice[]; value: string; onChange: (code: string) => void }) {
  const { t } = useText();
  const icon = (m: MethodChoice) => {
    const Icon = m.type === 'BANK' ? Landmark : Smartphone;
    return <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />;
  };
  if (methods.length === 1) {
    return (
      <p className="flex items-center gap-2 text-sm">
        {icon(methods[0])}
        {t('method')} <span className="font-medium">{methods[0].name}</span>
      </p>
    );
  }
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-medium">{t('method')}</legend>
      <div className="grid grid-cols-2 gap-2">
        {methods.map((m) => (
          <label
            key={m.code}
            className={cn(
              'flex cursor-pointer items-center gap-2.5 rounded-lg border p-3 text-sm transition-colors has-focus-visible:ring-3 has-focus-visible:ring-ring/50',
              m.code === value ? 'border-primary bg-primary/5' : 'hover:bg-muted',
            )}
          >
            <input type="radio" name="method" value={m.code} checked={m.code === value} onChange={() => onChange(m.code)} className="sr-only" />
            {icon(m)}
            <span className="min-w-0">
              <span className="block truncate font-medium">{m.name}</span>
              <span className="block truncate text-xs text-muted-foreground">{t(m.type === 'BANK' ? 'bank' : 'wallet')}</span>
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
