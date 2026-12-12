import { CreditCard, Smartphone, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import toast from 'react-hot-toast';
import { Switch } from '@/components/ui/switch';
import { ConfirmDialog, ErrorState, PageLoader, Panel } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { describeError } from '@/lib/errors';
import { useGetPaymentMethodsQuery, useSetPaymentMethodMutation, type PaymentMethodSetting } from '@/services/api/settingsApi';

export default function PaymentMethodsTab() {
  const { user } = useSession();
  const merchantId = user?.merchantId ?? '';
  const { data, isLoading, error, refetch } = useGetPaymentMethodsQuery(merchantId, { skip: !merchantId });
  const [setMethod, { isLoading: saving, originalArgs }] = useSetPaymentMethodMutation();
  const [turningOffLast, setTurningOffLast] = useState<PaymentMethodSetting | null>(null);

  if (isLoading) return <PageLoader />;
  if (error || !data) return <ErrorState error={error} onRetry={refetch} />;

  const enabledCount = data.filter((m) => m.enabled).length;

  const apply = async (method: PaymentMethodSetting, isEnabled: boolean) => {
    try {
      await setMethod({ merchantId, code: method.code, isEnabled }).unwrap();
      toast.success(`${method.name} ${isEnabled ? 'is now offered' : 'is no longer offered'} to customers.`);
    } catch (err) {
      toast.error(describeError(err).message);
    }
  };

  const toggle = (method: PaymentMethodSetting, isEnabled: boolean) => {
    // Switching off the last method stops all payments: ask first.
    if (!isEnabled && enabledCount === 1) setTurningOffLast(method);
    else void apply(method, isEnabled);
  };

  return (
    <div className="grid max-w-3xl gap-6">
      {enabledCount === 0 && (
        <p role="alert" className="flex items-start gap-2 rounded-lg border border-warning/40 bg-warning/10 p-3 text-sm">
          <TriangleAlert className="mt-0.5 size-4 shrink-0 text-warning" aria-hidden />
          Every method is off, so customers cannot pay you. Turn at least one on.
        </p>
      )}
      <Panel
        title="Payment methods"
        description="What customers can pay with at checkout and by QR. A method that is off is refused, including through the API."
        flush
      >
        <ul className="divide-y">
          {data.map((m) => {
            const Icon = m.kind === 'CARD' ? CreditCard : Smartphone;
            const pending = saving && originalArgs?.code === m.code;
            return (
              <li key={m.code} className="flex items-center gap-3 px-4 py-3 sm:px-5">
                <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                  <Icon className="size-4" aria-hidden />
                </span>
                <div className="min-w-0 flex-1">
                  <p id={`pm-${m.code}`} className="text-sm font-medium">
                    {m.name}
                  </p>
                  <p className="text-xs text-muted-foreground">
                    {m.kind === 'CARD' ? 'Visa and Mastercard' : 'Mobile wallet'} · <span className="font-mono">{m.code}</span>
                  </p>
                </div>
                <Switch
                  checked={m.enabled}
                  disabled={pending}
                  onCheckedChange={(v) => toggle(m, v)}
                  aria-labelledby={`pm-${m.code}`}
                />
              </li>
            );
          })}
        </ul>
      </Panel>
      {turningOffLast && (
        <ConfirmDialog
          title={`Turn off ${turningOffLast.name}?`}
          description="It is your only method left. With every method off, customers cannot pay you until you turn one back on."
          confirmLabel="Turn off"
          destructive
          busy={saving}
          onConfirm={async () => {
            await apply(turningOffLast, false);
            setTurningOffLast(null);
          }}
          onClose={() => setTurningOffLast(null)}
        />
      )}
    </div>
  );
}
