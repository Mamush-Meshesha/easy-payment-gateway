import { useNavigate } from 'react-router-dom';
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs';

const VIEWS = [
  { value: 'breaks', label: 'Breaks', to: '/admin/reconciliation' },
  { value: 'accounts', label: 'Accounts and statements', to: '/admin/reconciliation/accounts' },
  { value: 'proof', label: 'Proof', to: '/admin/reconciliation/proof' },
] as const;

export function ReconciliationTabs({ current }: { current: (typeof VIEWS)[number]['value'] }) {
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
