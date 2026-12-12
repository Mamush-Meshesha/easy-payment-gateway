import { BookOpen, LogOut, Settings } from 'lucide-react';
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
import { useAppDispatch, useCan, useSession } from '@/hooks/useSession';
import { roleLabel } from '@/lib/permissions';
import { logout } from '@/store/slices/authSlice';

export function UserMenu({ scope }: { scope: 'merchant' | 'admin' }) {
  const { user, membership } = useSession();
  const can = useCan();
  const dispatch = useAppDispatch();
  const navigate = useNavigate();
  if (!user) return null;

  const initials = (user.name || user.email).slice(0, 2).toUpperCase();
  const role = scope === 'admin' ? roleLabel('SUPER_ADMIN') : roleLabel(membership?.role);

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        className="flex size-8 items-center justify-center rounded-full bg-muted text-xs font-semibold hover:ring-2 hover:ring-ring/30 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
        aria-label="Account menu"
      >
        {initials}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-60">
        <DropdownMenuGroup>
          <DropdownMenuLabel className="font-normal">
            <span className="block truncate text-sm font-medium text-foreground">{user.name || user.email}</span>
            {user.name && <span className="block truncate">{user.email}</span>}
            {role && <span className="block">{role}</span>}
          </DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        {scope === 'merchant' && can('settings.manage') && (
          <DropdownMenuItem onClick={() => navigate('/dashboard/settings')}>
            <Settings /> Settings
          </DropdownMenuItem>
        )}
        {scope === 'merchant' && can('developers.read') && (
          <DropdownMenuItem onClick={() => navigate('/dashboard/developers')}>
            <BookOpen /> Developer docs
          </DropdownMenuItem>
        )}
        <DropdownMenuItem
          variant="destructive"
          onClick={() => {
            dispatch(logout('signed_out'));
            navigate('/login');
          }}
        >
          <LogOut /> Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
