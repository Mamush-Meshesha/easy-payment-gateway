import { FlaskConical } from 'lucide-react';
import { Switch } from '@/components/ui/switch';
import { useAppDispatch, useSession } from '@/hooks/useSession';
import { setEnvironment } from '@/store/slices/workspaceSlice';

/** TEST/LIVE switch. Switching refetches everything (see store.ts). */
export function TestModeToggle() {
  const { isTest } = useSession();
  const dispatch = useAppDispatch();
  return (
    <label className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1 text-sm select-none hover:bg-accent">
      <Switch
        checked={isTest}
        onCheckedChange={(on) => dispatch(setEnvironment(on ? 'TEST' : 'LIVE'))}
        className="data-checked:bg-test-mode"
        aria-label="Test mode"
      />
      <span className={isTest ? 'font-medium whitespace-nowrap text-foreground' : 'whitespace-nowrap text-muted-foreground'}>Test mode</span>
    </label>
  );
}

/** Full-width bar while in TEST so simulated data is never mistaken for real money. */
export function TestModeBanner() {
  const { isTest } = useSession();
  if (!isTest) return null;
  return (
    <div role="status" className="flex h-7 shrink-0 items-center justify-center gap-1.5 bg-test-mode px-3 text-xs font-medium text-test-mode-foreground">
      <FlaskConical className="size-3.5" aria-hidden />
      <span className="truncate sm:hidden">Test mode: simulated, no real money moves</span>
      <span className="hidden truncate sm:inline">Test mode: payments and balances are simulated, no real money moves</span>
    </div>
  );
}
