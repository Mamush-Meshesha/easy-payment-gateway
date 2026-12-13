import { NavLink, Outlet } from 'react-router-dom';
import { PageHeader } from '@/components/patterns';
import { useCan } from '@/hooks/useSession';
import type { Action } from '@/lib/permissions';
import { cn } from '@/lib/utils';

const TABS: { to: string; label: string; action: Action }[] = [
  { to: 'business', label: 'Business', action: 'settings.manage' },
  { to: 'payment-methods', label: 'Payment methods', action: 'settings.manage' },
  { to: 'team', label: 'Team', action: 'team.manage' },
];

export default function SettingsLayout() {
  const can = useCan();
  return (
    <>
      <PageHeader title="Settings" description="Your business profile, what customers can pay with, and who has access." />
      <nav aria-label="Settings" className="-mx-4 mb-6 overflow-x-auto border-b px-4 sm:mx-0 sm:px-0">
        <ul className="flex gap-1">
          {TABS.filter((t) => can(t.action)).map((t) => (
            <li key={t.to}>
              <NavLink
                to={t.to}
                className={({ isActive }) =>
                  cn(
                    '-mb-px inline-flex h-10 items-center border-b-2 px-3 text-sm font-medium whitespace-nowrap transition-colors',
                    isActive ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground',
                  )
                }
              >
                {t.label}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <Outlet />
    </>
  );
}
