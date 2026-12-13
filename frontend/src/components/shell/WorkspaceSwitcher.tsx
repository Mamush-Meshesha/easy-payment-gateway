import { Building2, Check, ChevronsUpDown, ShieldCheck } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useAppDispatch, useSession } from '@/hooks/useSession';
import { roleLabel } from '@/lib/permissions';
import { merchantLabel } from '@/lib/session';
import { cn } from '@/lib/utils';
import { selectMerchant } from '@/store/slices/authSlice';

function Initial({ name, className }: { name: string; className?: string }) {
  return (
    <span className={cn('flex size-6 shrink-0 items-center justify-center rounded-md bg-primary/10 text-xs font-semibold text-primary', className)}>
      {name.charAt(0).toUpperCase()}
    </span>
  );
}

/** Shows the active merchant and role; switches merchant or to the admin console. */
export function WorkspaceSwitcher({ scope }: { scope: 'merchant' | 'admin' }) {
  const { user, membership } = useSession();
  const dispatch = useAppDispatch();
  const navigate = useNavigate();
  if (!user) return null;

  const current = scope === 'admin' || !membership ? 'Platform admin' : merchantLabel(membership);
  const subtitle = scope === 'admin' || !membership ? 'All merchants' : roleLabel(membership.role);
  const canSwitch = user.memberships.length > 1 || user.isPlatformAdmin;

  const trigger = (
    <span className="flex min-w-0 items-center gap-2 text-left">
      {scope === 'admin' || !membership ? (
        <ShieldCheck className="size-5 shrink-0 text-primary" aria-hidden />
      ) : (
        <Initial name={current} />
      )}
      <span className="min-w-0">
        <span className="block truncate text-sm font-medium leading-tight">{current}</span>
        <span className="block truncate text-xs leading-tight text-muted-foreground">{subtitle}</span>
      </span>
    </span>
  );

  if (!canSwitch) return <div className="flex min-w-0 items-center px-2">{trigger}</div>;

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        className="flex h-10 min-w-0 max-w-64 items-center gap-2 rounded-md px-2 hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
        aria-label={`Workspace: ${current}. Switch workspace`}
      >
        {trigger}
        <ChevronsUpDown className="size-4 shrink-0 text-muted-foreground" aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-72">
        {user.memberships.length > 0 && (
          <DropdownMenuGroup>
            <DropdownMenuLabel>Merchants</DropdownMenuLabel>
            {user.memberships.map((m) => {
              const active = scope === 'merchant' && m.merchantId === user.merchantId;
              return (
                <DropdownMenuItem
                  key={m.merchantId}
                  onClick={() => {
                    dispatch(selectMerchant(m.merchantId));
                    navigate('/dashboard');
                  }}
                  className="gap-2 py-1.5"
                >
                  <Initial name={merchantLabel(m)} />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate">{merchantLabel(m)}</span>
                    <span className="block text-xs text-muted-foreground">{roleLabel(m.role)}</span>
                  </span>
                  {active && <Check className="text-primary" aria-label="Active" />}
                </DropdownMenuItem>
              );
            })}
          </DropdownMenuGroup>
        )}
        {user.isPlatformAdmin && (
          <>
            {user.memberships.length > 0 && <DropdownMenuSeparator />}
            <DropdownMenuItem onClick={() => navigate('/admin')} className="gap-2 py-1.5">
              <ShieldCheck className="text-primary" />
              <span className="flex-1">Platform admin console</span>
              {scope === 'admin' && <Check className="text-primary" aria-label="Active" />}
            </DropdownMenuItem>
          </>
        )}
        {user.memberships.length === 0 && !user.isPlatformAdmin && (
          <DropdownMenuItem disabled className="gap-2">
            <Building2 /> No merchants
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
